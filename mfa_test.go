package main

import (
	"crypto/ed25519"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestPasswordQuestion(t *testing.T) {
	cases := []struct {
		text string
		echo bool
		want bool
	}{
		{"Password: ", false, true},
		{"(ubuntu@server) Password:", false, true},
		{"Password for ubuntu@newserver: ", false, true},
		{"รหัสผ่าน: ", false, true},
		{"Password: ", true, false},
		{"Verification code: ", false, false},
		{"One-time password (OATH) for `ubuntu': ", false, false},
		{"OTP password: ", false, false},
		{"New password: ", false, false},
		{"Enter PASSCODE: ", false, false},
	}
	for _, c := range cases {
		if passwordQuestion(c.text, c.echo) != c.want {
			t.Error(c)
		}
	}
}

// mfaServer stands in for sshd with a PAM stack of password and one-time
// code, or with AuthenticationMethods publickey,keyboard-interactive. It
// runs shell commands by echoing them, forwards direct-tcpip channels to
// an echo, and offers remote forwarding.
type mfaServer struct {
	t       *testing.T
	addr    *net.TCPAddr
	host    ssh.Signer
	user    ssh.PublicKey // accepted before the code; nil: password first
	code    atomic.Value  // string
	logins  atomic.Int32
	asked   atomic.Int32
	mu      sync.Mutex
	conns   []*ssh.ServerConn
	forward chan struct{} // receives once the client asked for a remote forward
	// connect lets the forward through once the client's listener exists:
	// x/crypto registers it only after the server's reply, as a real
	// connection to the remote port would always come later.
	connect chan struct{}
}

func newMFAServer(t *testing.T, user ssh.PublicKey) *mfaServer {
	_, key, _ := ed25519.GenerateKey(nil)
	host, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	s := &mfaServer{t: t, host: host, user: user, forward: make(chan struct{}, 1), connect: make(chan struct{})}
	s.code.Store("123456")
	otp := func(c ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
		if s.user == nil {
			answers, err := ask("", "", []string{"Password: "}, []bool{false})
			if err != nil || answers[0] != "secret" {
				return nil, errors.New("wrong password")
			}
		}
		s.asked.Add(1)
		answers, err := ask("", "Two-factor login", []string{"Verification code: "}, []bool{false})
		if err != nil || answers[0] != s.code.Load().(string) {
			return nil, errors.New("wrong code")
		}
		s.logins.Add(1)
		return nil, nil
	}
	config := &ssh.ServerConfig{}
	if user == nil {
		config.KeyboardInteractiveCallback = otp
	} else {
		config.PublicKeyCallback = func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if string(k.Marshal()) != string(user.Marshal()) {
				return nil, errors.New("unknown key")
			}
			return nil, &ssh.PartialSuccessError{Next: ssh.ServerAuthCallbacks{KeyboardInteractiveCallback: otp}}
		}
	}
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
	t.Cleanup(s.kill)
	return s
}

func (s *mfaServer) profile() Profile {
	return Profile{Target: Target{"127.0.0.1", s.addr.Port, "test"}, Fingerprint: ssh.FingerprintSHA256(s.host.PublicKey())}
}

// kill drops every connection, as a network outage would.
func (s *mfaServer) kill() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		c.Close()
	}
	s.conns = nil
}

func (s *mfaServer) serve(socket net.Conn, config *ssh.ServerConfig) {
	conn, chans, reqs, err := ssh.NewServerConn(socket, config)
	if err != nil {
		socket.Close()
		return
	}
	s.mu.Lock()
	s.conns = append(s.conns, conn)
	s.mu.Unlock()
	go func() {
		for r := range reqs {
			if r.Type == "tcpip-forward" {
				var m struct {
					Addr string
					Port uint32
				}
				ssh.Unmarshal(r.Payload, &m)
				r.Reply(true, nil)
				go func() {
					<-s.connect
					s.forwardOnce(conn, m.Addr, m.Port)
				}()
				continue
			}
			r.Reply(r.Type == "keepalive@openssh.com" || r.Type == "cancel-tcpip-forward", nil)
		}
	}()
	for ch := range chans {
		switch ch.ChannelType() {
		case "session":
			go s.session(ch)
		case "direct-tcpip":
			c, in, err := ch.Accept()
			if err != nil {
				continue
			}
			go ssh.DiscardRequests(in)
			go func() { io.Copy(c, c); c.Close() }()
		default:
			ch.Reject(ssh.UnknownChannelType, "")
		}
	}
}

// session answers exec "x" with "x\n" and exit status 0, and keeps a
// shell open until the client closes the channel.
func (s *mfaServer) session(nc ssh.NewChannel) {
	ch, in, err := nc.Accept()
	if err != nil {
		return
	}
	for r := range in {
		switch r.Type {
		case "exec":
			var m struct{ Command string }
			ssh.Unmarshal(r.Payload, &m)
			r.Reply(true, nil)
			io.WriteString(ch, m.Command+"\n")
			ch.SendRequest("exit-status", false, binary.BigEndian.AppendUint32(nil, 0))
			ch.Close()
			return
		case "shell":
			r.Reply(true, nil)
		default:
			r.Reply(false, nil)
		}
	}
	ch.Close()
}

// forwardOnce opens one forwarded-tcpip channel, as a connection to the
// remote listener would, and checks the client's side answers.
func (s *mfaServer) forwardOnce(conn ssh.Conn, addr string, port uint32) {
	payload := ssh.Marshal(struct {
		Addr       string
		Port       uint32
		OriginAddr string
		OriginPort uint32
	}{addr, port, "127.0.0.1", 40000})
	ch, in, err := conn.OpenChannel("forwarded-tcpip", payload)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(in)
	io.WriteString(ch, "ping")
	reply := make([]byte, 4)
	if _, err := io.ReadFull(ch, reply); err == nil && string(reply) == "pong" {
		s.forward <- struct{}{}
	}
	ch.Close()
}

func run(c *transport, command string) (string, error) {
	s, err := c.NewSession()
	if err != nil {
		return "", err
	}
	defer s.Close()
	out, err := s.Output(command)
	return string(out), err
}

// answering stands in for the window: it answers every question round
// with code and counts the rounds; an empty code declines.
func answering(d *Desktop, code *atomic.Value, rounds *atomic.Int32) {
	d.prompts.attach(func(name string, data any) {
		p, ok := data.(Prompt)
		if name != "blu:prompt" || !ok || len(p.Questions) == 0 {
			return
		}
		rounds.Add(1)
		answer := code.Load().(string)
		go d.Answer(p.ID, []string{answer}, answer != "")
	})
}

// A key accepted with partial success leads to a one-time code; a wrong
// code may be entered again, and declining ends the login.
func TestKeyThenCode(t *testing.T) {
	_, private, _ := ed25519.GenerateKey(nil)
	signer, _ := ssh.NewSignerFromKey(private)
	s := newMFAServer(t, signer.PublicKey())
	var tries []string
	answers := []string{"000000", "123456"}
	auth := &credential{signer: signer, ask: func(p Prompt) ([]string, error) {
		if p.Host != "test@"+net.JoinHostPort("127.0.0.1", strconv.Itoa(s.addr.Port)) || p.Instruction != "Two-factor login" || len(p.Questions) != 1 || p.Questions[0].Echo {
			t.Error("question", p)
		}
		tries = append(tries, p.Questions[0].Text)
		a := answers[0]
		answers = answers[1:]
		return []string{a}, nil
	}}
	c, _, err := handshake(s.profile(), auth)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if len(tries) != 2 || !auth.asked.Load() || s.logins.Load() != 1 {
		t.Fatal("retry", tries, auth.asked.Load(), s.logins.Load())
	}
	declined := &credential{signer: signer, ask: func(Prompt) ([]string, error) { return nil, errDeclined }}
	if _, _, err := handshake(s.profile(), declined); !errors.Is(err, errDeclined) {
		t.Fatal("decline", err)
	}
	// Without a window to ask, the code cannot be given.
	if _, _, err := handshake(s.profile(), keyLogin(signer)); err == nil {
		t.Fatal("logged in without the code")
	}
}

// A PAM stack of password and code: the password answers the first
// question by itself, the code goes to the user. Every feature then shares
// the one login, a dead link asks again, and declining ends the workspace.
func TestSharedLogin(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := newMFAServer(t, nil)
	d := &Desktop{}
	var code atomic.Value
	code.Store("123456")
	var rounds atomic.Int32
	answering(d, &code, &rounds)
	v, err := d.Login(s.profile(), false, "secret", true, "")
	if err != nil || !v.TerminalOnly || d.access == nil || d.access.shared == nil || rounds.Load() != 1 {
		t.Fatal("login", err, rounds.Load())
	}
	ready := d.shells.ready
	if out, err := run(ready, "first"); err != nil || out != "first\n" {
		t.Fatal("ready view", out, err)
	}
	a, err := d.access.open()
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.access.open()
	if err != nil {
		t.Fatal(err)
	}
	if s.logins.Load() != 1 || rounds.Load() != 1 {
		t.Fatal("features logged in again", s.logins.Load(), rounds.Load())
	}
	// A view's deadline and Close end only its own channels.
	shell, err := a.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := shell.Shell(); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- shell.Wait() }()
	a.netConn.SetDeadline(time.Now().Add(20 * time.Millisecond))
	select {
	case <-waited:
	case <-time.After(3 * time.Second):
		t.Fatal("deadline did not end the view's shell")
	}
	if _, err := run(a, "late"); err == nil {
		t.Fatal("closed view opened a session")
	}
	if out, err := run(b, "second"); err != nil || out != "second\n" {
		t.Fatal("other view", out, err)
	}
	// Dial and remote forwards run through a view.
	echo, err := b.Dial("tcp", "127.0.0.1:9")
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(echo, "hello")
	got := make([]byte, 5)
	if _, err := io.ReadFull(echo, got); err != nil || string(got) != "hello" {
		t.Fatal("dial", string(got), err)
	}
	echo.Close()
	listener, err := b.Listen("tcp", "127.0.0.1:5555")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		c, err := listener.Accept()
		if err != nil {
			return
		}
		io.ReadFull(c, make([]byte, 4))
		io.WriteString(c, "pong")
		c.Close()
	}()
	close(s.connect)
	select {
	case <-s.forward:
	case <-time.After(3 * time.Second):
		t.Fatal("forwarded channel did not reach the view")
	}
	listener.Close()
	b.Close()
	if out, err := run(ready, "still"); err != nil || out != "still\n" {
		t.Fatal("closing a view closed the link", out, err)
	}
	// A dead link is logged in to again, which asks for a new code.
	s.kill()
	code.Store("654321")
	s.code.Store("654321")
	c, err := d.access.open()
	if err != nil || s.logins.Load() != 2 || rounds.Load() != 2 {
		t.Fatal("login again", err, s.logins.Load(), rounds.Load())
	}
	if out, err := run(c, "again"); err != nil || out != "again\n" {
		t.Fatal(out, err)
	}
	// Declining a new login ends the workspace's access for good.
	s.kill()
	code.Store("")
	if _, err := d.access.open(); !errors.Is(err, errDeclined) {
		t.Fatal("declined", err)
	}
	before := rounds.Load()
	if _, err := d.access.open(); err != errSignedOut || rounds.Load() != before {
		t.Fatal("asked again after declining", err)
	}
	d.Disconnect()
	if d.access != nil {
		t.Fatal("disconnect kept the access")
	}
}

// Disconnect declines a question the user has not answered, so a login
// holding the workspace lock ends at once.
func TestDisconnectDeclines(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := newMFAServer(t, nil)
	d := &Desktop{}
	asked := make(chan struct{}, 1)
	d.prompts.attach(func(name string, data any) {
		if p, ok := data.(Prompt); ok && name == "blu:prompt" && len(p.Questions) > 0 {
			asked <- struct{}{}
		}
	})
	done := make(chan error, 1)
	go func() {
		_, err := d.Login(s.profile(), false, "secret", true, "")
		done <- err
	}()
	select {
	case <-asked:
	case <-time.After(3 * time.Second):
		t.Fatal("no question")
	}
	d.Disconnect()
	select {
	case err := <-done:
		if !errors.Is(err, errDeclined) {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("login still waits")
	}
	if d.Answer(1, []string{"123456"}, true) {
		t.Fatal("answered a question that no longer waits")
	}
}

// Without an answer the login gives up, and the window is told to close
// the question.
func TestPromptTimeout(t *testing.T) {
	old := promptWait
	promptWait = 50 * time.Millisecond
	defer func() { promptWait = old }()
	var q prompts
	ended := make(chan any, 1)
	q.attach(func(name string, data any) {
		if name == "blu:prompt-end" {
			ended <- data
		}
	})
	_, err := q.ask(Prompt{Questions: []Question{{"Verification code: ", false}}})
	if !errors.Is(err, errUnanswered) {
		t.Fatal(err)
	}
	if id := <-ended; id != 1 {
		t.Fatal(id)
	}
	if len(q.waiting) != 0 {
		t.Fatal("question still waits")
	}
}
