package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"golang.org/x/crypto/ssh"
)

//go:embed probe.sh
var script string

type Target struct {
	Host string
	Port int
	User string
}
type Profile struct {
	Target      Target
	Fingerprint string
	// KeyType is the type of the pinned host key, such as ssh-ed25519. A
	// server holds keys of several types; asking for this one keeps the pin
	// stable. Empty in profiles saved before 0.19, which keep the library's
	// default preference and so the key they were pinned with.
	KeyType string `json:",omitempty"`
	// Jump, when set, is the server this one is reached through, like
	// OpenSSH ProxyJump. It is pinned like any server and logged in to with
	// the same credential.
	Jump Hop `json:",omitzero"`
}

// Hop is a jump host. One hop only: a hop has no jump of its own.
type Hop struct {
	Target      Target
	Fingerprint string
	KeyType     string `json:",omitempty"`
}

func (h Hop) set() bool { return h.Target != Target{} }
func (h Hop) profile() Profile {
	return Profile{Target: h.Target, Fingerprint: h.Fingerprint, KeyType: h.KeyType}
}

type Service struct{ Name, State, Detail string }
type Snapshot struct {
	Warning                            string
	TerminalOnly                       bool
	Hostname, OS, Kernel               string
	Uptime, Cores                      int64
	CPU                                float64
	Memory, MemoryUsed, Disk, DiskUsed int64
	Systemd                            bool
	Services                           []Service
}

var hostname = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$`)
var username = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,63}$`)
var changed = errors.New("ลายนิ้วมือ SSH ไม่ตรงกับที่ยืนยันไว้ หยุดเชื่อมต่อแล้ว โปรดตรวจสอบกับผู้ดูแล")
var invalid = errors.New("ข้อมูลไม่ครบ โปรดตรวจสอบว่าเป็น Linux และอ่าน /proc, /etc/os-release และ df ได้")

func (t Target) valid() bool {
	return (hostname.MatchString(t.Host) || net.ParseIP(t.Host) != nil) && username.MatchString(t.User) && t.Port > 0 && t.Port <= 65535
}

type transport struct {
	*ssh.Client
	netConn deadlines
}

// deadlines is what features use of a transport's connection: deadlines
// as watchdogs. A connection that missed one is dropped.
type deadlines interface {
	SetDeadline(time.Time) error
	SetReadDeadline(time.Time) error
	SetWriteDeadline(time.Time) error
}

// credential is how one login authenticates: a password or a key, and
// whom to ask when the server has questions of its own, such as a
// one-time code. Each connection gets fresh auth methods from it.
type credential struct {
	password string
	signer   ssh.Signer
	// ask shows the server's questions to the user and waits for the
	// answers. Nil refuses any question other than the password.
	ask func(Prompt) ([]string, error)
	// asked is set once the user answered: the login cannot be replayed.
	asked atomic.Bool
}

func passwordLogin(password string) *credential { return &credential{password: password} }
func keyLogin(signer ssh.Signer) *credential    { return &credential{signer: signer} }

// methods are the auth methods of one connection to t. The password also
// answers the first password question of keyboard-interactive, as PAM-only
// servers (PasswordAuthentication no) expect and as PuTTY does. A second
// one means it was wrong, so it goes to the user instead of being sent again.
// While the user types an answer conn has no deadline: only the server's
// answers are timed, not the person.
func (c *credential) methods(t Target, conn net.Conn) []ssh.AuthMethod {
	var out []ssh.AuthMethod
	if c.signer != nil {
		out = append(out, ssh.PublicKeys(c.signer))
	}
	if c.password != "" {
		out = append(out, ssh.Password(c.password))
	}
	if c.password == "" && c.ask == nil {
		return out
	}
	used := false
	interactive := ssh.KeyboardInteractiveChallenge(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
		answers := make([]string, len(questions))
		var open []int
		filled := false
		for i, q := range questions {
			if c.password != "" && !used && passwordQuestion(q, echos[i]) {
				answers[i], filled = c.password, true
				continue
			}
			open = append(open, i)
		}
		used = used || filled
		if len(open) == 0 && (len(questions) > 0 || c.ask == nil) {
			return answers, nil
		}
		if c.ask == nil {
			return nil, errors.New("server asks for more than the password")
		}
		prompt := Prompt{Host: t.address(), Name: name, Instruction: instruction}
		for _, i := range open {
			prompt.Questions = append(prompt.Questions, Question{questions[i], echos[i]})
		}
		conn.SetDeadline(time.Time{})
		got, err := c.ask(prompt)
		conn.SetDeadline(time.Now().Add(handshakeWait))
		if err != nil {
			return nil, err
		}
		if len(open) > 0 {
			c.asked.Store(true)
		}
		for k, i := range open {
			answers[i] = got[k]
		}
		return answers, nil
	})
	if c.ask == nil {
		return append(out, interactive)
	}
	// Like OpenSSH's NumberOfPasswordPrompts: a mistyped code can be entered again.
	return append(out, ssh.RetryableAuthMethod(interactive, 3))
}

// passwordQuestion tells a prompt for the account password from one for a
// one-time password, a token or a new password, which the user answers.
func passwordQuestion(q string, echo bool) bool {
	if echo {
		return false
	}
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		// Thai vowels and tone marks are marks, part of the word.
		return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsDigit(r)
	})
	found := false
	for _, w := range words {
		switch w {
		case "password", "passwd", "รหัสผ่าน":
			found = true
		case "otp", "oath", "totp", "hotp", "token", "code", "new", "verification", "one", "time":
			return false
		}
	}
	return found
}

func (t Target) address() string {
	return t.User + "@" + net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
}

// Discovery always stops at the server key, before user authentication.
func handshake(p Profile, auth *credential) (*transport, string, error) {
	return handshakeContext(context.Background(), p, auth)
}

// handshakeWait bounds the server's side of a login. It ends with the
// login: the connection is returned without a deadline, and each feature
// sets its own.
var handshakeWait = 15 * time.Second

func handshakeContext(ctx context.Context, p Profile, auth *credential) (*transport, string, error) {
	t := p.Target
	if !t.valid() || p.Jump.set() && !p.Jump.Target.valid() {
		return nil, "", errors.New("ตรวจสอบชื่อเครื่อง พอร์ต และชื่อผู้ใช้")
	}
	addr := net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
	conn, err := dial(ctx, p, auth)
	if err != nil {
		return nil, "", err
	}
	stopCancel := context.AfterFunc(ctx, func() { conn.Close() })
	defer stopCancel()
	conn.SetDeadline(time.Now().Add(handshakeWait))
	var seen string
	config := &ssh.ClientConfig{User: t.User, HostKeyAlgorithms: keyAlgorithms(p.KeyType), HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		seen = ssh.FingerprintSHA256(k)
		if auth == nil || seen != p.Fingerprint {
			return changed
		}
		return nil
	}}
	if auth != nil {
		config.Auth = auth.methods(t, conn)
	}
	c, ch, requests, err := ssh.NewClientConn(conn, addr, config)
	if err != nil {
		conn.Close()
		for _, known := range []error{locked, errDeclined, errUnanswered} {
			if errors.Is(err, known) {
				return nil, "", known
			}
		}
		if seen == "" && p.KeyType != "" && strings.Contains(err.Error(), "no common algorithm for host key") {
			return nil, "", fmt.Errorf("เครื่องนี้ไม่มี Host Key ชนิด %s ที่ยืนยันไว้แล้ว อาจเปลี่ยนเครื่องหรือถูกดักกลางทาง โปรดตรวจสอบกับผู้ดูแล", p.KeyType)
		}
		if seen == "" {
			return nil, "", errors.New("เจรจา SSH ไม่สำเร็จ ตรวจสอบพอร์ตและการรองรับ SSH")
		}
		if auth == nil {
			return nil, seen, nil
		}
		if seen != p.Fingerprint {
			return nil, "", changed
		}
		return nil, "", errors.New("เข้าสู่ระบบ SSH ไม่สำเร็จ ตรวจสอบชื่อผู้ใช้และวิธียืนยันตัวตน")
	}
	// Left in place it would end the connection seconds later, under a sudo
	// prompt or under every feature that shares a one-time-code login.
	conn.SetDeadline(time.Time{})
	t2 := &transport{ssh.NewClient(c, ch, requests), conn}
	go t2.keepAlive(keepAliveEvery, keepAliveWait)
	return t2, seen, nil
}

// keyAlgorithms restricts negotiation to the algorithms of a pinned key
// type. Nil keeps the library default.
func keyAlgorithms(keyType string) []string {
	switch keyType {
	case "":
		return nil
	case ssh.KeyAlgoRSA:
		return []string{ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSA}
	case ssh.CertAlgoRSAv01:
		return []string{ssh.CertAlgoRSASHA256v01, ssh.CertAlgoRSASHA512v01, ssh.CertAlgoRSAv01}
	}
	return []string{keyType}
}

// dial opens the byte stream to p's server: a TCP connection, or a channel
// forwarded by its jump host, which is logged in to with auth and checked
// against its own pin first.
func dial(ctx context.Context, p Profile, auth *credential) (net.Conn, error) {
	addr := net.JoinHostPort(p.Target.Host, strconv.Itoa(p.Target.Port))
	if !p.Jump.set() {
		dialer := net.Dialer{Timeout: 6 * time.Second}
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			return nil, errors.New("ติดต่อ SSH ไม่ได้ ตรวจสอบที่อยู่ พอร์ต และเครือข่าย")
		}
		return conn, nil
	}
	name := "Jump host " + p.Jump.Target.Host
	if auth == nil || p.Jump.Fingerprint == "" {
		return nil, errors.New("ยืนยัน Host Key และวิธียืนยันตัวตนของ " + name + " ก่อน")
	}
	jump, _, err := handshakeContext(ctx, p.Jump.profile(), auth)
	if err != nil {
		if errors.Is(err, locked) || errors.Is(err, wrongPassphrase) || errors.Is(err, errDeclined) {
			return nil, err
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	// The channel open has no timeout of its own; the link's deadline bounds it.
	jump.netConn.SetDeadline(time.Now().Add(handshakeWait))
	conn, err := jump.DialContext(ctx, "tcp", addr)
	if err != nil {
		jump.Close()
		return nil, fmt.Errorf("%s ส่งต่อไปยัง %s ไม่ได้ ตรวจสอบ AllowTcpForwarding และ PermitOpen ของ Jump host", name, addr)
	}
	jump.netConn.SetDeadline(time.Time{})
	return &jumpConn{Conn: conn, jump: jump}, nil
}

// jumpConn is a connection forwarded by a jump host. SSH channels have no
// deadlines, so a passed deadline closes the connection instead (watchdog).
type jumpConn struct {
	net.Conn
	jump  *transport
	watch watchdog
}

func (c *jumpConn) Close() error {
	c.watch.stop()
	err := c.Conn.Close()
	if c.jump != nil {
		c.jump.Close()
	}
	return err
}
func (c *jumpConn) SetDeadline(t time.Time) error {
	c.SetReadDeadline(t)
	return c.SetWriteDeadline(t)
}
func (c *jumpConn) SetReadDeadline(t time.Time) error {
	c.watch.set(&c.watch.read, t, func() { c.Close() })
	return nil
}
func (c *jumpConn) SetWriteDeadline(t time.Time) error {
	c.watch.set(&c.watch.write, t, func() { c.Close() })
	return nil
}

// watchdog turns deadlines into timers that end a connection whose reads
// and writes cannot time out on their own. Callers use deadlines only as
// watchdogs and drop a connection that missed one, which a real timeout
// would break anyway: an SSH stream cannot resume mid-packet.
type watchdog struct {
	mu          sync.Mutex
	read, write *time.Timer
}

func (w *watchdog) set(timer **time.Timer, t time.Time, expire func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if *timer != nil {
		(*timer).Stop()
		*timer = nil
	}
	if !t.IsZero() {
		*timer = time.AfterFunc(time.Until(t), expire)
	}
}
func (w *watchdog) stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, timer := range []**time.Timer{&w.read, &w.write} {
		if *timer != nil {
			(*timer).Stop()
			*timer = nil
		}
	}
}

// Like OpenSSH's ServerAliveInterval 30 and ServerAliveCountMax 3: idle
// sessions survive NAT timeouts, and a dead link is closed within about two
// minutes, so terminals, transfers and reads end with an error instead of hanging.
var keepAliveEvery, keepAliveWait = 30 * time.Second, 90 * time.Second

func (t *transport) keepAlive(every, wait time.Duration) {
	closed := make(chan struct{})
	go func() { t.Wait(); close(closed) }()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-closed:
			return
		case <-tick.C:
		}
		reply := make(chan error, 1)
		go func() {
			// Servers answer an unknown request with a failure, which still proves the link works.
			_, _, err := t.SendRequest("keepalive@openssh.com", true, nil)
			reply <- err
		}()
		select {
		case <-closed:
			return
		case err := <-reply:
			if err != nil {
				t.Close()
				return
			}
		case <-time.After(wait):
			t.Close()
			return
		}
	}
}

func snapshot(c *transport) (Snapshot, error) {
	c.netConn.SetDeadline(time.Now().Add(15 * time.Second))
	data, err := runScript(c, script, 512*1024)
	if err != nil {
		return Snapshot{}, err
	}
	c.netConn.SetDeadline(time.Time{})
	return parse(data)
}

func runScript(c *transport, program string, limit int64) ([]byte, error) {
	var empty []byte
	s, err := c.NewSession()
	if err != nil {
		return empty, errors.New("เปิด SSH session ไม่สำเร็จ")
	}
	defer s.Close()
	out, err := s.StdoutPipe()
	if err != nil {
		return empty, err
	}
	s.Stdin = strings.NewReader(program)
	if err = s.Start("sh -s"); err != nil {
		return empty, errors.New("เซิร์ฟเวอร์ไม่อนุญาตให้เรียก sh")
	}

	data, err := io.ReadAll(io.LimitReader(out, limit+1))
	if err != nil || int64(len(data)) > limit || s.Wait() != nil {
		return empty, invalid
	}
	return data, nil
}

func parse(data []byte) (Snapshot, error) {
	var z Snapshot
	lines := strings.Split(strings.TrimSpace(string(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))), "\n")
	for len(lines) > 0 && lines[0] != "BLU1" {
		lines = lines[1:]
	}
	if len(lines) < 12 || lines[len(lines)-1] != "END" {
		return z, invalid
	}
	v := Snapshot{Hostname: lines[1], OS: lines[2], Kernel: lines[3], Services: []Service{}}
	var available, t0, i0, t1, i1 int64
	for i, items := range [][]any{{&v.Uptime}, {&v.Cores}, {&v.Memory, &available}, {&t0, &i0}, {&t1, &i1}, {&v.Disk, &v.DiskUsed}} {
		if _, err := fmt.Sscan(lines[4+i], items...); err != nil {
			return z, invalid
		}
	}
	if t0 < 0 || i0 < 0 || i1 < i0 || t1 <= t0 || i1-i0 > t1-t0 || v.Memory <= 0 || available < 0 || available > v.Memory || v.Disk <= 0 || v.DiskUsed < 0 || v.DiskUsed > v.Disk || v.Uptime < 0 || v.Cores < 0 {
		return z, invalid
	}
	v.CPU = math.Round(1000*(1-float64(i1-i0)/float64(t1-t0))) / 10
	v.MemoryUsed = v.Memory - available
	v.Systemd = lines[10] == "SYSTEMD"
	if !v.Systemd && lines[10] != "UNAVAILABLE" {
		return z, invalid
	}
	for _, line := range lines[11 : len(lines)-1] {
		f := strings.Fields(line)
		if len(f) != 3 || !v.Systemd || !strings.HasSuffix(f[0], ".service") {
			return z, invalid
		}
		v.Services = append(v.Services, Service{f[0], f[1], f[2]})
	}
	return v, nil
}
