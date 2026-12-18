package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
)

// Port forwarding, as in PuTTY's Tunnels panel and OpenSSH -L, -R and -D.
// Every tunnel of the workspace shares one SSH connection of its own, so
// pausing the dashboard or closing terminals never drops a forward.

type TunnelSpec struct {
	// L: a port on this computer, forwarded by the server to Host:Port.
	// R: a port on the server, forwarded by this computer to Host:Port.
	// D: a SOCKS5 proxy on this computer; the server opens each connection.
	Kind string `json:"kind"`
	// 0 lets the system choose a free port; TunnelState.Address shows it.
	Listen int    `json:"listen"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
}

type TunnelState struct {
	ID       int
	Spec     TunnelSpec
	Address  string // Where programs connect: on this computer for L and D, on the server for R.
	Running  bool
	Active   int    // Connections open now.
	Total    int    // Connections served since start.
	Sent     uint64 // Bytes from the listening side towards Host:Port.
	Received uint64
	Error    string // Last failure. A refused destination leaves the tunnel open; a lost link stops it.
}

const (
	tunnelLimit      = 20
	tunnelConnLimit  = 256
	tunnelDialWait   = 10 * time.Second
	tunnelLinkClosed = "การเชื่อมต่อ SSH ของ Port forwarding หลุด กดเปิดอีกครั้ง"
)

func (s TunnelSpec) valid() error {
	if s.Listen < 0 || s.Listen > 65535 {
		return errors.New("พอร์ตต้นทางต้องอยู่ระหว่าง 0 ถึง 65535")
	}
	switch s.Kind {
	case "L", "R":
		if len(s.Host) > 253 || !(hostname.MatchString(s.Host) || net.ParseIP(s.Host) != nil) {
			return errors.New("ระบุปลายทางเป็นชื่อเครื่องหรือ IP")
		}
		if s.Port < 1 || s.Port > 65535 {
			return errors.New("พอร์ตปลายทางต้องอยู่ระหว่าง 1 ถึง 65535")
		}
	case "D":
		if s.Host != "" || s.Port != 0 {
			return errors.New("SOCKS proxy ไม่มีปลายทางคงที่")
		}
	default:
		return errors.New("ชนิดของ Port forwarding ไม่ถูกต้อง")
	}
	return nil
}

type tunnelSession struct {
	mu      sync.Mutex
	epoch   uint64
	link    *transport
	next    int
	list    []*tunnel
	current atomic.Pointer[transport] // Closed by reset without taking mu.
}

type tunnel struct {
	id       int
	spec     TunnelSpec
	addr     string
	link     *transport
	listener net.Listener
	sent     atomic.Uint64
	received atomic.Uint64

	mu      sync.Mutex
	running bool
	conns   map[net.Conn]struct{} // Both ends of every open connection, closed by stop.
	active  int
	total   int
	err     string
}

// abort closes the shared link; its watcher then stops every tunnel on it.
// It never blocks, because reset holds the workspace lock.
func (s *tunnelSession) abort() {
	if link := s.current.Load(); link != nil {
		link.Close()
	}
}

// sync drops the previous server's tunnels. Call with s.mu held.
func (s *tunnelSession) sync(epoch uint64) {
	if s.epoch == epoch {
		return
	}
	for _, t := range s.list {
		t.stop("")
	}
	s.list = nil
	if s.link != nil {
		s.link.Close()
		s.link = nil
		s.current.Store(nil)
	}
	s.epoch = epoch
}

func (d *Desktop) tunnelLink(s *tunnelSession) (*transport, error) {
	d.mu.Lock()
	profile, auth, epoch := d.profile, d.auth, d.epoch
	d.mu.Unlock()
	if auth == nil {
		return nil, offline
	}
	s.sync(epoch)
	if s.link != nil {
		return s.link, nil
	}
	link, _, err := handshake(profile, auth)
	if err != nil {
		return nil, err
	}
	// Forwards stay open indefinitely; keepalive detects a dead link instead.
	link.netConn.SetDeadline(time.Time{})
	d.mu.Lock()
	stale := d.epoch != epoch
	d.mu.Unlock()
	if stale {
		link.Close()
		return nil, offline
	}
	s.link = link
	s.current.Store(link)
	go func() {
		link.Wait()
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.link == link {
			s.link = nil
			s.current.Store(nil)
		}
		for _, t := range s.list {
			if t.link == link {
				t.stop(tunnelLinkClosed)
			}
		}
	}()
	return link, nil
}

func (d *Desktop) StartTunnel(spec TunnelSpec) (TunnelState, error) {
	if err := spec.valid(); err != nil {
		return TunnelState{}, err
	}
	s := &d.tunnels
	s.mu.Lock()
	defer s.mu.Unlock()
	link, err := d.tunnelLink(s)
	if err != nil {
		return TunnelState{}, err
	}
	if len(s.list) >= tunnelLimit {
		return TunnelState{}, fmt.Errorf("เปิด Port forwarding ได้สูงสุด %d รายการ", tunnelLimit)
	}
	t := &tunnel{spec: spec, link: link, running: true, conns: map[net.Conn]struct{}{}}
	listen := net.JoinHostPort("127.0.0.1", strconv.Itoa(spec.Listen))
	var open func(net.Conn)
	switch spec.Kind {
	case "L":
		target := net.JoinHostPort(spec.Host, strconv.Itoa(spec.Port))
		t.listener, err = net.Listen("tcp", listen)
		open = func(c net.Conn) {
			remote, err := link.Dial("tcp", target)
			if err != nil {
				t.fail(serverRefused(target, err))
				return
			}
			t.pipe(c, remote)
		}
	case "D":
		t.listener, err = net.Listen("tcp", listen)
		open = func(c net.Conn) {
			remote, target, err := socks5(c, func(target string) (net.Conn, error) { return link.Dial("tcp", target) })
			if err != nil {
				if target != "" {
					t.fail(serverRefused(target, err))
				}
				return
			}
			t.pipe(c, remote)
		}
	case "R":
		target := net.JoinHostPort(spec.Host, strconv.Itoa(spec.Port))
		// The server's own loopback: sshd's GatewayPorts decides wider binding.
		t.listener, err = link.Listen("tcp", listen)
		open = func(c net.Conn) {
			local, err := net.DialTimeout("tcp", target, tunnelDialWait)
			if err != nil {
				t.fail("เครื่องนี้ติดต่อ " + target + " ไม่ได้")
				return
			}
			t.pipe(c, local)
		}
	}
	if err != nil {
		if spec.Kind == "R" {
			return TunnelState{}, fmt.Errorf("เซิร์ฟเวอร์ไม่เปิดพอร์ต %d ให้ พอร์ตอาจถูกใช้อยู่ หรือเซิร์ฟเวอร์ไม่อนุญาต Remote forwarding (AllowTcpForwarding)", spec.Listen)
		}
		return TunnelState{}, fmt.Errorf("เปิดพอร์ต %d บนเครื่องนี้ไม่ได้ พอร์ตอาจถูกใช้อยู่ หรือต่ำกว่า 1024 ซึ่งต้องใช้สิทธิ์ผู้ดูแล", spec.Listen)
	}
	t.addr = t.listener.Addr().String()
	s.next++
	t.id = s.next
	s.list = append(s.list, t)
	go t.accept(open)
	return t.state(), nil
}

// StopTunnel closes the tunnel with its connections and forgets it.
func (d *Desktop) StopTunnel(id int) error {
	s := &d.tunnels
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, t := range s.list {
		if t.id == id {
			t.stop("")
			s.list = append(s.list[:i], s.list[i+1:]...)
			return nil
		}
	}
	return errors.New("ไม่พบ Port forwarding นี้")
}

func (d *Desktop) Tunnels() []TunnelState {
	d.mu.Lock()
	epoch := d.epoch
	d.mu.Unlock()
	s := &d.tunnels
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sync(epoch)
	list := make([]TunnelState, 0, len(s.list))
	for _, t := range s.list {
		list = append(list, t.state())
	}
	return list
}

func (t *tunnel) state() TunnelState {
	t.mu.Lock()
	defer t.mu.Unlock()
	return TunnelState{ID: t.id, Spec: t.spec, Address: t.addr, Running: t.running, Active: t.active,
		Total: t.total, Sent: t.sent.Load(), Received: t.received.Load(), Error: t.err}
}

func (t *tunnel) fail(message string) {
	t.mu.Lock()
	t.err = message
	t.mu.Unlock()
}

func (t *tunnel) stop(message string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.running {
		return
	}
	t.running = false
	if message != "" {
		t.err = message
	}
	t.listener.Close()
	for c := range t.conns {
		c.Close()
	}
	clear(t.conns)
}

func (t *tunnel) accept(open func(net.Conn)) {
	for {
		c, err := t.listener.Accept()
		if err != nil {
			// A closed listener (stop, or the SSH link ended) ends the loop;
			// anything else, such as running out of descriptors, is retried.
			t.mu.Lock()
			running := t.running
			t.mu.Unlock()
			if !running || errors.Is(err, net.ErrClosed) || errors.Is(err, io.EOF) {
				t.stop(tunnelLinkClosed)
				return
			}
			time.Sleep(100 * time.Millisecond)
			continue
		}
		t.mu.Lock()
		admitted := t.running && t.active < tunnelConnLimit
		if admitted {
			t.conns[c] = struct{}{}
			t.active++
			t.total++
		}
		t.mu.Unlock()
		if !admitted {
			c.Close()
			continue
		}
		go func() {
			open(c)
			t.mu.Lock()
			delete(t.conns, c)
			t.active--
			t.mu.Unlock()
			c.Close()
		}()
	}
}

// pipe copies both ways until both directions end. A stop closes both ends.
func (t *tunnel) pipe(c, dest net.Conn) {
	t.mu.Lock()
	if !t.running {
		t.mu.Unlock()
		dest.Close()
		return
	}
	t.conns[dest] = struct{}{}
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.conns, dest)
		t.mu.Unlock()
		dest.Close()
	}()
	done := make(chan struct{})
	go func() {
		io.Copy(counted{dest, &t.sent}, c)
		closeWrite(dest)
		close(done)
	}()
	io.Copy(counted{c, &t.received}, dest)
	closeWrite(c)
	<-done
}

type counted struct {
	io.Writer
	n *atomic.Uint64
}

func (w counted) Write(b []byte) (int, error) {
	n, err := w.Writer.Write(b)
	w.n.Add(uint64(n))
	return n, err
}

func closeWrite(c net.Conn) {
	if h, ok := c.(interface{ CloseWrite() error }); ok {
		h.CloseWrite()
	} else {
		c.Close()
	}
}

func serverRefused(target string, err error) string {
	var open *ssh.OpenChannelError
	if errors.As(err, &open) && open.Reason == ssh.Prohibited {
		return "เซิร์ฟเวอร์ไม่อนุญาตให้ส่งต่อไปยัง " + target + " (AllowTcpForwarding หรือ PermitOpen)"
	}
	return "เซิร์ฟเวอร์ติดต่อ " + target + " ไม่ได้"
}

// socks5 answers one SOCKS5 CONNECT request without authentication
// (RFC 1928), as browsers and command line tools send it. Host names are
// resolved by the server, like OpenSSH -D. It returns the opened connection
// and, once a request was read, the target it asked for.
func socks5(c net.Conn, dial func(string) (net.Conn, error)) (net.Conn, string, error) {
	c.SetDeadline(time.Now().Add(tunnelDialWait))
	defer c.SetDeadline(time.Time{})
	head := make([]byte, 2)
	if _, err := io.ReadFull(c, head); err != nil || head[0] != 5 || head[1] == 0 {
		return nil, "", errors.New("not socks5")
	}
	methods := make([]byte, head[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return nil, "", err
	}
	if !bytesContain(methods, 0) {
		c.Write([]byte{5, 0xff})
		return nil, "", errors.New("authentication required")
	}
	if _, err := c.Write([]byte{5, 0}); err != nil {
		return nil, "", err
	}
	req := make([]byte, 4)
	if _, err := io.ReadFull(c, req); err != nil || req[0] != 5 {
		return nil, "", errors.New("bad request")
	}
	reply := func(code byte) { c.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0}) }
	var host string
	switch req[3] {
	case 1, 4:
		ip := make([]byte, 4)
		if req[3] == 4 {
			ip = make([]byte, 16)
		}
		if _, err := io.ReadFull(c, ip); err != nil {
			return nil, "", err
		}
		host = net.IP(ip).String()
	case 3:
		n := make([]byte, 1)
		if _, err := io.ReadFull(c, n); err != nil || n[0] == 0 {
			return nil, "", errors.New("bad host")
		}
		name := make([]byte, n[0])
		if _, err := io.ReadFull(c, name); err != nil {
			return nil, "", err
		}
		host = string(name)
	default:
		reply(8) // Address type not supported.
		return nil, "", errors.New("bad address type")
	}
	port := make([]byte, 2)
	if _, err := io.ReadFull(c, port); err != nil {
		return nil, "", err
	}
	if req[1] != 1 {
		reply(7) // Only CONNECT; no BIND or UDP ASSOCIATE.
		return nil, "", errors.New("unsupported command")
	}
	target := net.JoinHostPort(host, strconv.Itoa(int(port[0])<<8|int(port[1])))
	remote, err := dial(target)
	if err != nil {
		reply(5)
		return nil, target, err
	}
	reply(0)
	return remote, target, nil
}

func bytesContain(b []byte, v byte) bool {
	for _, x := range b {
		if x == v {
			return true
		}
	}
	return false
}
