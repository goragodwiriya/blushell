package main

import (
	"crypto/ed25519"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os/exec"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
)

// execServer is an SSH server that runs each exec request with the local
// sh, and sends every direct-tcpip channel to forward (the panel's port).
type execServer struct {
	t       *testing.T
	host    ssh.Signer
	addr    *net.TCPAddr
	forward string
	logins  atomic.Int32
}

func newExecServer(t *testing.T, user ssh.PublicKey, forward string) *execServer {
	_, key, _ := ed25519.GenerateKey(nil)
	host, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	s := &execServer{t: t, host: host, forward: forward}
	config := &ssh.ServerConfig{PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if string(k.Marshal()) != string(user.Marshal()) {
			return nil, errors.New("unknown key")
		}
		return nil, nil
	}}
	config.AddHostKey(host)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s.addr = l.Addr().(*net.TCPAddr)
	go func() {
		for {
			socket, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(socket, config)
		}
	}()
	return s
}

func (s *execServer) profile() Profile {
	return Profile{Target: Target{"127.0.0.1", s.addr.Port, "test"}, Fingerprint: ssh.FingerprintSHA256(s.host.PublicKey())}
}

func (s *execServer) serve(socket net.Conn, config *ssh.ServerConfig) {
	conn, chans, reqs, err := ssh.NewServerConn(socket, config)
	if err != nil {
		socket.Close()
		return
	}
	defer conn.Close()
	s.logins.Add(1)
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		switch nc.ChannelType() {
		case "session":
			go s.session(nc)
		case "direct-tcpip":
			if s.forward == "" {
				nc.Reject(ssh.ConnectionFailed, "nothing listens")
				continue
			}
			ch, in, err := nc.Accept()
			if err != nil {
				continue
			}
			go ssh.DiscardRequests(in)
			go func() {
				dest, err := net.Dial("tcp", s.forward)
				if err != nil {
					ch.Close()
					return
				}
				go func() { io.Copy(dest, ch); dest.(*net.TCPConn).CloseWrite() }()
				io.Copy(ch, dest)
				ch.Close()
				dest.Close()
			}()
		default:
			nc.Reject(ssh.UnknownChannelType, "")
		}
	}
}

func (s *execServer) session(nc ssh.NewChannel) {
	ch, in, err := nc.Accept()
	if err != nil {
		return
	}
	for r := range in {
		if r.Type != "exec" {
			r.Reply(false, nil)
			continue
		}
		var m struct{ Command string }
		ssh.Unmarshal(r.Payload, &m)
		r.Reply(true, nil)
		cmd := exec.Command("sh", "-c", m.Command)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = ch, ch, ch.Stderr()
		status := uint32(0)
		if err := cmd.Run(); err != nil {
			status = 1
		}
		ch.SendRequest("exit-status", false, binary.BigEndian.AppendUint32(nil, status))
		ch.Close()
		return
	}
}

// signedInDesktop builds a Desktop logged in to s with key, without the
// dashboard snapshot that Login would take.
func signedInDesktop(t *testing.T, s *execServer, key ssh.Signer) *Desktop {
	d := &Desktop{}
	p := s.profile()
	d.access = &access{profile: p, auth: keyLogin(key)}
	d.profile = p
	return d
}
