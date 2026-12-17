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
	d := &Desktop{path: os.Getenv("BLU_TEST_KEY")}
	target := Target{"127.0.0.1", port, os.Getenv("BLU_TEST_USER")}
	fp, err := d.Inspect(target)
	if err != nil || fp != os.Getenv("BLU_TEST_FP") {
		t.Fatal(fp, err)
	}
	if _, err = d.Connect(Profile{target, "wrong"}, "test-only"); !errors.Is(err, changed) {
		t.Fatal(err)
	}
	if _, err = d.Connect(Profile{target, fp}, "incorrect"); err == nil {
		t.Fatal("accepted invalid passphrase")
	}
	v, err := d.Connect(Profile{target, fp}, "test-only")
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
}
