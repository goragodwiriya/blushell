package main

import (
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// The SFTP session has its own lock, so a long transfer never holds the
// workspace lock that the dashboard, terminals and logs need.
type fileSession struct {
	mu      sync.Mutex
	epoch   uint64
	conn    *transport
	client  *sftp.Client
	backups []editBackup // editor versions of this login only
	current atomic.Pointer[transport]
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

// SFTP has a separate transport so pauses and shell exits do not affect it.
// A transfer has no deadline: keepalives close a dead link instead.
func (d *Desktop) withFiles(fn func(*sftp.Client) error) error {
	return d.fileSession(false, fn)
}

func (d *Desktop) withTransfer(fn func(*sftp.Client) error) error {
	return d.fileSession(true, fn)
}

func (d *Desktop) fileSession(transfer bool, fn func(*sftp.Client) error) error {
	d.mu.Lock()
	profile, auth, epoch := d.profile, d.auth, d.epoch
	d.mu.Unlock()
	if auth == nil {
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
		conn, _, err := handshake(profile, auth)
		if err != nil {
			return err
		}
		client, err := sftp.NewClient(conn.Client, sftp.UseConcurrentWrites(true))
		if err != nil {
			conn.Close()
			return errors.New("เปิด SFTP ไม่ได้ ตรวจสอบว่า SSH Server อนุญาต SFTP")
		}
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
	if transfer {
		f.conn.netConn.SetDeadline(time.Time{})
	} else {
		f.conn.netConn.SetDeadline(time.Now().Add(2 * time.Minute))
	}
	err := fn(f.client)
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
	return err
}
func (d *Desktop) Files(dir string) (Folder, error) {
	var out Folder
	err := d.withFiles(func(c *sftp.Client) error {
		if dir == "" {
			dir = "."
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

func (d *Desktop) FileAction(action, name, value string) error {
	bad := errors.New("ชื่อไฟล์หรือคำสั่งไม่ถูกต้อง")
	if !validPath(name) {
		return bad
	}
	return d.withFiles(func(c *sftp.Client) error {
		if action == "mkdir" {
			return c.Mkdir(name)
		}
		st, err := c.Lstat(name)
		if err != nil {
			return err
		}
		switch action {
		case "rename":
			if !validName(value) {
				return bad
			}
			dest := path.Join(path.Dir(name), value)
			if _, err = c.Lstat(dest); err == nil {
				return os.ErrExist
			} else if !os.IsNotExist(err) {
				return err
			}
			return c.Rename(name, dest)
		case "chmod":
			if len(value) != 3 || st.Mode()&os.ModeSymlink != 0 {
				return bad
			}
			mode, err := strconv.ParseUint(value, 8, 9)
			if err != nil {
				return bad
			}
			return c.Chmod(name, os.FileMode(mode))
		case "remove":
			if st.IsDir() {
				return c.RemoveDirectory(name)
			}
			if st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
				return c.Remove(name)
			}
		}
		return bad
	})
}
func (d *Desktop) ReadText(name string) (string, error) {
	var text string
	err := d.withFiles(func(c *sftp.Client) error {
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
func (d *Desktop) Upload(dir string) (string, error) {
	local, err := runtime.OpenFileDialog(d.ctx, runtime.OpenDialogOptions{Title: "เลือกไฟล์เพื่ออัปโหลดไปยัง " + dir})
	if err != nil || local == "" {
		return "", err
	}
	return d.upload(local, dir)
}
func (d *Desktop) upload(local, dir string) (string, error) {
	name := filepath.Base(local)
	if !validName(name) || !path.IsAbs(dir) {
		return "", errors.New("ชื่อไฟล์ไม่ถูกต้อง")
	}
	target := path.Join(dir, name)
	err := d.withTransfer(func(c *sftp.Client) error {
		info, err := os.Stat(local)
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("กรุณาเลือกไฟล์ปกติ")
		}
		src, err := os.Open(local)
		if err != nil {
			return err
		}
		defer src.Close()
		dst, err := c.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
		if err != nil {
			return err
		}
		if err = dst.Chmod(0600); err == nil {
			_, err = io.Copy(dst, src)
		}
		closeErr := dst.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			c.Remove(target)
		}
		return err
	})
	return name, err
}
func (d *Desktop) Download(name string) (bool, error) {
	if !validPath(name) {
		return false, errors.New("ชื่อไฟล์ไม่ถูกต้อง")
	}
	base := path.Base(name)
	if !filepath.IsLocal(base) || strings.ContainsAny(base, "\\:") {
		base = "download"
	}
	local, err := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{Title: "ดาวน์โหลดไปยังไฟล์ใหม่", DefaultFilename: base})
	if err != nil || local == "" {
		return false, err
	}
	err = d.download(name, local)
	return err == nil, err
}
func (d *Desktop) download(name, local string) error {
	return d.withTransfer(func(c *sftp.Client) error {
		info, err := c.Lstat(name)
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("ดาวน์โหลดได้เฉพาะไฟล์ปกติ")
		}
		src, err := c.Open(name)
		if err != nil {
			return err
		}
		defer src.Close()
		dst, err := os.OpenFile(local, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = io.Copy(dst, src)
		closeErr := dst.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(local)
		}
		return err
	})
}
