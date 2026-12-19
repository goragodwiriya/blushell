package main

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// waitTransfers returns the queue once nothing is queued or running.
func waitTransfers(t *testing.T, d *Desktop) []Transfer {
	t.Helper()
	for range 600 {
		list := d.Transfers()
		busy := false
		for _, b := range list {
			busy = busy || b.State == "queued" || b.State == "running"
		}
		if !busy {
			return list
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("transfers did not finish")
	return nil
}

func lastTransfer(t *testing.T, d *Desktop) Transfer {
	t.Helper()
	list := waitTransfers(t, d)
	if len(list) == 0 {
		t.Fatal("no transfer")
	}
	return list[len(list)-1]
}

func waitMoving(t *testing.T, d *Desktop) Transfer {
	t.Helper()
	for range 200 {
		for _, b := range d.Transfers() {
			if b.State == "running" && b.Moved > 0 {
				return b
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("transfer did not start")
	return Transfer{}
}

func noLeftovers(t *testing.T, dir string) {
	t.Helper()
	filepath.WalkDir(dir, func(p string, _ fs.DirEntry, _ error) error {
		if strings.Contains(filepath.Base(p), ".blupanel-") {
			t.Fatal("temporary file left behind:", p)
		}
		return nil
	})
}

func TestTransferNames(t *testing.T) {
	for _, ok := range []string{"a.txt", "ภาพ.png", "x:y.log"} {
		if !localSafe(ok) && !strings.Contains(ok, ":") {
			t.Fatal("refused", ok)
		}
	}
	for _, bad := range []string{"..", "../x", "/etc/passwd", ""} {
		if localSafe(bad) {
			t.Fatal("accepted", bad)
		}
	}
	if !remoteFolder("/") || !remoteFolder("/srv/www") || remoteFolder("srv") || remoteFolder("/srv/../etc") {
		t.Fatal("remote folder check")
	}
	d := &Desktop{}
	if _, err := d.queueUpload("/tmp", []string{os.Args[0]}, false); !errors.Is(err, offline) {
		t.Fatal("offline upload", err)
	}
	if list := d.Transfers(); len(list) != 0 {
		t.Fatal(list)
	}
	if _, err := d.UploadDropped(1, "/tmp", false); err == nil {
		t.Fatal("upload without a drop")
	}
	d.fileDrop(0, 0, []string{"/x/a.txt"})
	d.dropped.mu.Lock()
	id := d.dropped.id
	d.dropped.mu.Unlock()
	if _, err := d.UploadDropped(id+1, "/tmp", false); err == nil {
		t.Fatal("accepted another drop's id")
	}
	if _, err := d.UploadDropped(id, "/tmp", false); err == nil || errors.Is(err, offline) {
		t.Fatal("stale drop", err) // The wrong id above consumed the paths.
	}
}

// testRemoteTransfers runs on a logged-in workspace from tests/openssh.sh,
// whose server is this computer, so remote paths are local temp folders.
func testRemoteTransfers(t *testing.T, d *Desktop, p Profile) {
	base := t.TempDir()
	src := filepath.Join(base, "site")
	for _, dir := range []string{"css", "empty", "ภาพ"} {
		os.MkdirAll(filepath.Join(src, dir), 0o755)
	}
	os.WriteFile(filepath.Join(src, "index.html"), []byte("<h1>x</h1>"), 0o644)
	os.WriteFile(filepath.Join(src, "css", "a.css"), []byte("body{}"), 0o644)
	os.WriteFile(filepath.Join(src, "ภาพ", "รูป.txt"), []byte("ก"), 0o644)
	os.Symlink("/etc/passwd", filepath.Join(src, "link"))
	remote := t.TempDir()

	// A folder upload keeps the tree, skips links and leaves no temporary files.
	if _, err := d.queueUpload(remote, []string{src}, false); err != nil {
		t.Fatal(err)
	}
	b := lastTransfer(t, d)
	if b.State != "done" || b.Files != 4 || b.Finished != 4 || b.Skipped != 1 || b.Done != b.Bytes || b.Bytes != int64(len("<h1>x</h1>body{}ก")) {
		t.Fatal("folder upload", b)
	}
	if len(b.Errors) != 1 || b.Errors[0] != "site/link: ข้ามลิงก์หรือไฟล์พิเศษ" {
		t.Fatal(b.Errors)
	}
	if got, _ := os.ReadFile(filepath.Join(remote, "site", "ภาพ", "รูป.txt")); string(got) != "ก" {
		t.Fatal("uploaded tree")
	}
	if info, err := os.Stat(filepath.Join(remote, "site", "empty")); err != nil || !info.IsDir() {
		t.Fatal("empty folder", err)
	}
	if _, err := os.Lstat(filepath.Join(remote, "site", "link")); err == nil {
		t.Fatal("uploaded a link")
	}
	noLeftovers(t, remote)

	// Download the folder back; a second run skips everything; overwrite refreshes.
	out := t.TempDir()
	if _, err := d.queueDownload(remote, []string{"site"}, out, "", false); err != nil {
		t.Fatal(err)
	}
	if b = lastTransfer(t, d); b.State != "done" || b.Files != 3 || b.Skipped != 0 {
		t.Fatal("folder download", b)
	}
	if got, _ := os.ReadFile(filepath.Join(out, "site", "css", "a.css")); string(got) != "body{}" {
		t.Fatal("downloaded tree")
	}
	if info, err := os.Stat(filepath.Join(out, "site", "empty")); err != nil || !info.IsDir() {
		t.Fatal("downloaded empty folder", err)
	}
	os.WriteFile(filepath.Join(remote, "site", "css", "a.css"), []byte("body{color:red}"), 0o644)
	d.queueDownload(remote, []string{"site"}, out, "", false)
	if b = lastTransfer(t, d); b.Skipped != 3 || b.Moved != 0 {
		t.Fatal("repeat download", b)
	}
	d.queueDownload(remote, []string{"site"}, out, "", true)
	if b = lastTransfer(t, d); b.State != "done" || b.Skipped != 0 {
		t.Fatal("overwrite download", b)
	}
	if got, _ := os.ReadFile(filepath.Join(out, "site", "css", "a.css")); string(got) != "body{color:red}" {
		t.Fatal("overwritten download", string(got))
	}
	noLeftovers(t, out)
	d.queueDownload(remote, []string{"site", "missing"}, t.TempDir(), "", false)
	if b = lastTransfer(t, d); b.State != "failed" || b.Failed != 1 || b.Errors[0] != "missing: ไม่พบไฟล์หรือโฟลเดอร์" {
		t.Fatal("partial failure", b)
	}
	// A save dialog names one file; a folder there is refused.
	d.queueDownload(remote, []string{"site"}, "", filepath.Join(out, "x"), false)
	if b = lastTransfer(t, d); b.State != "failed" {
		t.Fatal("folder to a file name", b)
	}

	// Cancel mid-file. Browsing has its own connection and stays responsive.
	blob := make([]byte, 3<<20)
	rand.Read(blob)
	big := filepath.Join(base, "big.bin")
	os.WriteFile(big, blob, 0o600)
	transferPace.Store(int64(20 * time.Millisecond))
	defer transferPace.Store(0)
	d.queueUpload(remote, []string{big}, false)
	d.queueUpload(remote, []string{filepath.Join(src, "index.html")}, false)
	running := waitMoving(t, d)
	started := time.Now()
	if _, err := d.Files(remote, false); err != nil || time.Since(started) > 3*time.Second {
		t.Fatal("browsing blocked by a transfer", err)
	}
	list := d.Transfers()
	queued := list[len(list)-1]
	if queued.State != "queued" {
		t.Fatal("second batch", queued)
	}
	if d.CancelTransfer(queued.ID) != nil || d.CancelTransfer(running.ID) != nil {
		t.Fatal("cancel")
	}
	list = waitTransfers(t, d)
	if a, b := list[len(list)-2], list[len(list)-1]; a.State != "canceled" || b.State != "canceled" || b.Started != 0 {
		t.Fatal("canceled batches", a, b)
	}
	if _, err := os.Lstat(filepath.Join(remote, "big.bin")); err == nil {
		t.Fatal("cancelled upload left the file")
	}
	if _, err := os.Lstat(filepath.Join(remote, "index.html")); err == nil {
		t.Fatal("cancelled queued batch ran")
	}
	noLeftovers(t, remote)
	d.ClearTransfers()
	if len(d.Transfers()) != 0 {
		t.Fatal("clear")
	}

	// Disconnecting cancels the queue; the worker still removes its temporary file.
	other := &Desktop{path: os.Getenv("BLU_TEST_KEY"), selected: p}
	if _, err := other.Login(p, false, "", true, ""); err != nil {
		t.Fatal(err)
	}
	other.queueUpload(remote, []string{big}, false)
	waitMoving(t, other)
	other.Disconnect()
	for i := 0; ; i++ {
		other.transfers.mu.Lock()
		idle := !other.transfers.running
		state := other.transfers.batches[0].State
		other.transfers.mu.Unlock()
		if idle {
			if state != "canceled" {
				t.Fatal("after disconnect", state)
			}
			break
		}
		if i == 200 {
			t.Fatal("worker kept running after disconnect")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(other.Transfers()) != 0 {
		t.Fatal("previous session's batch listed")
	}
	noLeftovers(t, remote)
	if _, err := os.Lstat(filepath.Join(remote, "big.bin")); err == nil {
		t.Fatal("upload finished after disconnect")
	}
}
