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
	"time"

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
	netConn net.Conn
}

// credential is how one login authenticates. A password also answers
// keyboard-interactive prompts that ask only for the password, as PAM-only
// servers (PasswordAuthentication no) do and as PuTTY does.
type credential []ssh.AuthMethod

func passwordLogin(password string) credential {
	return credential{ssh.Password(password), ssh.KeyboardInteractive(func(_, _ string, questions []string, echos []bool) ([]string, error) {
		answers := make([]string, len(questions))
		for i, q := range questions {
			if echos[i] || !strings.Contains(strings.ToLower(q), "password") {
				return nil, errors.New("server asks for more than the password")
			}
			answers[i] = password
		}
		return answers, nil
	})}
}

func keyLogin(signer ssh.Signer) credential { return credential{ssh.PublicKeys(signer)} }

// Discovery always stops at the server key, before user authentication.
func handshake(p Profile, auth credential) (*transport, string, error) {
	return handshakeContext(context.Background(), p, auth)
}

func handshakeContext(ctx context.Context, p Profile, auth credential) (*transport, string, error) {
	t := p.Target
	if !t.valid() {
		return nil, "", errors.New("ตรวจสอบชื่อเครื่อง พอร์ต และชื่อผู้ใช้")
	}
	addr := net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
	dialer := net.Dialer{Timeout: 6 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, "", errors.New("ติดต่อ SSH ไม่ได้ ตรวจสอบที่อยู่ พอร์ต และเครือข่าย")
	}
	stopCancel := context.AfterFunc(ctx, func() { conn.Close() })
	defer stopCancel()
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	var seen string
	config := &ssh.ClientConfig{User: t.User, HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		seen = ssh.FingerprintSHA256(k)
		if auth == nil || seen != p.Fingerprint {
			return changed
		}
		return nil
	}}
	if auth != nil {
		config.Auth = auth
	}
	c, ch, requests, err := ssh.NewClientConn(conn, addr, config)
	if err != nil {
		conn.Close()
		if errors.Is(err, locked) {
			return nil, "", locked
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
	t2 := &transport{ssh.NewClient(c, ch, requests), conn}
	go t2.keepAlive(keepAliveEvery, keepAliveWait)
	return t2, seen, nil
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

func readServer(p Profile, auth credential) (Snapshot, *transport, error) {
	var empty Snapshot
	if auth == nil || p.Fingerprint == "" {
		return empty, nil, errors.New("กรุณาเชื่อมต่อก่อน")
	}
	c, _, err := handshake(p, auth)
	if err != nil {
		return empty, nil, err
	}
	v, err := snapshot(c)
	if err != nil {
		c.Close()
		return empty, nil, err
	}
	return v, c, nil
}
func snapshot(c *transport) (Snapshot, error) {
	data, err := runScript(c, script, 512*1024)
	if err != nil {
		return Snapshot{}, err
	}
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
