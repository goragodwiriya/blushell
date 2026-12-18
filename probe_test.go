package main

import (
	"crypto/ed25519"
	"errors"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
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
	t.Setenv("SSH_AUTH_SOCK", t.TempDir()+"/sock")
	raw, err := os.ReadFile(d.path)
	if err != nil {
		t.Fatal(err)
	}
	private, err := ssh.ParseRawPrivateKeyWithPassphrase(raw, []byte("test-only"))
	if err != nil {
		t.Fatal(err)
	}
	ring := agent.NewKeyring()
	socket, err := net.Listen("unix", os.Getenv("SSH_AUTH_SOCK"))
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	go func() {
		for {
			c, err := socket.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); agent.ServeAgent(ring, c) }()
		}
	}()
	defer d.Disconnect()
	target := Target{"127.0.0.1", port, os.Getenv("BLU_TEST_USER")}
	fp, err := d.Inspect(target)
	if err != nil || fp != os.Getenv("BLU_TEST_FP") {
		t.Fatal(fp, err)
	}
	d.selected = Profile{target, "wrong"}
	if _, err = d.Login(d.selected, true, "", false, "test-only"); !errors.Is(err, changed) {
		t.Fatal(err)
	}
	p := Profile{target, fp}
	d.selected = p
	if _, err = d.Login(p, true, "", false, ""); !errors.Is(err, locked) {
		t.Fatal("accepted locked key", err)
	}
	if _, err = d.Login(p, true, "", false, "wrong"); !errors.Is(err, wrongPassphrase) {
		t.Fatal("wrong passphrase", err)
	}
	name, _ := keyRecord(p)
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("saved on failed login")
	}
	if snap, err := d.Login(p, false, "", true, "test-only"); err != nil || !snap.TerminalOnly {
		t.Fatal("passphrase login", err)
	}
	if ppk := os.Getenv("BLU_TEST_PPK"); ppk != "" {
		d.path, d.selected = ppk, p
		if _, err = d.Login(p, false, "", true, ""); !errors.Is(err, locked) {
			t.Fatal("locked ppk", err)
		}
		if _, err = d.Login(p, false, "", true, "wrong"); !errors.Is(err, wrongPassphrase) {
			t.Fatal("wrong ppk passphrase", err)
		}
		if snap, err := d.Login(p, false, "", true, "test-only"); err != nil || !snap.TerminalOnly {
			t.Fatal("ppk login", err)
		}
		d.path, d.selected = os.Getenv("BLU_TEST_KEY"), p
	}
	if err = ring.Add(agent.AddedKey{PrivateKey: private}); err != nil {
		t.Fatal(err)
	}
	v, err := d.Login(p, true, "", false, "")
	if err != nil || v.Hostname == "" || v.Memory == 0 || v.Disk == 0 {
		t.Fatal("connect", err)
	}
	users, err := d.Accounts()
	if err != nil || len(users.Accounts) == 0 || users.Self != target.User {
		t.Fatal("users", err)
	}
	conn := d.live.conn
	tick, err := d.Tick(false, false)
	if err != nil || tick.Memory == 0 || tick.Disk == 0 || tick.Processes != nil || len(tick.Load) != 3 {
		t.Fatal("first tick", err)
	}
	time.Sleep(time.Second)
	tick, err = d.Tick(true, false)
	if err != nil || tick.CPU == nil || tick.Receive == nil || tick.Services != nil || len(tick.Processes) == 0 || d.live.conn != conn {
		t.Fatal("tick", err)
	}
	testRemoteWatches(t, d, p)
	d.Pause()
	if d.live != nil {
		t.Fatal("live after pause")
	}
	if _, err = d.Tick(false, false); err != nil {
		t.Fatal("resume", err)
	}
	if _, err = d.Refresh(); err != nil {
		t.Fatal(err)
	}
	d.Disconnect()
	if _, err = d.Refresh(); err == nil {
		t.Fatal("refresh after disconnect")
	}
	restarted := &Desktop{}
	defer restarted.Disconnect()
	if _, err := restarted.Login(p, true, "", false, ""); err != nil {
		t.Fatal("direct reconnect", err)
	}
	if file, err := restarted.SavedKey(p); err != nil || file != "client" {
		t.Fatal(file, err)
	}
	if _, err := restarted.Login(p, true, "", false, ""); err != nil {
		t.Fatal(err)
	}
	testReports(t, restarted)
	testRemoteFiles(t, restarted)
	testRemoteTransfers(t, restarted, p)
	testRemoteEditor(t, restarted)
	proxy := testRemoteTunnels(t, restarted)
	testRemoteLogs(t, restarted) // Ends with a reset, which must close the tunnel left open.
	for i := 0; ; i++ {
		c, err := net.DialTimeout("tcp", proxy, time.Second)
		if err != nil {
			break
		}
		c.Close()
		if i == 20 {
			t.Fatal("reset kept the previous session's tunnel")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if snap, err := restarted.Login(p, true, "", true, ""); err != nil || !snap.TerminalOnly || restarted.live != nil {
		t.Fatal("text login", err)
	}
	if list := restarted.Tunnels(); len(list) != 0 {
		t.Fatal("tunnels after login", list)
	}
	if len(restarted.files.backups) != 0 {
		t.Fatal("editor history retained across login")
	}
	testRemotePTY(t, restarted)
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

func TestSampling(t *testing.T) {
	m := &monitor{}
	now := time.Now()
	for i := 0; i <= 60; i++ {
		flags := m.flags(now.Add(time.Duration(i)*time.Second), true, false)
		for f, every := range map[string]int{"M": 1, "L": 5, "D": 30, "P": 3} {
			if strings.Contains(flags, f) != (i%every == 0) {
				t.Fatal(i, flags)
			}
		}
	}
	if strings.Contains(m.flags(now, false, true), "P") {
		t.Fatal("polled hidden processes")
	}
}

func TestProfiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	saved := SavedProfile{Target: Target{"host", 22, "ops"}, Fingerprint: "pin", RememberKey: true}
	d := &Desktop{}
	if _, err := d.Profiles([]SavedProfile{saved}); err != nil {
		t.Fatal(err)
	}
	list, err := d.Profiles(nil)
	if err != nil || len(list) != 1 || list[0].Target != saved.Target || list[0].Fingerprint != saved.Fingerprint || !list[0].RememberKey {
		t.Fatal(list, err)
	}
}

func TestAccountMapping(t *testing.T) {
	buf := "BLUUSERS\nSELF:ops\nUID_MIN:500\nU:ops:508:508:/home/ops:/bin/bash:ops,sudo\nU:store:600:600:/home/store:/bin/false:store\nW:ops\nPANEL\nC:73686f70:73746f7265:active:3\nC:70656e64696e67::expired:0\nEND\n"
	d, err := parseAccounts(buf)
	if err != nil || !d.Panel || d.UIDMin != 500 || len(d.Accounts) != 3 || d.Accounts[0].Sessions != 1 || d.Accounts[1].Customer != "shop" || d.Accounts[1].Sites != 3 || d.Accounts[2].UID != -1 {
		t.Fatal(d, err)
	}
	if _, err := parseAccounts("BLUUSERS\nU:bad\nEND\n"); err == nil {
		t.Fatal("incomplete data accepted")
	}
}

// A disposable SSH server accepts one password and does not offer any sessions.
// Direct login must succeed without opening a Linux reporting channel.
func TestPasswordDirect(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, b []byte) (*ssh.Permissions, error) {
		if c.User() == "test" && string(b) == "ephemeral" {
			return nil, nil
		}
		return nil, errors.New("unexpected credentials")
	}}
	cfg.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		socket, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer socket.Close()
		socket.SetDeadline(time.Now().Add(5 * time.Second))
		conn, channels, reqs, err := ssh.NewServerConn(socket, cfg)
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(reqs)
		if ch, ok := <-channels; ok {
			ch.Reject(ssh.Prohibited, "unexpected session")
			done <- errors.New("direct mode opened channel")
			return
		}
		done <- nil
	}()
	p := Profile{Target{"127.0.0.1", listener.Addr().(*net.TCPAddr).Port, "test"}, ssh.FingerprintSHA256(signer.PublicKey())}
	d := &Desktop{}
	defer d.Disconnect()
	v, err := d.Login(p, true, "ephemeral", true, "")
	if err != nil || !v.TerminalOnly || d.auth == nil {
		t.Fatal(err)
	}
	d.Disconnect()
	if d.auth != nil || d.shells.ready != nil {
		t.Fatal("session retained")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
