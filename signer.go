package main

import (
	"bytes"
	"errors"
	"io"
	"net"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// The UI compares these messages to open its passphrase field (ui/app.js).
var (
	locked          = errors.New("กุญแจนี้เข้ารหัสอยู่ กรุณาใส่รหัสผ่านของกุญแจ")
	wrongPassphrase = errors.New("รหัสผ่านของกุญแจไม่ถูกต้อง")
)

// localSigner signs with a key held by a local agent (ssh-agent, the Windows
// OpenSSH agent or Pageant), so the encrypted file never needs its passphrase here.
type localSigner struct{ public ssh.PublicKey }

func (k localSigner) PublicKey() ssh.PublicKey { return k.public }
func (k localSigner) Sign(r io.Reader, b []byte) (*ssh.Signature, error) {
	return k.SignWithAlgorithm(r, b, "")
}
func (k localSigner) SignWithAlgorithm(r io.Reader, b []byte, alg string) (sig *ssh.Signature, err error) {
	err = withAgentKey(k.public, func(s ssh.Signer) error {
		if a, ok := s.(ssh.AlgorithmSigner); ok && alg != "" {
			sig, err = a.SignWithAlgorithm(r, b, alg)
		} else {
			sig, err = s.Sign(r, b)
		}
		return err
	})
	return sig, err
}

// agentHas reports whether a local agent can sign for this key right now.
func agentHas(public ssh.PublicKey) bool {
	return withAgentKey(public, func(ssh.Signer) error { return nil }) == nil
}

// withAgentKey asks each local agent in turn and runs use with the first
// signer that matches. Several agents may run at once on Windows.
func withAgentKey(public ssh.PublicKey, use func(ssh.Signer) error) error {
	want := public.Marshal()
	for _, dial := range localSockets() {
		conn, err := dial()
		if err != nil {
			continue
		}
		found, err := func(conn net.Conn) (bool, error) {
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(10 * time.Second))
			signers, err := agent.NewClient(conn).Signers()
			if err != nil {
				return false, nil
			}
			for _, s := range signers {
				if bytes.Equal(s.PublicKey().Marshal(), want) {
					return true, use(s)
				}
			}
			return false, nil
		}(conn)
		if found {
			if err != nil {
				return locked
			}
			return nil
		}
	}
	return locked
}
