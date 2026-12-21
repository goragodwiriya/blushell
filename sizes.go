package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Folder sizes for the tree on the disk page: how much room each folder
// and the biggest files under one folder take on disk, one level per call.
// It only reads (du and find), stays on the folder's own filesystem, and
// runs through sudo -n when the account may, so every customer's folder is
// counted; otherwise as the account, which then sees only what it may read.

type SizeEntry struct {
	Name  string
	Size  int64 // bytes on disk
	Dir   bool
	Mount bool // another filesystem is mounted here; its size is not in Total
}

type FolderSizes struct {
	Path    string
	Total   int64 // the folder on its own filesystem
	Entries []SizeEntry
	Rest    int64 // what the listed entries leave out: small files, the folder itself
	Cut     bool  // more folders than listed
	Partial bool  // some folders could not be read, so the figures are low
	Root    bool
	Seconds float64
}

// sizeWait bounds one level: the top of a big disk counts every file on it.
var sizeWait = 10 * time.Minute

const sizeDirs, sizeFiles = 200, 20

// sizeRun is the one read in flight, so the page can cancel it.
type sizeRun struct {
	mu   sync.Mutex
	conn *transport
}

func (r *sizeRun) start(c *transport) {
	r.mu.Lock()
	old := r.conn
	r.conn = c
	r.mu.Unlock()
	if old != nil {
		old.Close()
	}
}

func (r *sizeRun) done(c *transport) {
	r.mu.Lock()
	if r.conn == c {
		r.conn = nil
	}
	r.mu.Unlock()
}

func (r *sizeRun) abort() {
	r.mu.Lock()
	c := r.conn
	r.conn = nil
	r.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

var errSizeCancelled = errors.New("หยุดอ่านขนาดโฟลเดอร์แล้ว")
var errSizeSlow = errors.New("อ่านขนาดโฟลเดอร์นี้นานเกินกำหนด ลองเปิดโฟลเดอร์ที่ลึกลงไป")
var errSizeNoDir = errors.New("ไม่พบโฟลเดอร์นี้ หรือบัญชีนี้เข้าไม่ได้")

// sizeScript writes NUL-separated records: markers U, M, D, F and E, each
// followed by its records. Names may hold any byte but NUL.
func sizeScript(dir string) string {
	return `cd -- ` + quote(dir) + ` 2>/dev/null || { echo "no folder" >&2; exit 3; }
printf 'U\0%s\0M\0' "$(id -u)"
awk '{print $2}' /proc/mounts 2>/dev/null | tr '\n' '\000'
printf 'D\0'
du -x -B1 --max-depth=1 -0 -- . | sort -z -rn | head -z -n ` + strconv.Itoa(sizeDirs+1) + `
printf 'F\0'
find . -xdev -mindepth 1 -maxdepth 1 ! -type d -printf '%b\t%P\0' | sort -z -rn | head -z -n ` + strconv.Itoa(sizeFiles) + `
printf 'E\0'
`
}

func sizeFolder(dir string) (string, bool) {
	if dir == "/" {
		return dir, true
	}
	dir = strings.TrimSuffix(dir, "/")
	return dir, validPath(dir) && len(dir) <= 4096
}

// FolderSizes reads one level under dir.
func (d *Desktop) FolderSizes(dir string) (FolderSizes, error) {
	dir, ok := sizeFolder(dir)
	if !ok {
		return FolderSizes{}, errors.New("ที่อยู่โฟลเดอร์ไม่ถูกต้อง")
	}
	start := time.Now()
	r, ran, err := d.readSizes(dir, true)
	if !ran && err != errSizeCancelled && err != errSizeSlow {
		r, _, err = d.readSizes(dir, false)
	}
	if err != nil {
		return FolderSizes{}, err
	}
	r.Seconds = time.Since(start).Seconds()
	return r, nil
}

// CancelFolderSizes stops the read in flight.
func (d *Desktop) CancelFolderSizes() { d.sizes.abort() }

// readSizes reports ran when the script started, so a refused sudo falls
// back to the account and nothing else does.
func (d *Desktop) readSizes(dir string, sudo bool) (FolderSizes, bool, error) {
	d.mu.Lock()
	reach := d.access
	d.mu.Unlock()
	if reach == nil {
		return FolderSizes{}, true, errors.New("กรุณาเชื่อมต่อก่อน")
	}
	c, err := reach.open()
	if err != nil {
		return FolderSizes{}, true, err
	}
	d.sizes.start(c)
	defer func() {
		d.sizes.done(c)
		c.Close()
	}()
	begin := time.Now()
	c.netConn.SetDeadline(begin.Add(sizeWait))
	gone := func() error {
		d.sizes.mu.Lock()
		stopped := d.sizes.conn != c
		d.sizes.mu.Unlock()
		if stopped {
			return errSizeCancelled
		}
		if time.Since(begin) >= sizeWait {
			return errSizeSlow
		}
		return nil
	}
	s, err := c.NewSession()
	if err != nil {
		if e := gone(); e != nil {
			return FolderSizes{}, true, e
		}
		return FolderSizes{}, true, fmt.Errorf("เปิด SSH session ไม่สำเร็จ (%v)", err)
	}
	defer s.Close()
	out, err := s.StdoutPipe()
	if err != nil {
		return FolderSizes{}, true, err
	}
	var stderr limitedBuffer
	s.Stderr = &stderr
	s.Stdin = strings.NewReader(sizeScript(dir))
	command := "sh -s"
	if sudo {
		command = sudoProgram + " -n -- sh -s"
	}
	if err = s.Start(command); err != nil {
		return FolderSizes{}, !sudo, fmt.Errorf("เซิร์ฟเวอร์ไม่อนุญาตให้เรียก sh (%v)", err)
	}
	const limit = 8 << 20
	data, err := io.ReadAll(io.LimitReader(out, limit+1))
	waitErr := s.Wait()
	if e := gone(); e != nil {
		return FolderSizes{}, true, e
	}
	if err != nil {
		return FolderSizes{}, true, fmt.Errorf("อ่านขนาดโฟลเดอร์ไม่สำเร็จ การเชื่อมต่ออาจขาดหาย (%v)", err)
	}
	if len(data) > limit {
		return FolderSizes{}, true, errors.New("รายการในโฟลเดอร์นี้ยาวเกินกำหนด")
	}
	r, complete, started := parseSizes(dir, data)
	if !started {
		// sudo refused, or the folder is not there for this account.
		if strings.Contains(stderr.String(), "no folder") {
			return FolderSizes{}, true, errSizeNoDir
		}
		if sudo {
			return FolderSizes{}, false, errors.New("sudo ใช้ไม่ได้")
		}
		msg := firstLine(stderr.String())
		if msg == "" && waitErr != nil {
			msg = cleanLine(waitErr.Error())
		}
		return FolderSizes{}, true, fmt.Errorf("อ่านขนาดโฟลเดอร์ไม่สำเร็จ (%s)", msg)
	}
	if !complete {
		return FolderSizes{}, true, errors.New("อ่านขนาดโฟลเดอร์ได้ไม่ครบ ลองอีกครั้ง")
	}
	if r.Total == 0 && len(r.Entries) == 0 {
		// du gave no total: a missing tool or option (sort -z, head -z).
		msg := firstLine(stderr.String())
		if msg == "" {
			msg = "du"
		}
		return FolderSizes{}, true, fmt.Errorf("อ่านขนาดโฟลเดอร์ไม่สำเร็จ (%s)", msg)
	}
	// du and find say so on stderr when a folder can't be read.
	for _, line := range strings.Split(stderr.String(), "\n") {
		if strings.HasPrefix(line, "du:") || strings.HasPrefix(line, "find:") {
			r.Partial = true
		}
	}
	return r, true, nil
}

// /proc/mounts writes a space as \040, a tab as \011 and so on.
func unescapeMount(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// parseSizes reads sizeScript's records. started is the script having run
// (the U marker came); complete is its end marker.
func parseSizes(dir string, data []byte) (r FolderSizes, complete, started bool) {
	r.Path = dir
	state := ""
	seen := map[string]bool{}
	mounts := map[string]bool{}
	var dirs, files []SizeEntry
	for _, rec := range bytes.Split(data, []byte{0}) {
		s := string(rec)
		switch s {
		case "U", "M", "D", "F":
			if s == "U" {
				started = true
			}
			if started {
				state = s
				continue
			}
		case "E":
			if started {
				complete = true
				state = ""
				continue
			}
		}
		if !started || s == "" {
			continue
		}
		switch state {
		case "U":
			r.Root = strings.TrimSpace(s) == "0"
		case "M":
			m := unescapeMount(s)
			if m != dir && path.Dir(m) == dir {
				mounts[path.Base(m)] = true
			}
		case "D", "F":
			size, name, ok := strings.Cut(s, "\t")
			n, err := strconv.ParseInt(size, 10, 64)
			if !ok || err != nil || n < 0 {
				continue
			}
			if state == "F" {
				if name == "" || strings.Contains(name, "/") {
					continue
				}
				files = append(files, SizeEntry{Name: name, Size: n * 512})
				continue
			}
			if name == "." {
				r.Total = n
				continue
			}
			name = strings.TrimPrefix(name, "./")
			if name == "" || strings.Contains(name, "/") || seen[name] {
				continue
			}
			seen[name] = true
			dirs = append(dirs, SizeEntry{Name: name, Size: n, Dir: true})
		}
	}
	r.Cut = len(dirs) >= sizeDirs
	// A mount point under dir: du -x leaves it out, but it is a folder the
	// user will look for. Opening it reads that filesystem.
	for i := range dirs {
		if mounts[dirs[i].Name] {
			dirs[i].Mount = true
			delete(mounts, dirs[i].Name)
		}
	}
	listed := int64(0)
	for _, e := range append(dirs, files...) {
		if !e.Mount {
			listed += e.Size
		}
	}
	for m := range mounts {
		dirs = append(dirs, SizeEntry{Name: m, Dir: true, Mount: true})
	}
	r.Entries = append(dirs, files...)
	sort.SliceStable(r.Entries, func(i, j int) bool {
		a, b := r.Entries[i], r.Entries[j]
		if a.Mount != b.Mount {
			return !a.Mount
		}
		if a.Size != b.Size {
			return a.Size > b.Size
		}
		return a.Name < b.Name
	})
	if r.Total < listed {
		r.Total = listed
	}
	r.Rest = r.Total - listed
	if r.Entries == nil {
		r.Entries = []SizeEntry{}
	}
	return r, complete, started
}
