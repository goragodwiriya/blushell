package main

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestTarget(t *testing.T) {
	for _, s := range []string{"::1", "node.example.com", "192.0.2.2"} {
		if !(Target{s, 22, "ops"}).valid() {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"-option", "name;id", "ssh://user@host", "host\n", ""} {
		if (Target{s, 22, "ops"}).valid() {
			t.Fatal(s)
		}
	}
	if (Target{"host", 0, "ops"}).valid() || (Target{"host", 22, "a b"}).valid() {
		t.Fatal("invalid target")
	}
}

func TestParse(t *testing.T) {
	const fixture = "banner\nBLU1\nweb\nDebian\n6.1\n1200\n4\n100 20\n1000 200\n1100 275\n400 50\nSYSTEMD\nnginx.service active running\nEND\n"
	v, err := parse([]byte(fixture))
	if err != nil || v.CPU != 25 || v.MemoryUsed != 80 || v.DiskUsed != 50 || len(v.Services) != 1 || v.Services[0].Name != "nginx.service" {
		t.Fatal(v, err)
	}
	v, err = parse([]byte(strings.Replace(fixture, "SYSTEMD\nnginx.service active running", "UNAVAILABLE", 1)))
	if err != nil || v.Systemd || len(v.Services) != 0 {
		t.Fatal(v, err)
	}
	for _, raw := range []string{"", fixture[:len(fixture)-4], strings.Replace(fixture, "100 20", "100 200", 1), strings.Replace(fixture, "1100 275", "1000 200", 1)} {
		if _, err = parse([]byte(raw)); err == nil {
			t.Fatal("expected invalid data")
		}
	}
}

// Run through tests/openssh.sh with a throwaway loopback-only SSH server.
func TestLocalSSH(t *testing.T) {
	port, err := strconv.Atoi(os.Getenv("BLU_TEST_PORT"))
	if err != nil {
		t.Skip("use tests/openssh.sh")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	d := &Desktop{path: os.Getenv("BLU_TEST_KEY")}
	target := Target{"127.0.0.1", port, os.Getenv("BLU_TEST_USER")}
	fp, err := d.Inspect(target)
	if err != nil || fp != os.Getenv("BLU_TEST_FP") {
		t.Fatal(fp, err)
	}
	d.selected = Profile{target, "wrong"}
	if _, err = d.Connect(d.selected, "test-only", true); !errors.Is(err, changed) {
		t.Fatal(err)
	}
	p := Profile{target, fp}
	d.selected = p
	if _, err = d.Connect(p, "incorrect", true); err == nil {
		t.Fatal("accepted invalid passphrase")
	}
	name, _ := keyRecord(p)
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("saved on failed login")
	}
	v, err := d.Connect(p, "test-only", true)
	if err != nil || v.Hostname == "" || v.Memory == 0 || v.Disk == 0 {
		t.Fatal("connect", err)
	}
	if _, err = d.Refresh(); err != nil {
		t.Fatal(err)
	}
	d.Disconnect()
	if _, err = d.Refresh(); err == nil {
		t.Fatal("refresh after disconnect")
	}
	restarted := &Desktop{}
	if file, err := restarted.SavedKey(p); err != nil || file != "client" {
		t.Fatal(file, err)
	}
	if _, err := restarted.Connect(p, "test-only", true); err != nil {
		t.Fatal(err)
	}
	if err := restarted.ForgetKey(p); err != nil {
		t.Fatal(err)
	}
	if file, err := restarted.SavedKey(p); err != nil || file != "" {
		t.Fatal("key path retained")
	}
	if _, err := os.Stat(os.Getenv("BLU_TEST_KEY")); err != nil {
		t.Fatal(err)
	}
}

func TestKeyReference(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	key := dir + "/test-key"
	if err := os.WriteFile(key, []byte("fake key contents"), 0600); err != nil {
		t.Fatal(err)
	}
	p := Profile{Target{"example.com", 22, "admin"}, "pin"}
	if err := saveKeyPath(p, key); err != nil {
		t.Fatal(err)
	}
	name, _ := keyRecord(p)
	b, err := os.ReadFile(name)
	if err != nil || string(b) != key {
		t.Fatal("expected only a file path")
	}
	d := &Desktop{}
	for _, other := range []Profile{{p.Target, "new pin"}, {Target{"example.com", 23, "admin"}, "pin"}, {Target{"example.com", 22, "user"}, "pin"}} {
		if f, err := d.SavedKey(other); f != "" || err != nil {
			t.Fatal("reused key from another profile")
		}
	}
	if f, err := d.SavedKey(p); f != "test-key" || err != nil {
		t.Fatal(f, err)
	}
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SavedKey(p); err == nil || d.path != "" {
		t.Fatal("stale key")
	}
}
