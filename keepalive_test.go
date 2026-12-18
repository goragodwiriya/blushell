package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// An in-memory server answers keepalives, then stops reading as a dead link
// would. The client must close the connection by itself.
func TestKeepAlive(t *testing.T) {
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	// net.Pipe has no buffer, and both sides send their version first: use loopback TCP.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	clientSide, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	serverSide, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer serverSide.Close()
	var answered atomic.Int32
	freeze := make(chan struct{})
	go func() {
		_, chans, reqs, err := ssh.NewServerConn(serverSide, config)
		if err != nil {
			return
		}
		go func() {
			for c := range chans {
				c.Reject(ssh.Prohibited, "")
			}
		}()
		for r := range reqs {
			if r.Type == "keepalive@openssh.com" && answered.Add(1) == 3 {
				<-freeze // stop reading: later requests get no answer
			}
			r.Reply(false, nil)
		}
	}()
	defer close(freeze)
	c, chans, reqs, err := ssh.NewClientConn(clientSide, "pipe", &ssh.ClientConfig{User: "test", HostKeyCallback: ssh.InsecureIgnoreHostKey()})
	if err != nil {
		t.Fatal(err)
	}
	conn := &transport{ssh.NewClient(c, chans, reqs), clientSide}
	defer conn.Close()
	go conn.keepAlive(20*time.Millisecond, 150*time.Millisecond)
	done := make(chan struct{})
	go func() { conn.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("unanswered keepalives did not close the connection")
	}
	if answered.Load() < 3 {
		t.Fatal("closed before the server stopped answering", answered.Load())
	}
}
