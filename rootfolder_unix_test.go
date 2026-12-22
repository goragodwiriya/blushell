//go:build linux

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

// serverSFTP talks to OpenSSH's own sftp-server over pipes, as the root
// session does.
func serverSFTP(t *testing.T) *sftp.Client {
	t.Helper()
	program := ""
	for _, p := range []string{"/usr/lib/openssh/sftp-server", "/usr/libexec/openssh/sftp-server", "/usr/lib/ssh/sftp-server"} {
		if _, err := os.Stat(p); err == nil {
			program = p
			break
		}
	}
	if program == "" {
		t.Skip("no sftp-server")
	}
	cmd := exec.Command(program)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	c, err := sftp.NewClientPipe(out, in, sftp.UseConcurrentWrites(true))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); in.Close(); cmd.Wait() })
	return c
}

// sharedFolder is a folder other accounts can write to, with one file.
func sharedFolder(t *testing.T) string {
	t.Helper()
	saved := privateOwner
	privateOwner = uint32(os.Getuid())
	t.Cleanup(func() { privateOwner = saved })
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "shared")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "site.conf"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	return dir
}

func names(t *testing.T, dir string) string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range list {
		out = append(out, e.Name())
	}
	return strings.Join(out, " ")
}

// A shared folder is used through its open handle.
func TestRootFolder(t *testing.T) {
	c := serverSFTP(t)
	dir := sharedFolder(t)
	at, release, err := rootFolder(c, dir)
	if err != nil || at == dir {
		t.Fatal(at, err)
	}
	if err := os.Rename(dir, dir+"-new"); err != nil {
		t.Fatal(err)
	}
	if err := c.Mkdir(at + "/made"); err != nil {
		t.Fatal(err)
	}
	if got := names(t, dir+"-new"); got != "made site.conf" {
		t.Fatal(got)
	}
	release()
	if _, _, err := rootFolder(c, dir); err == nil {
		t.Fatal("found a folder that is gone")
	}
	if _, _, err := rootFolder(c, dir+"-new/site.conf"); err == nil {
		t.Fatal("a file was taken for a folder")
	}
}

// A save in a shared folder replaces the file and leaves nothing behind.
func TestSaveInSharedFolder(t *testing.T) {
	c := serverSFTP(t)
	dir := sharedFolder(t)
	name := filepath.Join(dir, "site.conf")
	f, err := readEditFile(c, name)
	if err != nil {
		t.Fatal(err)
	}
	kept := ""
	next, err := saveText(c, name, f.revision(), "new\n", true, func(old string) { kept = old })
	if err != nil || next.text != "new\n" || kept != "old\n" {
		t.Fatal(err, next, kept)
	}
	if b, _ := os.ReadFile(name); string(b) != "new\n" || names(t, dir) != "site.conf" {
		t.Fatal(string(b), names(t, dir))
	}
}
