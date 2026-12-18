package main

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// An encrypted key already loaded into ssh-agent opens without its passphrase.
func TestAgentHeldKeys(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "agent")
	t.Setenv("SSH_AUTH_SOCK", socket)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ring := agent.NewKeyring()
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); agent.ServeAgent(ring, c) }()
		}
	}()
	keys := filepath.Join("testdata", "keys")
	add := func(name string) {
		raw, err := os.ReadFile(filepath.Join(keys, name))
		if err != nil {
			t.Fatal(err)
		}
		private, err := ssh.ParseRawPrivateKeyWithPassphrase(raw, []byte(fixturePassphrase))
		if err != nil {
			t.Fatal(name, err)
		}
		if err := ring.Add(agent.AddedKey{PrivateKey: private}); err != nil {
			t.Fatal(err)
		}
	}
	ppk := filepath.Join(keys, "ed25519-enc-v3-argon2id.ppk")
	if _, err := loadKey(ppk, ""); !errors.Is(err, locked) {
		t.Fatal("agent without the key", err)
	}
	// The agent gets the private half from the unencrypted copy of the same key.
	k, err := readPPK(must(os.ReadFile(filepath.Join(keys, "ed25519-plain-v3.ppk"))))
	if err != nil {
		t.Fatal(err)
	}
	private, err := k.unlock(nil)
	if err != nil {
		t.Fatal(err)
	}
	key, err := k.key(private)
	if err != nil {
		t.Fatal(err)
	}
	if err := ring.Add(agent.AddedKey{PrivateKey: key}); err != nil {
		t.Fatal(err)
	}
	got, err := loadKey(ppk, "")
	if _, ok := got.(localSigner); err != nil || !ok {
		t.Fatal("ppk through agent", got, err)
	}
	checkSigner(t, "agent ppk", got, fixturePublic(t, "ed25519.pub"))

	// Legacy PEM has no public half: only a .pub beside it lets the agent be asked.
	add("pem-enc")
	dir := t.TempDir()
	pem := filepath.Join(dir, "id_rsa")
	if err := os.WriteFile(pem, must(os.ReadFile(filepath.Join(keys, "pem-enc"))), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadKey(pem, ""); !errors.Is(err, locked) {
		t.Fatal("pem without sidecar", err)
	}
	if err := os.WriteFile(pem+".pub", must(os.ReadFile(filepath.Join(keys, "pem.pub"))), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = loadKey(pem, "")
	if _, ok := got.(localSigner); err != nil || !ok {
		t.Fatal("pem through agent", err)
	}
	checkSigner(t, "agent pem", got, fixturePublic(t, "pem.pub"))
	// Once the agent forgets the key, signing reports the locked key again.
	ring.RemoveAll()
	if _, err := got.Sign(nil, []byte("x")); !errors.Is(err, locked) {
		t.Fatal("removed agent key", err)
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}
