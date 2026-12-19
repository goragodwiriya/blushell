package main

import (
	"errors"
	"io"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// access is how the workspace's features reach the server after Login:
// each opens its own connection with the login's credential, or, when the
// login asked the user something such as a one-time code, which cannot be
// replayed, all of them share the login's connection.
type access struct {
	profile Profile
	auth    *credential
	shared  *master
}

func (a *access) open() (*transport, error) {
	if a.shared != nil {
		return a.shared.open()
	}
	c, _, err := handshake(a.profile, a.auth)
	return c, err
}

func (a *access) close() {
	if a.shared != nil {
		a.shared.close()
	}
}

var errSignedOut = errors.New("ต้องยืนยันตัวตนกับเซิร์ฟเวอร์อีกครั้ง เลือกเครื่องจากรายการเพื่อเชื่อมต่อใหม่")

// master keeps the one connection of a login that asked the user, like
// OpenSSH's ControlMaster. Each feature gets a view of it: an ssh.Client
// whose channels are its own and close together, while the link and its
// keepalive belong to the master. A dead link is logged in to again, which
// asks the user again; once they decline, the login is over.
type master struct {
	profile Profile
	auth    *credential
	dial    sync.Mutex // one login, and so one round of questions, at a time
	mu      sync.Mutex
	link    *link
	err     error
}

func newMaster(p Profile, auth *credential, c *transport) *master {
	return &master{profile: p, auth: auth, link: newLink(c)}
}

// masterCheck bounds the probe of an idle link before a feature uses it,
// so a link that died quietly is replaced now rather than at the next
// keepalive.
var masterCheck = 15 * time.Second

func (m *master) open() (*transport, error) {
	m.dial.Lock()
	defer m.dial.Unlock()
	m.mu.Lock()
	l, err := m.link, m.err
	m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if l != nil && !l.alive(masterCheck) {
		l.t.Close()
		l = nil
	}
	if l == nil {
		c, _, err := handshake(m.profile, m.auth)
		if err != nil {
			if errors.Is(err, errDeclined) || errors.Is(err, errUnanswered) {
				m.mu.Lock()
				m.err = errSignedOut
				m.mu.Unlock()
			}
			return nil, err
		}
		l = newLink(c)
		m.mu.Lock()
		if m.err != nil {
			m.mu.Unlock()
			c.Close()
			return nil, m.err
		}
		m.link = l
		m.mu.Unlock()
	}
	return l.view()
}

// close ends the link and every view. It never waits for a login in
// progress, which ends on its own and finds the master closed.
func (m *master) close() {
	m.mu.Lock()
	l := m.link
	m.link, m.err = nil, offline
	m.mu.Unlock()
	if l != nil {
		l.t.Close()
	}
}

// link is one logged-in connection of a master and the views on it.
type link struct {
	t     *transport
	done  chan struct{}
	mu    sync.Mutex
	views map[*view]struct{}
	// forward receives the server's forwarded-tcpip channels: the view
	// that asked for remote forwards, which only the tunnel link does.
	forward *view
}

func newLink(t *transport) *link {
	l := &link{t: t, done: make(chan struct{}), views: make(map[*view]struct{})}
	forwarded := t.HandleChannelOpen("forwarded-tcpip")
	go func() {
		for ch := range forwarded {
			l.route(ch)
		}
	}()
	go func() {
		t.Wait()
		close(l.done)
		l.mu.Lock()
		views := make([]*view, 0, len(l.views))
		for v := range l.views {
			views = append(views, v)
		}
		l.mu.Unlock()
		for _, v := range views {
			v.Close()
		}
	}()
	return l
}

func (l *link) alive(wait time.Duration) bool {
	select {
	case <-l.done:
		return false
	default:
	}
	reply := make(chan error, 1)
	go func() {
		_, _, err := l.t.SendRequest("keepalive@openssh.com", true, nil)
		reply <- err
	}()
	select {
	case err := <-reply:
		return err == nil
	case <-time.After(wait):
		return false
	}
}

func (l *link) view() (*transport, error) {
	v := &view{Conn: l.t.Client, l: l, done: make(chan struct{}), channels: make(map[*viewChannel]struct{}), incoming: make(chan ssh.NewChannel)}
	l.mu.Lock()
	select {
	case <-l.done:
		l.mu.Unlock()
		return nil, errors.New("การเชื่อมต่อ SSH ขาดหาย ลองอีกครั้ง")
	default:
	}
	l.views[v] = struct{}{}
	l.mu.Unlock()
	requests := make(chan *ssh.Request)
	close(requests) // the server's global requests reach the master, which declines them
	return &transport{ssh.NewClient(v, v.incoming, requests), v}, nil
}

// route hands a forwarded channel to the view that listens. The view's
// incoming channel is closed only under l.mu, after its done.
func (l *link) route(ch ssh.NewChannel) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.forward
	if v == nil {
		ch.Reject(ssh.Prohibited, "no forwarding requested")
		return
	}
	select {
	case <-v.done:
		ch.Reject(ssh.Prohibited, "no forwarding requested")
	case v.incoming <- ch:
	}
}

func (l *link) drop(v *view) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.views, v)
	if l.forward == v {
		l.forward = nil
	}
	close(v.incoming)
}

// view is one feature's share of a link. Closing it, or a passed
// deadline, closes only the channels it opened.
type view struct {
	ssh.Conn // the link's connection: metadata only; the methods below decide the rest
	l        *link
	mu       sync.Mutex
	closed   bool
	done     chan struct{}
	channels map[*viewChannel]struct{}
	incoming chan ssh.NewChannel
	watch    watchdog
}

type viewChannel struct {
	ssh.Channel
	v *view
}

func (c *viewChannel) Close() error {
	c.v.mu.Lock()
	delete(c.v.channels, c)
	c.v.mu.Unlock()
	return c.Channel.Close()
}

// OpenChannel opens a channel on the link. Like a closed connection, a
// closed view ends a pending open at once; a late channel is closed.
func (v *view) OpenChannel(name string, data []byte) (ssh.Channel, <-chan *ssh.Request, error) {
	type opened struct {
		ch   ssh.Channel
		reqs <-chan *ssh.Request
		err  error
	}
	result := make(chan opened, 1)
	go func() {
		ch, reqs, err := v.Conn.OpenChannel(name, data)
		result <- opened{ch, reqs, err}
	}()
	var r opened
	select {
	case r = <-result:
	case <-v.done:
		go func() {
			if r := <-result; r.err == nil {
				r.ch.Close()
				go ssh.DiscardRequests(r.reqs)
			}
		}()
		return nil, nil, io.EOF
	}
	if r.err != nil {
		return nil, nil, r.err
	}
	c := &viewChannel{r.ch, v}
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		r.ch.Close()
		go ssh.DiscardRequests(r.reqs)
		return nil, nil, io.EOF
	}
	v.channels[c] = struct{}{}
	v.mu.Unlock()
	return c, r.reqs, nil
}

func (v *view) SendRequest(name string, wantReply bool, payload []byte) (bool, []byte, error) {
	if name == "tcpip-forward" {
		v.l.mu.Lock()
		select {
		case <-v.done:
		default:
			v.l.forward = v
		}
		v.l.mu.Unlock()
	}
	type replied struct {
		ok      bool
		payload []byte
		err     error
	}
	result := make(chan replied, 1)
	go func() {
		ok, payload, err := v.Conn.SendRequest(name, wantReply, payload)
		result <- replied{ok, payload, err}
	}()
	select {
	case r := <-result:
		return r.ok, r.payload, r.err
	case <-v.done:
		return false, nil, io.EOF
	}
}

// Close closes the view's channels, never the link. A channel closes when
// the server confirms; that happens in the background, so a caller does
// not wait on a link that stopped answering.
func (v *view) Close() error {
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return nil
	}
	v.closed = true
	close(v.done)
	channels := v.channels
	v.channels = nil
	v.mu.Unlock()
	v.watch.stop()
	v.l.drop(v)
	go func() {
		for c := range channels {
			c.Channel.Close()
		}
	}()
	return nil
}

func (v *view) Wait() error {
	select {
	case <-v.done:
	case <-v.l.done:
	}
	return io.EOF
}

func (v *view) SetDeadline(t time.Time) error {
	v.SetReadDeadline(t)
	return v.SetWriteDeadline(t)
}
func (v *view) SetReadDeadline(t time.Time) error {
	v.watch.set(&v.watch.read, t, func() { v.Close() })
	return nil
}
func (v *view) SetWriteDeadline(t time.Time) error {
	v.watch.set(&v.watch.write, t, func() { v.Close() })
	return nil
}
