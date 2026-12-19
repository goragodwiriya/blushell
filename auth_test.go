package main

import (
	"crypto/ed25519"
	"errors"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// A PAM-only server (PasswordAuthentication no) asks through
// keyboard-interactive. The password answers a password prompt, never another question.
func TestKeyboardInteractivePassword(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(nil)
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	try := func(question string) error {
		cfg := &ssh.ServerConfig{KeyboardInteractiveCallback: func(c ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			if _, err := ask("", "", nil, nil); err != nil { // an information-only round
				return nil, err
			}
			answers, err := ask("", "", []string{question}, []bool{false})
			if err != nil || len(answers) != 1 || answers[0] != "ephemeral" {
				return nil, errors.New("wrong answer")
			}
			return nil, nil
		}}
		cfg.AddHostKey(signer)
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		go func() {
			socket, err := listener.Accept()
			if err != nil {
				return
			}
			defer socket.Close()
			socket.SetDeadline(time.Now().Add(5 * time.Second))
			if conn, _, reqs, err := ssh.NewServerConn(socket, cfg); err == nil {
				go ssh.DiscardRequests(reqs)
				conn.Wait()
			}
		}()
		p := Profile{Target: Target{"127.0.0.1", listener.Addr().(*net.TCPAddr).Port, "test"}, Fingerprint: ssh.FingerprintSHA256(signer.PublicKey())}
		c, _, err := handshake(p, passwordLogin("ephemeral"))
		if err == nil {
			c.Close()
		}
		return err
	}
	if err := try("Password: "); err != nil {
		t.Fatal("password prompt", err)
	}
	if err := try("Verification code: "); err == nil {
		t.Fatal("answered a one-time code with the password")
	}
}
