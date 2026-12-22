package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/sftp"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Background transfers. Each upload or download action becomes one batch;
// batches run in order, one file at a time, on an SFTP connection of their
// own, so browsing, the editor and every other view stay usable meanwhile.
// Files are written to a hidden temporary name and renamed into place, so a
// failed or cancelled transfer never leaves a partial file under the real name.

const (
	batchFileLimit  = 50000
	batchErrorLimit = 50
)

var errCanceled = errors.New("ยกเลิกแล้ว")

// transferPace (nanoseconds) slows every chunk; only tests set it, to cancel mid-file.
var transferPace atomic.Int64

type Transfer struct {
	ID        int
	Upload    bool
	Label     string // What was chosen: a file, a folder or "N รายการ".
	From, To  string // Source and destination, for display.
	Overwrite bool
	State     string // queued, running, done, failed (some files), canceled
	Files     int    // Files known so far; a remote folder is listed when its turn comes.
	Finished  int    // Files handled: sent, skipped or failed.
	Skipped   int
	Failed    int
	Bytes     int64
	Done      int64 // Bytes handled, including skipped and failed files.
	Moved     int64 // Bytes actually sent.
	Current   string
	Errors    []string // First failures and skips, "name: reason".
	Started   int64    // Unix milliseconds.
	Ended     int64
}

type transferItem struct {
	rel    string // Slash path inside the batch, shown in messages.
	local  string
	remote string
	size   int64
	dir    bool
	expand bool // A remote name whose type is read when the batch runs.
}

type transferBatch struct {
	Transfer
	epoch    uint64
	exact    bool // One file saved under the name chosen in a save dialog.
	items    []transferItem
	canceled atomic.Bool
	done     atomic.Int64
	moved    atomic.Int64
}

type transferQueue struct {
	mu      sync.Mutex
	batches []*transferBatch
	next    int
	running bool
	// Used only by the one worker goroutine; handed over under mu.
	link   *transport
	client *sftp.Client
	epoch  uint64
}

type droppedFiles struct {
	mu    sync.Mutex
	id    int
	paths []string
	at    time.Time
}

// abort cancels every unfinished batch. reset calls it with the workspace
// lock held, which is safe because nothing holds q.mu while waiting for d.mu.
// The worker stops at its next chunk, removes its temporary file and closes
// the link once idle.
func (q *transferQueue) abort() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, b := range q.batches {
		if b.State == "queued" || b.State == "running" {
			b.canceled.Store(true)
		}
		if b.State == "queued" {
			b.finish("canceled")
		}
	}
}

// finish needs q.mu.
func (b *transferBatch) finish(state string) {
	b.State, b.Current, b.Ended = state, "", time.Now().UnixMilli()
}

// note needs q.mu.
func (b *transferBatch) note(rel, reason string) {
	if len(b.Errors) < batchErrorLimit {
		b.Errors = append(b.Errors, rel+": "+reason)
	} else if len(b.Errors) == batchErrorLimit {
		b.Errors = append(b.Errors, "…")
	}
}

func remoteFolder(dir string) bool { return dir == "/" || validPath(dir) }

// localSafe rejects names that would leave the destination folder or that
// Windows cannot store.
func localSafe(name string) bool {
	if !filepath.IsLocal(name) {
		return false
	}
	return goruntime.GOOS != "windows" || !strings.ContainsAny(name, `\/:*?"<>|`)
}

func transferError(err error) string {
	switch {
	case errors.Is(err, errCanceled):
		return errCanceled.Error()
	case errors.Is(err, fs.ErrPermission):
		return "ไม่มีสิทธิ์"
	case errors.Is(err, fs.ErrNotExist):
		return "ไม่พบไฟล์หรือโฟลเดอร์"
	case errors.Is(err, fs.ErrExist):
		return "มีชื่อนี้อยู่แล้ว"
	}
	return firstLine(err.Error())
}

func tempName() string {
	b := make([]byte, 8)
	rand.Read(b)
	return ".blushell-" + hex.EncodeToString(b) + ".part"
}

func (d *Desktop) UploadFiles(dir string, overwrite bool) (int, error) {
	if !remoteFolder(dir) {
		return 0, errors.New("โฟลเดอร์ปลายทางไม่ถูกต้อง")
	}
	paths, err := runtime.OpenMultipleFilesDialog(d.ctx, runtime.OpenDialogOptions{Title: "เลือกไฟล์เพื่ออัปโหลดไปยัง " + dir})
	if err != nil || len(paths) == 0 {
		return 0, err
	}
	return d.queueUpload(dir, paths, overwrite)
}

func (d *Desktop) UploadFolder(dir string, overwrite bool) (int, error) {
	if !remoteFolder(dir) {
		return 0, errors.New("โฟลเดอร์ปลายทางไม่ถูกต้อง")
	}
	folder, err := runtime.OpenDirectoryDialog(d.ctx, runtime.OpenDialogOptions{Title: "เลือกโฟลเดอร์เพื่ออัปโหลดไปยัง " + dir})
	if err != nil || folder == "" {
		return 0, err
	}
	return d.queueUpload(dir, []string{folder}, overwrite)
}

// fileDrop keeps the paths of an OS drop in Go and tells the page only the
// names: the webview never supplies a local path, it can only accept a drop.
func (d *Desktop) fileDrop(_, _ int, paths []string) {
	if len(paths) == 0 {
		return
	}
	d.dropped.mu.Lock()
	d.dropped.id++
	d.dropped.paths, d.dropped.at = paths, time.Now()
	id := d.dropped.id
	d.dropped.mu.Unlock()
	names := make([]string, 0, min(len(paths), 20))
	for _, p := range paths[:min(len(paths), 20)] {
		names = append(names, filepath.Base(p))
	}
	if d.ctx != nil {
		runtime.EventsEmit(d.ctx, "blu:drop", map[string]any{"ID": id, "Names": names, "Count": len(paths)})
	}
}

func (d *Desktop) UploadDropped(id int, dir string, overwrite bool) (int, error) {
	if !remoteFolder(dir) {
		return 0, errors.New("โฟลเดอร์ปลายทางไม่ถูกต้อง")
	}
	d.dropped.mu.Lock()
	paths := d.dropped.paths
	fresh := id == d.dropped.id && time.Since(d.dropped.at) < 10*time.Minute
	d.dropped.paths = nil
	d.dropped.mu.Unlock()
	if !fresh || len(paths) == 0 {
		return 0, errors.New("ไม่พบไฟล์ที่ลากมาวาง กรุณาลากมาวางใหม่")
	}
	return d.queueUpload(dir, paths, overwrite)
}

// DownloadFile saves one remote file under the name chosen in the dialog.
func (d *Desktop) DownloadFile(name string, overwrite bool) (bool, error) {
	if !validPath(name) {
		return false, errors.New("ชื่อไฟล์ไม่ถูกต้อง")
	}
	base := path.Base(name)
	if !localSafe(base) {
		base = "download"
	}
	local, err := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{Title: "ดาวน์โหลดไปยัง", DefaultFilename: base})
	if err != nil || local == "" {
		return false, err
	}
	_, err = d.queueDownload(path.Dir(name), []string{path.Base(name)}, "", local, overwrite)
	return err == nil, err
}

// DownloadSelected copies files and folders of one remote folder into a
// local folder chosen in the dialog.
func (d *Desktop) DownloadSelected(dir string, names []string, overwrite bool) (int, error) {
	if !remoteFolder(dir) || len(names) == 0 {
		return 0, errors.New("เลือกไฟล์หรือโฟลเดอร์ที่จะดาวน์โหลด")
	}
	local, err := runtime.OpenDirectoryDialog(d.ctx, runtime.OpenDialogOptions{Title: "เลือกโฟลเดอร์บนเครื่องนี้สำหรับเก็บไฟล์", CanCreateDirectories: true})
	if err != nil || local == "" {
		return 0, err
	}
	return d.queueDownload(dir, names, local, "", overwrite)
}

func (d *Desktop) queueUpload(dir string, paths []string, overwrite bool) (int, error) {
	b := &transferBatch{Transfer: Transfer{Upload: true, To: dir, Overwrite: overwrite, From: filepath.Dir(paths[0])}}
	add := func(item transferItem) error {
		if len(b.items) >= batchFileLimit {
			return fmt.Errorf("อัปโหลดได้ครั้งละไม่เกิน %d รายการ", batchFileLimit)
		}
		b.items = append(b.items, item)
		if !item.dir {
			b.Files++
			b.Bytes += item.size
		}
		return nil
	}
	for _, p := range paths {
		name := filepath.Base(p)
		// What the person chose is followed even when it is a link; links
		// inside a chosen folder are not, so a walk cannot loop or escape.
		info, err := os.Stat(p)
		switch {
		case err != nil:
			b.note(name, transferError(err))
			b.Failed++
		case !validName(name):
			b.note(name, "ชื่อไฟล์ใช้บนเซิร์ฟเวอร์ไม่ได้")
			b.Failed++
		case info.Mode().IsRegular():
			if err := add(transferItem{rel: name, local: p, remote: path.Join(dir, name), size: info.Size()}); err != nil {
				return 0, err
			}
		case info.IsDir():
			// A chosen folder that is itself a link is followed; WalkDir would not.
			root, err := filepath.EvalSymlinks(p)
			if err != nil {
				b.note(name, transferError(err))
				b.Failed++
				continue
			}
			err = filepath.WalkDir(root, func(local string, entry fs.DirEntry, err error) error {
				rel := name
				if local != root {
					r, _ := filepath.Rel(root, local)
					rel = name + "/" + filepath.ToSlash(r)
				}
				if err != nil {
					b.note(rel, transferError(err))
					b.Failed++
					if entry != nil && entry.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				if !validName(entry.Name()) && local != root {
					b.note(rel, "ชื่อไฟล์ใช้บนเซิร์ฟเวอร์ไม่ได้")
					b.Failed++
					if entry.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				remote := path.Join(dir, rel)
				switch {
				case entry.IsDir():
					return add(transferItem{rel: rel, remote: remote, dir: true})
				case entry.Type().IsRegular():
					info, err := entry.Info()
					if err != nil {
						b.note(rel, transferError(err))
						b.Failed++
						return nil
					}
					return add(transferItem{rel: rel, local: local, remote: remote, size: info.Size()})
				}
				b.note(rel, "ข้ามลิงก์หรือไฟล์พิเศษ")
				b.Skipped++
				return nil
			})
			if err != nil {
				return 0, err
			}
		default:
			b.note(name, "ข้ามไฟล์พิเศษ")
			b.Skipped++
		}
	}
	b.Label = filepath.Base(paths[0])
	if len(paths) > 1 {
		b.Label = fmt.Sprintf("%d รายการ", len(paths))
	}
	b.Files += b.Failed + b.Skipped
	b.Finished = b.Failed + b.Skipped
	return b.Files, d.enqueue(b)
}

func (d *Desktop) queueDownload(dir string, names []string, localDir, exact string, overwrite bool) (int, error) {
	b := &transferBatch{Transfer: Transfer{From: dir, To: localDir, Overwrite: overwrite}, exact: exact != ""}
	if b.exact {
		b.To = exact
	}
	for _, name := range names {
		if !validName(name) {
			return 0, errors.New("ชื่อไฟล์ไม่ถูกต้อง")
		}
		local := exact
		if local == "" {
			if !localSafe(name) {
				b.note(name, "ชื่อนี้บันทึกบนเครื่องนี้ไม่ได้")
				b.Failed++
				continue
			}
			local = filepath.Join(localDir, name)
		}
		b.items = append(b.items, transferItem{rel: name, local: local, remote: path.Join(dir, name), expand: true})
	}
	b.Label = names[0]
	if len(names) > 1 {
		b.Label = fmt.Sprintf("%d รายการ", len(names))
	}
	b.Files = b.Failed
	b.Finished = b.Failed
	return len(names), d.enqueue(b)
}

func (d *Desktop) enqueue(b *transferBatch) error {
	d.mu.Lock()
	b.epoch = d.epoch
	online := d.access != nil
	d.mu.Unlock()
	if !online {
		return offline
	}
	q := &d.transfers
	q.mu.Lock()
	q.next++
	b.ID = q.next
	b.State = "queued"
	b.done.Store(int64(0))
	q.batches = append(q.batches, b)
	start := !q.running
	q.running = true
	q.mu.Unlock()
	if start {
		go d.transferWorker()
	}
	return nil
}

func (d *Desktop) Transfers() []Transfer {
	d.mu.Lock()
	epoch := d.epoch
	d.mu.Unlock()
	q := &d.transfers
	q.mu.Lock()
	defer q.mu.Unlock()
	list := []Transfer{}
	kept := q.batches[:0]
	for _, b := range q.batches {
		if b.epoch != epoch {
			// The previous server's batches: keep only one still cleaning up.
			if b.State == "running" {
				kept = append(kept, b)
			}
			continue
		}
		kept = append(kept, b)
		t := b.Transfer
		t.Done, t.Moved = b.done.Load(), b.moved.Load()
		t.Errors = append([]string(nil), b.Errors...)
		list = append(list, t)
	}
	q.batches = kept
	return list
}

func (d *Desktop) CancelTransfer(id int) error {
	q := &d.transfers
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, b := range q.batches {
		if b.ID == id {
			if b.State == "queued" {
				b.canceled.Store(true)
				b.finish("canceled")
			} else if b.State == "running" {
				b.canceled.Store(true)
			}
			return nil
		}
	}
	return errors.New("ไม่พบงานโอนไฟล์นี้")
}

// ClearTransfers forgets finished batches.
func (d *Desktop) ClearTransfers() {
	q := &d.transfers
	q.mu.Lock()
	defer q.mu.Unlock()
	kept := q.batches[:0]
	for _, b := range q.batches {
		if b.State == "queued" || b.State == "running" {
			kept = append(kept, b)
		}
	}
	q.batches = kept
}

func (d *Desktop) transferWorker() {
	q := &d.transfers
	for {
		q.mu.Lock()
		var b *transferBatch
		for _, c := range q.batches {
			if c.State == "queued" {
				b = c
				break
			}
		}
		if b == nil {
			// Close inside the lock: once running is false a new worker may
			// start, and the link must be gone before it looks.
			q.closeLink()
			q.running = false
			q.mu.Unlock()
			return
		}
		b.State, b.Started = "running", time.Now().UnixMilli()
		q.mu.Unlock()
		d.runBatch(b)
	}
}

func (q *transferQueue) closeLink() {
	if q.link != nil {
		q.link.Close()
	}
	q.link, q.client = nil, nil
}

// connect returns the worker's SFTP client for this login, reconnecting
// when the login changed or the link died. Called only by the worker.
func (d *Desktop) transferClient(epoch uint64) (*sftp.Client, error) {
	q := &d.transfers
	d.mu.Lock()
	reach, current := d.access, d.epoch
	d.mu.Unlock()
	if reach == nil || current != epoch {
		return nil, errCanceled
	}
	if q.client != nil && q.epoch == epoch {
		q.link.netConn.SetDeadline(time.Now().Add(15 * time.Second))
		_, _, err := q.link.SendRequest("keepalive@openssh.com", true, nil)
		q.link.netConn.SetDeadline(time.Time{})
		if err == nil {
			return q.client, nil
		}
	}
	q.closeLink()
	link, err := reach.open()
	if err != nil {
		return nil, err
	}
	link.netConn.SetDeadline(time.Now().Add(15 * time.Second))
	client, err := sftp.NewClient(link.Client, sftp.UseConcurrentWrites(true))
	if err != nil {
		link.Close()
		return nil, errors.New("เปิด SFTP ไม่ได้ ตรวจสอบว่า SSH Server อนุญาต SFTP")
	}
	// Transfers have no deadline; keepalive closes a dead link instead.
	link.netConn.SetDeadline(time.Time{})
	q.link, q.client, q.epoch = link, client, epoch
	return client, nil
}

func (d *Desktop) runBatch(b *transferBatch) {
	q := &d.transfers
	update := func(fn func()) {
		q.mu.Lock()
		fn()
		q.mu.Unlock()
	}
	end := func() {
		update(func() {
			switch {
			case b.canceled.Load():
				b.finish("canceled")
			case b.Failed > 0:
				b.finish("failed")
			default:
				b.finish("done")
			}
		})
	}
	c, err := d.transferClient(b.epoch)
	if err != nil {
		update(func() {
			if !errors.Is(err, errCanceled) {
				b.note(b.Label, transferError(err))
			}
			b.Failed = b.Files - b.Finished
			if b.Failed == 0 {
				b.Failed = 1
			}
		})
		if errors.Is(err, errCanceled) {
			b.canceled.Store(true)
		}
		end()
		return
	}
	if !b.Upload {
		update(func() { b.Current = "กำลังอ่านรายการไฟล์…" })
		d.expandDownload(c, b)
	}
	lost := ""
	for _, item := range b.items {
		if b.canceled.Load() {
			break
		}
		if lost != "" {
			// The link is gone and reconnecting failed: report the rest at once.
			b.done.Add(item.size)
			update(func() {
				if !item.dir {
					b.Finished++
					b.Failed++
				}
			})
			continue
		}
		if item.dir {
			if err := makeFolder(c, item, b.Upload); err != nil {
				update(func() { b.note(item.rel, transferError(err)) })
			}
			continue
		}
		update(func() { b.Current = item.rel })
		before := b.moved.Load()
		var skipped bool
		if b.Upload {
			skipped, err = putFile(c, item, b)
		} else {
			skipped, err = getFile(c, item, b)
		}
		if err != nil && !b.canceled.Load() {
			// A dead link fails every later file; reconnect once and retry,
			// which is safe because nothing reached its final name.
			fresh, e := d.transferClient(b.epoch)
			if e != nil && !errors.Is(e, errCanceled) {
				lost = transferError(e)
			}
			if e == nil && fresh != c {
				c = fresh
				b.done.Add(before - b.moved.Load())
				before = b.moved.Load()
				if b.Upload {
					skipped, err = putFile(c, item, b)
				} else {
					skipped, err = getFile(c, item, b)
				}
			}
		}
		// Count a skipped or failed file as handled so the bar reaches the end.
		b.done.Add(item.size - (b.moved.Load() - before))
		update(func() {
			b.Finished++
			switch {
			case skipped:
				b.Skipped++
				b.note(item.rel, "มีชื่อนี้อยู่แล้ว · ข้าม")
			case err != nil && !errors.Is(err, errCanceled):
				b.Failed++
				b.note(item.rel, transferError(err))
			}
		})
	}
	if lost != "" {
		update(func() { b.note("การเชื่อมต่อ SFTP", lost) })
	}
	end()
}

// expandDownload reads the type of every chosen remote name and lists
// chosen folders, before any byte moves, so the totals are known.
func (d *Desktop) expandDownload(c *sftp.Client, b *transferBatch) {
	q := &d.transfers
	var items []transferItem
	var notes []string
	failed, skipped := 0, 0
	for _, item := range b.items {
		info, err := c.Lstat(item.remote)
		switch {
		case err != nil:
			notes = append(notes, item.rel+": "+transferError(err))
			failed++
		case info.Mode().IsRegular():
			item.expand, item.size = false, info.Size()
			items = append(items, item)
		case info.IsDir() && !b.exact:
			walker := c.Walk(item.remote)
			for walker.Step() {
				if len(items) >= batchFileLimit {
					notes = append(notes, item.rel+": "+fmt.Sprintf("ดาวน์โหลดได้ครั้งละไม่เกิน %d รายการ", batchFileLimit))
					failed++
					break
				}
				sub := strings.TrimPrefix(walker.Path(), item.remote) // "" or "/a/b"
				rel := item.rel + sub
				if err := walker.Err(); err != nil {
					notes = append(notes, rel+": "+transferError(err))
					failed++
					continue
				}
				st := walker.Stat()
				local := filepath.Join(item.local, filepath.FromSlash(sub))
				if sub != "" && (!validName(path.Base(sub)) || !localSafe(path.Base(sub))) {
					notes = append(notes, rel+": ชื่อนี้บันทึกบนเครื่องนี้ไม่ได้")
					failed++
					if st.IsDir() {
						walker.SkipDir()
					}
					continue
				}
				switch {
				case st.IsDir():
					items = append(items, transferItem{rel: rel, local: local, remote: walker.Path(), dir: true})
				case st.Mode().IsRegular():
					items = append(items, transferItem{rel: rel, local: local, remote: walker.Path(), size: st.Size()})
				default:
					notes = append(notes, rel+": ข้ามลิงก์หรือไฟล์พิเศษ")
					skipped++
				}
			}
		case info.IsDir():
			notes = append(notes, item.rel+": เลือกโฟลเดอร์ปลายทางเพื่อดาวน์โหลดทั้งโฟลเดอร์")
			failed++
		default:
			notes = append(notes, item.rel+": ข้ามลิงก์หรือไฟล์พิเศษ")
			skipped++
		}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	b.items = items
	for _, n := range notes {
		rel, reason, _ := strings.Cut(n, ": ")
		b.note(rel, reason)
	}
	b.Failed += failed
	b.Skipped += skipped
	b.Finished += failed + skipped
	b.Files += failed + skipped
	for _, item := range items {
		if !item.dir {
			b.Files++
			b.Bytes += item.size
		}
	}
	b.Current = ""
}

func makeFolder(c *sftp.Client, item transferItem, upload bool) error {
	if upload {
		if err := c.Mkdir(item.remote); err != nil {
			if info, e := c.Lstat(item.remote); e != nil || !info.IsDir() {
				return err
			}
		}
		return nil
	}
	if err := os.Mkdir(item.local, 0o755); err != nil {
		if info, e := os.Lstat(item.local); e != nil || !info.IsDir() {
			return err
		}
	}
	return nil
}

type sendReader struct {
	f    *os.File
	size int64
	b    *transferBatch
}

func (r *sendReader) Read(p []byte) (int, error) {
	if r.b.canceled.Load() {
		return 0, errCanceled
	}
	if pace := transferPace.Load(); pace > 0 {
		time.Sleep(time.Duration(pace))
	}
	n, err := r.f.Read(p)
	r.b.moved.Add(int64(n))
	r.b.done.Add(int64(n))
	return n, err
}

// Size lets pkg/sftp send many packets at once (File.ReadFrom).
func (r *sendReader) Size() int64 { return r.size }

type receiveWriter struct {
	f *os.File
	b *transferBatch
}

func (w *receiveWriter) Write(p []byte) (int, error) {
	if w.b.canceled.Load() {
		return 0, errCanceled
	}
	if pace := transferPace.Load(); pace > 0 {
		time.Sleep(time.Duration(pace))
	}
	n, err := w.f.Write(p)
	w.b.moved.Add(int64(n))
	w.b.done.Add(int64(n))
	return n, err
}

// putFile uploads to a hidden name beside the target, then renames it into
// place. A replaced file keeps its permissions and, when allowed, its owner.
func putFile(c *sftp.Client, item transferItem, b *transferBatch) (bool, error) {
	old, err := c.Lstat(item.remote)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if exists && !b.Overwrite {
		return true, nil
	}
	if exists && !old.Mode().IsRegular() {
		return false, errors.New("ปลายทางเป็นโฟลเดอร์หรือลิงก์ จึงไม่เขียนทับ")
	}
	src, err := os.Open(item.local)
	if err != nil {
		return false, err
	}
	defer src.Close()
	tmp := path.Join(path.Dir(item.remote), tempName())
	dst, err := c.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return false, err
	}
	mode := os.FileMode(0o600)
	if exists {
		mode = old.Mode().Perm()
	}
	if err = dst.Chmod(mode); err == nil {
		if exists {
			if st, ok := old.Sys().(*sftp.FileStat); ok {
				c.Chown(tmp, int(st.UID), int(st.GID)) // Only root may change it; the rest keep their own.
			}
		}
		_, err = dst.ReadFrom(&sendReader{f: src, size: item.size, b: b})
	}
	if e := dst.Close(); err == nil {
		err = e
	}
	if err == nil {
		if exists {
			err = c.PosixRename(tmp, item.remote)
		} else {
			// Plain SFTP rename refuses an existing name, so a file that
			// appeared meanwhile is not replaced.
			err = c.Rename(tmp, item.remote)
		}
	}
	if err != nil {
		c.Remove(tmp)
		return false, err
	}
	return false, nil
}

// getFile downloads to a hidden name in the destination folder, then moves
// it into place without replacing a file unless overwrite was chosen.
func getFile(c *sftp.Client, item transferItem, b *transferBatch) (bool, error) {
	old, err := os.Lstat(item.local)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if exists && !b.Overwrite {
		return true, nil
	}
	if exists && !old.Mode().IsRegular() {
		return false, errors.New("ปลายทางเป็นโฟลเดอร์หรือลิงก์ จึงไม่เขียนทับ")
	}
	info, err := c.Lstat(item.remote)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("ดาวน์โหลดได้เฉพาะไฟล์ปกติ")
	}
	src, err := c.Open(item.remote)
	if err != nil {
		return false, err
	}
	defer src.Close()
	tmp := filepath.Join(filepath.Dir(item.local), tempName())
	dst, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false, err
	}
	_, err = src.WriteTo(&receiveWriter{f: dst, b: b})
	if e := dst.Close(); err == nil {
		err = e
	}
	if err == nil && exists {
		os.Chmod(tmp, old.Mode().Perm())
		err = os.Rename(tmp, item.local)
	} else if err == nil {
		// A hard link fails if the name appeared meanwhile; some drives
		// (FAT, exFAT) have none, so fall back to a checked rename.
		if err = os.Link(tmp, item.local); err == nil {
			os.Remove(tmp)
		} else if errors.Is(err, fs.ErrExist) {
			err = fs.ErrExist
		} else if _, e := os.Lstat(item.local); e == nil {
			err = fs.ErrExist
		} else {
			err = os.Rename(tmp, item.local)
		}
	}
	if err != nil {
		os.Remove(tmp)
		return false, err
	}
	return false, nil
}
