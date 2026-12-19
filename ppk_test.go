package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

const fixturePassphrase = "correct horse"

func fixturePublic(t *testing.T, name string) ssh.PublicKey {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "keys", name))
	if err != nil {
		t.Fatal(err)
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey(raw)
	if err != nil {
		t.Fatal(name, err)
	}
	return pub
}

func checkSigner(t *testing.T, name string, signer ssh.Signer, want ssh.PublicKey) {
	t.Helper()
	if !bytes.Equal(signer.PublicKey().Marshal(), want.Marshal()) {
		t.Fatal(name, "public key differs from PuTTYgen output")
	}
	message := []byte("blushell " + name)
	sig, err := signer.Sign(rand.Reader, message)
	if err != nil || want.Verify(message, sig) != nil {
		t.Fatal(name, "signature", err)
	}
}

// Fixtures in testdata/keys were written by PuTTYgen 0.81; the .pub files are
// PuTTYgen's own OpenSSH export of the same keys.
func TestPuTTYKeys(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	for _, c := range []struct{ file, pub string }{
		{"ed25519-plain-v2.ppk", "ed25519.pub"},
		{"ed25519-plain-v3.ppk", "ed25519.pub"},
		{"ed25519-enc-v2.ppk", "ed25519.pub"},
		{"ed25519-enc-v3-argon2id.ppk", "ed25519.pub"},
		{"ed25519-enc-v3-argon2i.ppk", "ed25519.pub"},
		{"rsa-plain-v2.ppk", "rsa.pub"},
		{"rsa-enc-v2.ppk", "rsa.pub"},
		{"rsa-enc-v3-argon2id.ppk", "rsa.pub"},
		{"p256-enc-v3-argon2id.ppk", "p256.pub"},
		{"p384-plain-v2.ppk", "p384.pub"},
		{"p384-enc-v3-argon2i.ppk", "p384.pub"},
		{"p521-plain-v3.ppk", "p521.pub"},
	} {
		path := filepath.Join("testdata", "keys", c.file)
		want := fixturePublic(t, c.pub)
		passphrase := ""
		if strings.Contains(c.file, "-enc-") {
			passphrase = fixturePassphrase
			if _, err := loadKey(path, ""); !errors.Is(err, locked) {
				t.Fatal(c.file, "opened without passphrase", err)
			}
			if _, err := loadKey(path, "correct horse "); !errors.Is(err, wrongPassphrase) {
				t.Fatal(c.file, "wrong passphrase", err)
			}
		}
		signer, err := loadKey(path, passphrase)
		if err != nil {
			t.Fatal(c.file, err)
		}
		checkSigner(t, c.file, signer, want)
		// A passphrase given for an unencrypted file is ignored.
		if passphrase == "" {
			if _, err := loadKey(path, "unused"); err != nil {
				t.Fatal(c.file, "ignored passphrase", err)
			}
		}
	}
	if _, err := loadKey(filepath.Join("testdata", "keys", "ed25519-enc-v3-argon2d.ppk"), fixturePassphrase); err == nil || !strings.Contains(err.Error(), "Argon2d") {
		t.Fatal("argon2d", err)
	}
	// DSA is gone from OpenSSH and from the ssh package; Ed448 was never in it.
	for file, alg := range map[string]string{"ed448.ppk": "ssh-ed448", "dsa-plain-v3.ppk": "ssh-dss"} {
		if _, err := loadKey(filepath.Join("testdata", "keys", file), ""); err == nil || !strings.Contains(err.Error(), alg) {
			t.Fatal(file, err)
		}
	}
}

func TestDamagedPuTTYKeys(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "keys", "ed25519-plain-v3.ppk"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// Windows line endings, as PuTTYgen writes on Windows.
	if signer, err := loadKey(write("crlf.ppk", strings.ReplaceAll(text, "\n", "\r\n")), ""); err != nil {
		t.Fatal("crlf", err)
	} else {
		checkSigner(t, "crlf", signer, fixturePublic(t, "ed25519.pub"))
	}
	mac := text[strings.Index(text, "Private-MAC: ")+13:]
	flipped := "0"
	if mac[0] == '0' {
		flipped = "1"
	}
	for name, body := range map[string]string{
		"comment":   strings.Replace(text, "Comment: ed25519-key", "Comment: ed25519-kez", 1),
		"mac":       strings.Replace(text, "Private-MAC: "+mac[:1], "Private-MAC: "+flipped, 1),
		"truncated": text[:strings.Index(text, "Private-Lines")],
		"lines":     strings.Replace(text, "Public-Lines: 2", "Public-Lines: 999999", 1),
		"version":   strings.Replace(text, "PuTTY-User-Key-File-3", "PuTTY-User-Key-File-1", 1),
		"extra":     text + "Trailing: data\n",
	} {
		if _, err := loadKey(write(name+".ppk", body), ""); err == nil {
			t.Fatal(name, "accepted")
		}
	}
	enc, err := os.ReadFile(filepath.Join("testdata", "keys", "ed25519-enc-v3-argon2id.ppk"))
	if err != nil {
		t.Fatal(err)
	}
	huge := strings.Replace(string(enc), "Argon2-Memory: 1024", "Argon2-Memory: 4194304", 1)
	if _, err := loadKey(write("memory.ppk", huge), fixturePassphrase); !errors.Is(err, errPPK) {
		t.Fatal("unbounded argon2 memory", err)
	}
}

func TestEncryptedOpenSSHKeys(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	for name, pub := range map[string]string{"openssh-enc": "", "pem-enc": "pem.pub"} {
		path := filepath.Join("testdata", "keys", name)
		if _, err := loadKey(path, ""); !errors.Is(err, locked) {
			t.Fatal(name, "opened without passphrase", err)
		}
		if _, err := loadKey(path, "wrong"); !errors.Is(err, wrongPassphrase) {
			t.Fatal(name, "wrong passphrase", err)
		}
		signer, err := loadKey(path, fixturePassphrase)
		if err != nil {
			t.Fatal(name, err)
		}
		if pub != "" {
			checkSigner(t, name, signer, fixturePublic(t, pub))
		}
	}
}

// The webview opens its passphrase field by comparing these exact messages.
func TestPassphraseMessagesInUI(t *testing.T) {
	app, err := os.ReadFile(filepath.Join("ui", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []error{locked, wrongPassphrase} {
		if !bytes.Contains(app, []byte("'"+e.Error()+"'")) {
			t.Fatal("ui/app.js does not recognise", e)
		}
	}
}
