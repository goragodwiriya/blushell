package main

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestParseSizes(t *testing.T) {
	rec := func(parts ...string) []byte { return []byte(strings.Join(parts, "\x00") + "\x00") }
	data := rec("U", "0", "M", "/", "/srv/data", `/srv/with\040space`, "/srv/data/deeper", "/proc",
		"D", "20000\t.", "5000\t./www", "3000\t./odd\nname", "100\t./data", "bad line", "7\t./a/b",
		"F", "8\tbig.iso", "2\tsmall", "E")
	r, complete, started := parseSizes("/srv", data)
	if !complete || !started || !r.Root || r.Total != 20000 {
		t.Fatal(r, complete, started)
	}
	var names []string
	for _, e := range r.Entries {
		names = append(names, e.Name)
	}
	// Biggest first, mount points last; the nested mount and a path that
	// is not a child are left out.
	if strings.Join(names, "|") != "www|big.iso|odd\nname|small|data|with space" {
		t.Fatalf("%q", names)
	}
	if r.Entries[1].Size != 4096 || r.Entries[1].Dir || !r.Entries[0].Dir || !r.Entries[4].Mount || !r.Entries[5].Mount || r.Entries[5].Size != 0 {
		t.Fatal(r.Entries)
	}
	// data is a mount point: what du -x counted under it is not listed.
	if r.Rest != 20000-4096-5000-3000-1024 {
		t.Fatal("rest", r.Rest)
	}
	// Nothing ran: sudo refused before the script.
	if _, _, started := parseSizes("/", []byte("sudo: a password is required\n")); started {
		t.Fatal("started without the marker")
	}
	// Cut short: no end marker.
	if _, complete, _ := parseSizes("/", rec("U", "1", "D", "10\t.")); complete {
		t.Fatal("complete without E")
	}
	if dir, ok := sizeFolder("/srv/"); !ok || dir != "/srv" {
		t.Fatal(dir)
	}
	for _, bad := range []string{"", "srv", "/srv/../etc", "/a\nb", "/a//b"} {
		if _, ok := sizeFolder(bad); ok {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func sizeDesktop(t *testing.T) *Desktop {
	pub, key, _ := ed25519.GenerateKey(nil)
	signer, _ := ssh.NewSignerFromKey(key)
	user, _ := ssh.NewPublicKey(pub)
	return signedInDesktop(t, newExecServer(t, user, ""), signer)
}

func sizeSudo(t *testing.T, body string) {
	program := filepath.Join(t.TempDir(), "sudo")
	os.WriteFile(program, []byte("#!/bin/sh\n"+body), 0o755)
	saved := sudoProgram
	t.Cleanup(func() { sudoProgram = saved })
	sudoProgram = program
}

func TestFolderSizes(t *testing.T) {
	d := sizeDesktop(t)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "big", "inner"), 0o755)
	os.MkdirAll(filepath.Join(dir, "small"), 0o755)
	os.MkdirAll(filepath.Join(dir, "a b\nc"), 0o755)
	os.WriteFile(filepath.Join(dir, "big", "inner", "blob"), make([]byte, 3<<20), 0o644)
	os.WriteFile(filepath.Join(dir, "top.bin"), make([]byte, 1<<20), 0o644)
	os.WriteFile(filepath.Join(dir, "small", "x"), []byte("x"), 0o644)
	// sudo that wants a password: the account reads it.
	sizeSudo(t, "echo 'sudo: a password is required' >&2\nexit 1\n")
	r, err := d.FolderSizes(dir + "/")
	if err != nil {
		t.Fatal(err)
	}
	if r.Path != dir || r.Total < 4<<20 || len(r.Entries) != 4 || r.Entries[0].Name != "big" || !r.Entries[0].Dir || r.Entries[1].Name != "top.bin" || r.Entries[1].Dir {
		t.Fatalf("%+v", r)
	}
	odd := false
	for _, e := range r.Entries {
		odd = odd || e.Name == "a b\nc" && e.Dir
	}
	if !odd || r.Partial || r.Cut {
		t.Fatalf("%+v", r)
	}
	inner, err := d.FolderSizes(filepath.Join(dir, "big"))
	if err != nil || len(inner.Entries) != 1 || inner.Entries[0].Name != "inner" || inner.Entries[0].Size < 3<<20 {
		t.Fatalf("%+v %v", inner, err)
	}
	if _, err := d.FolderSizes(filepath.Join(dir, "none")); err != errSizeNoDir {
		t.Fatal("missing folder", err)
	}
	if _, err := d.FolderSizes("../etc"); err == nil {
		t.Fatal("relative path")
	}
	// sudo -n that works runs the script through it.
	sizeSudo(t, "[ \"$1\" = -n ] && shift\n[ \"$1\" = -- ] && shift\necho ran >"+filepath.Join(dir, "small", "sudo-ran")+"\nexec \"$@\"\n")
	if r, err = d.FolderSizes(dir); err != nil || r.Total == 0 {
		t.Fatal(r, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "small", "sudo-ran")); err != nil {
		t.Fatal("sudo was not used")
	}
}

// A read can be stopped, and one that runs out of time says so; neither
// falls back to a second read.
func TestFolderSizesStop(t *testing.T) {
	d := sizeDesktop(t)
	mark := filepath.Join(t.TempDir(), "runs")
	sizeSudo(t, "echo run >>"+mark+"\nsleep 5\n")
	done := make(chan error, 1)
	go func() {
		_, err := d.FolderSizes("/")
		done <- err
	}()
	time.Sleep(500 * time.Millisecond)
	d.CancelFolderSizes()
	select {
	case err := <-done:
		if err != errSizeCancelled {
			t.Fatal("cancel", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not stop the read")
	}
	defer func(saved time.Duration) { sizeWait = saved }(sizeWait)
	sizeWait = 300 * time.Millisecond
	if _, err := d.FolderSizes("/"); err != errSizeSlow {
		t.Fatal("slow", err)
	}
	if runs, _ := os.ReadFile(mark); strings.Count(string(runs), "run") != 2 {
		t.Fatalf("%q", runs)
	}
	if d.sizes.conn != nil {
		t.Fatal("a finished read is still kept")
	}
}
