package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSSHConfig(t *testing.T) {
	home := t.TempDir()
	ssh := filepath.Join(home, ".ssh")
	write(t, filepath.Join(ssh, "id_ed25519"), "key")
	write(t, filepath.Join(ssh, "web_key"), "key")
	write(t, filepath.Join(ssh, "config"), `# Global part applies to all
ServerAliveInterval 30
Include conf.d/*.conf

Host web prod-web
  HostName=Web1.Example.org
  User deploy
  Port 2222
  IdentityFile "~/.ssh/%h_missing" ~/.ssh/web_key

Host db
  HostName 10.0.0.9
  ProxyJump bastion

Host bastion
  HostName bastion.example.org
  User jump
  Port 2200

Host deep
  ProxyJump a@one,b@two

Host legacy
  ProxyCommand ssh -W %h:%p gateway

Host github.com
  User git

Match host web
  User ignored

Host * !db
  User fallback
  IdentityFile ~/.ssh/nothing

Host bad
  Port 99999
`)
	write(t, filepath.Join(ssh, "conf.d", "extra.conf"), "Host extra\n  HostName extra.example.org\n  ProxyJump ops@[2001:db8::1]:2022\n")
	got := map[string]configHost{}
	var order []string
	for _, h := range sshConfigHosts(filepath.Join(ssh, "config"), home, "me") {
		got[h.Name] = h
		order = append(order, h.Name)
	}
	if strings.Join(order, ",") != "extra,web,prod-web,db,bastion,deep,legacy,github.com,bad" {
		t.Fatal(order)
	}
	check := func(name string, target, jump Target, key string, ready, suggest bool, note string) {
		t.Helper()
		h := got[name]
		if h.Target != target || h.Jump != jump || filepath.Base(h.key) != key && !(key == "" && h.key == "") || h.Ready != ready || h.Suggest != suggest || !strings.Contains(h.Note, note) {
			t.Errorf("%s: %+v key %q", name, h.ImportHost, h.key)
		}
	}
	check("web", Target{"web1.example.org", 2222, "deploy"}, Target{}, "web_key", true, true, "")
	check("prod-web", Target{"web1.example.org", 2222, "deploy"}, Target{}, "web_key", true, true, "")
	// The jump host's own name resolves through the config.
	check("db", Target{"10.0.0.9", 22, "me"}, Target{"bastion.example.org", 2200, "jump"}, "id_ed25519", true, true, "")
	check("bastion", Target{"bastion.example.org", 2200, "jump"}, Target{}, "", true, true, "ไม่พบไฟล์กุญแจ nothing")
	check("deep", Target{"deep", 22, "fallback"}, Target{}, "", false, false, "หลายทอด")
	check("legacy", Target{"legacy", 22, "fallback"}, Target{}, "", true, false, "ProxyCommand")
	check("github.com", Target{"github.com", 22, "git"}, Target{}, "", true, false, "git")
	check("extra", Target{"extra.example.org", 22, "fallback"}, Target{"2001:db8::1", 2022, "ops"}, "", true, true, "")
	check("bad", Target{"bad", 99999, "fallback"}, Target{}, "", false, false, "ไม่ถูกต้อง")
	for _, line := range []struct {
		text string
		key  string
		args []string
	}{
		{"  Host  a b # note", "host", []string{"a", "b"}},
		{"HostName=x", "hostname", []string{"x"}},
		{"IdentityFile = \"/a b/c\" d", "identityfile", []string{"/a b/c", "d"}},
		{"# only", "", nil}, {"Compression", "compression", nil},
	} {
		key, args := configFields(line.text)
		if key != line.key || strings.Join(args, "|") != strings.Join(line.args, "|") {
			t.Errorf("%q: %q %q", line.text, key, args)
		}
	}
}

func TestPuttySessions(t *testing.T) {
	key := filepath.Join(t.TempDir(), "me.ppk")
	write(t, key, "key")
	for _, c := range []struct {
		name   string
		values map[string]string
		target Target
		ready  bool
		note   string
	}{
		{"web%20one", map[string]string{"HostName": "Web.Example.org", "PortNumber": "2222", "UserName": "ops", "Protocol": "ssh", "PublicKeyFile": key, "ProxyMethod": "0"}, Target{"web.example.org", 2222, "ops"}, true, ""},
		{"inline", map[string]string{"HostName": "root@10.0.0.1", "UserName": "ignored", "Protocol": "ssh"}, Target{"10.0.0.1", 22, "root"}, true, ""},
		{"nouser", map[string]string{"HostName": "h.example.org", "Protocol": "ssh"}, Target{"h.example.org", 22, ""}, false, "ชื่อผู้ใช้"},
		{"telnet", map[string]string{"HostName": "h", "UserName": "u", "Protocol": "telnet"}, Target{"h", 22, "u"}, false, "telnet"},
		{"Default%20Settings", map[string]string{"Protocol": "ssh"}, Target{"", 22, ""}, false, "ค่าเริ่มต้น"},
		{"proxied", map[string]string{"HostName": "h", "UserName": "u", "ProxyMethod": "2", "PublicKeyFile": "/missing.ppk"}, Target{"h", 22, "u"}, true, "Proxy"},
	} {
		h, file := puttySession{unescapePutty(c.name), c.values}.host()
		if h.Target != c.target || h.Ready != c.ready || !strings.Contains(h.Note, c.note) || h.Suggest != (c.ready && c.values["ProxyMethod"] != "2") {
			t.Errorf("%s: %+v", c.name, h)
		}
		if c.name == "web%20one" && (h.Name != "web one" || file != key) {
			t.Errorf("name %q key %q", h.Name, file)
		}
		if c.name == "proxied" && (file != "" || !strings.Contains(h.Note, "missing.ppk")) {
			t.Errorf("missing key: %q %q", file, h.Note)
		}
	}
	if unescapePutty("a%2Fb%%zz%4") != "a/b%%zz%4" {
		t.Fatal(unescapePutty("a%2Fb%%zz%4"))
	}
}

// Importing stores only a key reference per address. The first login that
// remembers the key replaces it with the pinned record.
func TestImportHosts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("reads the registry for PuTTY")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	write(t, filepath.Join(home, ".ssh", "id_rsa"), "key")
	write(t, filepath.Join(home, ".ssh", "config"), "Host web\n  HostName web.example.org\n  User ops\nHost deep\n  ProxyJump a,b\n")
	write(t, filepath.Join(home, ".putty", "sessions", "pw%20only"), "HostName=pw.example.org\nUserName=admin\nProtocol=ssh\nPortNumber=22\n")
	d := &Desktop{}
	list := d.ImportSources()
	if len(list) != 3 || list[0].Key != "id_rsa" || list[2].Name != "pw only" || list[2].Key != "" {
		t.Fatalf("%+v", list)
	}
	if _, err := d.ImportHosts([]string{"ssh:deep"}); err == nil {
		t.Fatal("imported a host that is not ready")
	}
	saved, err := d.ImportHosts([]string{"ssh:web", "putty:pw only"})
	if err != nil || len(saved) != 2 || saved[0].Fingerprint != "" || !saved[0].RememberKey || saved[0].Name != "web" || !saved[1].PasswordLogin {
		t.Fatalf("%+v %v", saved, err)
	}
	if err := d.SaveProfiles(saved); err != nil {
		t.Fatal("pending profiles", err)
	}
	web := Profile{Target: saved[0].Target}
	if file, err := d.SavedKey(web); err != nil || file != "id_rsa" {
		t.Fatal("imported key", file, err)
	}
	pinned := Profile{Target: web.Target, Fingerprint: "pin"}
	if file, _ := d.SavedKey(pinned); file != "id_rsa" {
		t.Fatal("first login uses the imported key", file)
	}
	if err := saveKeyPath(pinned, filepath.Join(home, ".ssh", "id_rsa")); err != nil {
		t.Fatal(err)
	}
	forgetImportedKey(web.Target)
	if file, _ := d.SavedKey(web); file != "" {
		t.Fatal("imported record kept", file)
	}
	if file, _ := d.SavedKey(pinned); file != "id_rsa" {
		t.Fatal("pinned record", file)
	}
}
