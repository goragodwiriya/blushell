package main

import (
	"os"
	"path/filepath"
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
