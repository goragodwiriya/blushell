package main

import (
	"errors"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

// The SFTP session has its own lock, so a long transfer never holds the
// workspace lock that the dashboard, terminals and logs need.
type fileSession struct {
	mu     sync.Mutex
	epoch  uint64
	conn   *transport
	client *sftp.Client
	// root is SFTP as root through sudo on the same connection, opened when
	// a call asks for sudo and closed by the first call that does not.
	root     *sftp.Client
	rootDone chan struct{}
	backups  []editBackup // editor versions of this login only
	current  atomic.Pointer[transport]
}
type Entry struct {
	Name, Mode               string
	Size, Modified           int64
	Directory, Link, Regular bool
}
type Folder struct {
	Path    string
	Entries []Entry
	Total   int // entries in the folder; Entries stops at folderLimit
}

const folderLimit = 20000

// clear needs f.mu.
func (f *fileSession) clear() {
	if f.conn != nil {
		f.conn.Close()
	}
	f.current.Store(nil)
	f.conn, f.client, f.backups = nil, nil, nil
	f.root, f.rootDone = nil, nil
}

// abort ends the session from reset without waiting for a transfer: closing
// the connection makes the running operation fail at once.
func (f *fileSession) abort() {
	if c := f.current.Swap(nil); c != nil {
		c.Close()
	}
	if f.mu.TryLock() {
		f.clear()
		f.mu.Unlock()
	}
}

// Browsing and editing share one SFTP connection, separate from the
// dashboard, terminals and the transfer queue (transfers.go). With sudo,
// fn gets the root session on that connection instead.
func (d *Desktop) withFiles(sudo bool, fn func(*sftp.Client) error) error {
	d.mu.Lock()
	reach, epoch, host := d.access, d.epoch, d.profile.Target
	d.mu.Unlock()
	if reach == nil {
		return offline
	}
	f := &d.files
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.epoch != epoch {
		f.clear()
		f.epoch = epoch
	}
	if f.client == nil {
		conn, err := reach.open()
		if err != nil {
			return err
		}
		conn.netConn.SetDeadline(time.Now().Add(15 * time.Second))
		client, err := sftp.NewClient(conn.Client, sftp.UseConcurrentWrites(true))
		if err != nil {
			conn.Close()
			return errors.New("เปิด SFTP ไม่ได้ ตรวจสอบว่า SSH Server อนุญาต SFTP")
		}
		conn.netConn.SetDeadline(time.Time{})
		d.mu.Lock()
		stale := d.epoch != epoch
		d.mu.Unlock()
		if stale {
			conn.Close()
			return offline
		}
		f.conn, f.client = conn, client
		f.current.Store(conn)
	}
	client := f.client
	if !sudo {
		// Turning sudo off gives up root at once.
		f.dropRoot()
	} else {
		// No deadline yet: the password may take the user a while.
		root, err := d.rootClient(host)
		if err != nil {
			return err
		}
		client = root
	}
	f.conn.netConn.SetDeadline(time.Now().Add(2 * time.Minute))
	err := fn(client)
	if err != nil {
		// Keep the session after an ordinary refusal such as a missing file;
		// reconnect only when the link itself no longer answers.
		f.conn.netConn.SetDeadline(time.Now().Add(15 * time.Second))
		if _, _, alive := f.conn.SendRequest("keepalive@openssh.com", true, nil); alive != nil {
			f.clear()
			return err
		}
	}
	f.conn.netConn.SetDeadline(time.Time{})
	return permission(err, sudo)
}

// dropRoot ends the root SFTP session. Call with f.mu held.
func (f *fileSession) dropRoot() {
	if f.root != nil {
		f.root.Close()
	}
	f.root, f.rootDone = nil, nil
}

// rootClient returns the root SFTP session, starting it when it is not
// running; sudo may ask for the password. Call with f.mu held.
func (d *Desktop) rootClient(host Target) (*sftp.Client, error) {
	f := &d.files
	if f.root != nil {
		select {
		case <-f.rootDone:
			f.dropRoot()
		default:
			return f.root, nil
		}
	}
	ask := func(again bool) (string, error) {
		p := Prompt{Host: host.address(), Sudo: true,
			Questions: []Question{{"รหัสผ่าน sudo ของ " + host.User, false}}}
		if again {
			p.Instruction = "รหัสผ่านไม่ถูกต้อง ลองอีกครั้ง"
		}
		answers, err := d.prompts.ask(p)
		if err != nil {
			return "", err
		}
		return answers[0], nil
	}
	root, err := openRoot(f.conn, ask)
	if err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		root.Wait()
		close(done)
	}()
	f.root, f.rootDone = root, done
	return root, nil
}

// Files lists dir, as root with sudo. An empty dir is the SSH account's
// home, also with sudo.
func (d *Desktop) Files(dir string, sudo bool) (Folder, error) {
	var out Folder
	err := d.withFiles(sudo, func(c *sftp.Client) error {
		if dir == "" {
			home, err := d.files.client.RealPath(".")
			if err != nil {
				return err
			}
			dir = home
		}
		canonical, err := c.RealPath(dir)
		if err != nil {
			return err
		}
		list, err := c.ReadDir(canonical)
		if err != nil {
			return err
		}
		out.Path = canonical
		out.Entries = []Entry{}
		for _, info := range list {
			if !validName(info.Name()) {
				continue
			}
			out.Entries = append(out.Entries, Entry{info.Name(), info.Mode().String(), info.Size(), info.ModTime().Unix(), info.IsDir(), info.Mode()&os.ModeSymlink != 0, info.Mode().IsRegular()})
		}
		sort.Slice(out.Entries, func(i, j int) bool {
			a, b := out.Entries[i], out.Entries[j]
			if a.Directory != b.Directory {
				return a.Directory
			}
			return a.Name < b.Name
		})
		// A session or cache folder can hold far more names than anyone reads.
		out.Total = len(out.Entries)
		if len(out.Entries) > folderLimit {
			out.Entries = out.Entries[:folderLimit]
		}
		return nil
	})
	return out, err
}
func validName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00\r\n") && utf8.ValidString(name)
}
func validPath(name string) bool {
	return strings.HasPrefix(name, "/") && name != "/" && path.Clean(name) == name && !strings.ContainsAny(name, "\x00\r\n")
}

var errSwapped = errors.New("ไฟล์หรือโฟลเดอร์เปลี่ยนไประหว่างทำงาน จึงหยุดไว้")

// errSpecial is a pipe, socket or device: never opened (a FIFO would block
// the open), so its mode is changed only without root, or in a Terminal.
var errSpecial = errors.New("ไฟล์นี้ไม่ใช่ไฟล์ปกติหรือโฟลเดอร์ (เช่น pipe socket หรืออุปกรณ์) จึงไม่เปิดด้วยสิทธิ์ root")

// openSame opens name and checks on the open handle that it is still the
// file Lstat saw. Only regular files and folders: opening a FIFO or a
// device could block or never end.
func openSame(c *sftp.Client, name string, seen os.FileInfo) (*sftp.File, error) {
	if !seen.Mode().IsRegular() && !seen.IsDir() {
		return nil, errSpecial
	}
	f, err := c.Open(name)
	if err != nil {
		return nil, err
	}
	now, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !sameFile(seen, now) {
		f.Close()
		return nil, errSwapped
	}
	return f, nil
}

// sameFile compares the kind and permissions, and the owner and group.
func sameFile(a, b os.FileInfo) bool {
	if a.Mode() != b.Mode() {
		return false
	}
	sa, ok1 := a.Sys().(*sftp.FileStat)
	sb, ok2 := b.Sys().(*sftp.FileStat)
	return ok1 && ok2 && sa.UID == sb.UID && sa.GID == sb.GID
}

func (d *Desktop) FileAction(action, name, value string, sudo bool) error {
	bad := errors.New("ชื่อไฟล์หรือคำสั่งไม่ถูกต้อง")
	if !validPath(name) {
		return bad
	}
	return d.withFiles(sudo, func(c *sftp.Client) error {
		// As root, everything below goes through the folder itself.
		at := name
		if sudo {
			folder, release, err := rootFolder(c, path.Dir(name))
			if err != nil {
				return err
			}
			defer release()
			at = path.Join(folder, path.Base(name))
		}
		if action == "mkdir" {
			return c.Mkdir(at)
		}
		st, err := c.Lstat(at)
		if err != nil {
			return err
		}
		switch action {
		case "rename":
			if !validName(value) {
				return bad
			}
			dest := path.Join(path.Dir(at), value)
			if _, err = c.Lstat(dest); err == nil {
				return os.ErrExist
			} else if !os.IsNotExist(err) {
				return err
			}
			return c.Rename(at, dest)
		case "chmod":
			if len(value) != 3 || st.Mode()&os.ModeSymlink != 0 {
				return bad
			}
			mode, err := strconv.ParseUint(value, 8, 9)
			if err != nil {
				return bad
			}
			// On the open handle, checked to be the same file.
			f, err := openSame(c, at, st)
			if err != nil && !sudo && !errors.Is(err, errSwapped) {
				// The account's own file it can't read.
				return c.Chmod(at, os.FileMode(mode))
			}
			if err != nil {
				return err
			}
			defer f.Close()
			if at != name {
				if _, err := handlePath(c, name); err != nil {
					return err
				}
			}
			return f.Chmod(os.FileMode(mode))
		case "remove":
			if st.IsDir() {
				return c.RemoveDirectory(at)
			}
			if st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
				return c.Remove(at)
			}
		}
		return bad
	})
}
func (d *Desktop) ReadText(name string, sudo bool) (string, error) {
	var text string
	err := d.withFiles(sudo, func(c *sftp.Client) error {
		st, err := c.Lstat(name)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return errors.New("เปิดได้เฉพาะไฟล์ปกติ")
		}
		f, err := c.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		const max = 256 * 1024
		b, err := io.ReadAll(io.LimitReader(f, max+1))
		if err != nil {
			return err
		}
		truncated := len(b) > max
		if truncated {
			// Avoid splitting a multi-byte character at the preview boundary.
			end := max
			for end > max-utf8.UTFMax && !utf8.RuneStart(b[end]) {
				end--
			}
			b = b[:end]
		}
		if !utf8.Valid(b) || strings.ContainsRune(string(b), 0) {
			return errors.New("ไฟล์ไม่ใช่ข้อความ UTF-8")
		}
		text = string(b)
		if truncated {
			text += "\n… แสดงเฉพาะ 256 KiB แรก"
		}
		return nil
	})
	return text, err
}
