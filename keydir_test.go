package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestKeyDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if got := keyDirectory(""); got != home {
		t.Fatalf("without ~/.ssh: got %q, want %q", got, home)
	}
	ssh := filepath.Join(home, ".ssh")
	if err := os.Mkdir(ssh, 0700); err != nil {
		t.Fatal(err)
	}
	if got := keyDirectory(""); got != ssh {
		t.Fatalf("with ~/.ssh: got %q, want %q", got, ssh)
	}
	keys := filepath.Join(home, "keys")
	if err := os.Mkdir(keys, 0700); err != nil {
		t.Fatal(err)
	}
	if got := keyDirectory(filepath.Join(keys, "id_ed25519")); got != keys {
		t.Fatalf("last key folder: got %q, want %q", got, keys)
	}
	if got := keyDirectory(filepath.Join(home, "gone", "id")); got != ssh {
		t.Fatalf("missing last folder: got %q, want %q", got, ssh)
	}
}

// Saved servers from BluPanel Desktop, the app's old name, carry over.
func TestAppDirMoves(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("AppData", root)
	dir, old := filepath.Join(root, "BluShell"), filepath.Join(root, "BluPanelDesktop")
	if got, err := appDir(); err != nil || got != dir {
		t.Fatalf("fresh: got %q, %v", got, err)
	}
	if err := os.MkdirAll(filepath.Join(old, "key-paths"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "profiles.json"), []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	name, err := profileFile()
	if err != nil || name != filepath.Join(dir, "profiles.json") {
		t.Fatalf("profile file: got %q, %v", name, err)
	}
	if b, err := os.ReadFile(name); err != nil || string(b) != "[]" {
		t.Fatalf("profiles not moved: %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "key-paths")); err != nil {
		t.Fatalf("key paths not moved: %v", err)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old folder left behind: %v", err)
	}
	// An old folder that turns up again is left alone.
	if err := os.Mkdir(old, 0700); err != nil {
		t.Fatal(err)
	}
	if got, _ := appDir(); got != dir {
		t.Fatalf("both folders: got %q", got)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("old folder touched: %v", err)
	}
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		return
	}
	// A move the system refuses keeps using the old folder.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(root, 0700) })
	if got, _ := appDir(); got != old {
		t.Fatalf("refused move: got %q, want %q", got, old)
	}
}
