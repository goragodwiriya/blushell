package main

import (
	"crypto/ed25519"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func shortHandshake(t *testing.T) {
	saved := handshakeWait
	handshakeWait = 400 * time.Millisecond
	t.Cleanup(func() { handshakeWait = saved })
}

// The person typing a one-time code is not timed like the server is, and
// the connection every feature then shares outlives the login's limit.
func TestLoginWaitsForPerson(t *testing.T) {
	shortHandshake(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := newMFAServer(t, nil)
	d := &Desktop{}
	var rounds atomic.Int32
	d.prompts.attach(func(name string, data any) {
		p, ok := data.(Prompt)
		if name != "blu:prompt" || !ok || len(p.Questions) == 0 {
			return
		}
		rounds.Add(1)
		go func() {
			time.Sleep(2 * handshakeWait)
			d.Answer(p.ID, []string{"123456"}, true)
		}()
	})
	if _, err := d.Login(s.profile(), false, "secret", true, ""); err != nil {
		t.Fatal("login", err)
	}
	time.Sleep(2 * handshakeWait)
	c, err := d.access.open()
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run(c, "later"); err != nil || out != "later\n" {
		t.Fatal(out, err)
	}
	if s.logins.Load() != 1 || rounds.Load() != 1 {
		t.Fatal("asked again", s.logins.Load(), rounds.Load())
	}
	d.Disconnect()
}

// A connection of a feature's own has no deadline left from its login, so
// a sudo password may take longer than the login itself.
func TestOwnConnectionKeepsOpen(t *testing.T) {
	shortHandshake(t)
	_, key, _ := ed25519.GenerateKey(nil)
	signer, _ := ssh.NewSignerFromKey(key)
	s := newExecServer(t, signer.PublicKey(), "")
	c, _, err := handshake(s.profile(), keyLogin(signer))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	time.Sleep(2 * handshakeWait)
	if out, err := run(c, "echo still"); err != nil || out != "still\n" {
		t.Fatal(out, err)
	}
}

// A server that accepts and then says nothing is still given up on.
func TestLoginGivesUpOnSilence(t *testing.T) {
	shortHandshake(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			if _, err := l.Accept(); err != nil {
				return
			}
		}
	}()
	p := Profile{Target: Target{"127.0.0.1", l.Addr().(*net.TCPAddr).Port, "test"}, Fingerprint: "SHA256:none"}
	done := make(chan error, 1)
	go func() {
		_, _, err := handshake(p, passwordLogin("x"))
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("logged in to silence")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting")
	}
}
