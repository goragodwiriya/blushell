package main

import (
	"bytes"
	"errors"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"io"
	"time"
)

var locked = errors.New("กุญแจนี้เข้ารหัสอยู่ กรุณาปลดล็อกด้วย ssh-add บนเครื่องคุณก่อนเชื่อมต่อ")

type localSigner struct{ public ssh.PublicKey }

func (k localSigner) PublicKey() ssh.PublicKey { return k.public }
func (k localSigner) Sign(r io.Reader, b []byte) (*ssh.Signature, error) {
	return k.SignWithAlgorithm(r, b, "")
}
func (k localSigner) SignWithAlgorithm(r io.Reader, b []byte, alg string) (*ssh.Signature, error) {
	conn, err := localSocket()
	if err != nil {
		return nil, locked
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	signers, err := agent.NewClient(conn).Signers()
	if err != nil {
		return nil, locked
	}
	for _, s := range signers {
		if bytes.Equal(s.PublicKey().Marshal(), k.public.Marshal()) {
			if a, ok := s.(ssh.AlgorithmSigner); ok && alg != "" {
				return a.SignWithAlgorithm(r, b, alg)
			}
			return s.Sign(r, b)
		}
	}
	return nil, locked
}
