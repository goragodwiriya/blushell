package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// The fixtures come from plink 0.81 connecting to sshd with each host key.
func TestPuttyHostKeys(t *testing.T) {
	lines, err := os.ReadFile("testdata/putty/sshhostkeys")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"ssh-ed25519": "h_ed", "ecdsa-sha2-nistp384": "h_ec", "rsa2": "h_rsa"}
	for _, line := range strings.Split(strings.TrimSpace(string(lines)), "\n") {
		name, value, _ := strings.Cut(line, " ")
		kind, _, _ := strings.Cut(name, "@")
		got, err := puttyKey(kind, value)
		if err != nil {
			t.Fatal(kind, err)
		}
		pub, err := os.ReadFile("testdata/putty/" + want[kind] + ".pub")
		if err != nil {
			t.Fatal(err)
		}
		key, _, _, _, err := ssh.ParseAuthorizedKey(pub)
		if err != nil || !bytes.Equal(got.Marshal(), key.Marshal()) {
			t.Fatalf("%s: %s, want %s", kind, ssh.FingerprintSHA256(got), ssh.FingerprintSHA256(key))
		}
	}
	for _, bad := range [][2]string{
		{"ssh-ed25519", "0x1"}, {"ssh-ed25519", "1,2"}, {"rsa2", "0x1,0xff"},
		{"ecdsa-sha2-nistp256", "nistp384,0x1,0x2"}, {"ecdsa-sha2-nistp256", "nistp256,0x1,0x2"}, {"ssh-dss", "0x1,0x2,0x3,0x4"},
	} {
		if _, err := puttyKey(bad[0], bad[1]); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestKnownHosts(t *testing.T) {
	key := func() ssh.PublicKey {
		pub, _, _ := ed25519.GenerateKey(rand.Reader)
		k, _ := ssh.NewPublicKey(pub)
		return k
	}
	line := func(hosts string, k ssh.PublicKey) string {
		return hosts + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
	}
	hashed := func(name string) string {
		salt := make([]byte, 20)
		rand.Read(salt)
		mac := hmac.New(sha1.New, salt)
		mac.Write([]byte(name))
		return "|1|" + base64.StdEncoding.EncodeToString(salt) + "|" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	}
	plain, port, hash, wild, revoked, other, ca := key(), key(), key(), key(), key(), key(), key()
	file := strings.Join([]string{
		"# comment", "",
		line("web.example.org,10.0.0.5", plain),
		line("[web.example.org]:2222", port),
		line(hashed("web.example.org"), hash),
		line("*.example.org,!db.example.org", wild),
		line("web.example.org", revoked), "@revoked " + line("*", revoked),
		"@cert-authority " + line("*.example.org", ca),
		"web.example.org ssh-dss AAAAB3NzaC1kc3MAAACBAP==",
		line("other.example.org", other),
		"web.example.org ssh-ed25519 " + base64.StdEncoding.EncodeToString(plain.Marshal())[:10],
	}, "\n")
	find := func(t Target) []ssh.PublicKey { return parseKnownHosts(strings.NewReader(file), t) }
	same := func(got []ssh.PublicKey, want ...ssh.PublicKey) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if !bytes.Equal(got[i].Marshal(), want[i].Marshal()) {
				return false
			}
		}
		return true
	}
	if got := find(Target{"WEB.example.org", 22, "u"}); !same(got, plain, hash, wild) {
		t.Fatal("port 22", len(got))
	}
	if got := find(Target{"web.example.org", 2222, "u"}); !same(got, port) {
		t.Fatal("port 2222", len(got))
	}
	if got := find(Target{"db.example.org", 22, "u"}); len(got) != 0 {
		t.Fatal("negated pattern", len(got))
	}
	if got := find(Target{"10.0.0.5", 22, "u"}); !same(got, plain) {
		t.Fatal("address", len(got))
	}
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{{"*", "a", true}, {"a?c", "abc", true}, {"*.org", "x.org", true}, {"*.org", "x.com", false}, {"[h]:2", "[h]:2", true}, {"[h]:2", "h", false}, {"a*b*c", "aXbYc", true}, {"a*b", "ab", true}} {
		if wildcard(c.pattern, c.name) != c.want {
			t.Error(c)
		}
	}
}

// A passed deadline closes a forwarded connection; clearing it in time
// leaves the connection open.
func TestJumpConnDeadline(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	c := &jumpConn{Conn: a}
	c.SetDeadline(time.Now().Add(time.Hour))
	c.SetDeadline(time.Time{})
	c.SetWriteDeadline(time.Now().Add(20 * time.Millisecond))
	c.SetWriteDeadline(time.Time{})
	go b.Write([]byte("x"))
	if _, err := io.ReadFull(c, make([]byte, 1)); err != nil {
		t.Fatal("cleared deadline closed the connection", err)
	}
	time.Sleep(50 * time.Millisecond)
	c.SetReadDeadline(time.Now().Add(30 * time.Millisecond))
	start := time.Now()
	if _, err := c.Read(make([]byte, 1)); err == nil || time.Since(start) > 2*time.Second {
		t.Fatal("deadline did not end the read", err)
	}
}
