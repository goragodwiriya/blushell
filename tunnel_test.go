package main

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestTunnelSpecs(t *testing.T) {
	for _, s := range []TunnelSpec{
		{Kind: "L", Listen: 13306, Host: "127.0.0.1", Port: 3306},
		{Kind: "L", Host: "db.internal", Port: 5432},
		{Kind: "R", Listen: 8080, Host: "::1", Port: 3000},
		{Kind: "D", Listen: 1080},
		{Kind: "D"},
	} {
		if err := s.valid(); err != nil {
			t.Fatal(s, err)
		}
	}
	for _, s := range []TunnelSpec{
		{Kind: "X", Host: "h", Port: 1},
		{Kind: "L", Listen: -1, Host: "h", Port: 1},
		{Kind: "L", Listen: 65536, Host: "h", Port: 1},
		{Kind: "L", Host: "h", Port: 0},
		{Kind: "L", Host: "", Port: 22},
		{Kind: "L", Host: "-oProxyCommand=x", Port: 22},
		{Kind: "R", Host: "a b", Port: 22},
		{Kind: "D", Host: "h"},
		{Kind: "D", Port: 80},
	} {
		if s.valid() == nil {
			t.Fatal("accepted", s)
		}
	}
	d := &Desktop{}
	if _, err := d.StartTunnel(TunnelSpec{Kind: "D"}); !errors.Is(err, offline) {
		t.Fatal("offline start", err)
	}
	if list := d.Tunnels(); len(list) != 0 {
		t.Fatal(list)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p := SavedProfile{Target: Target{"host", 22, "ops"}, Fingerprint: "pin", Tunnels: []TunnelSpec{{Kind: "D", Listen: 1080}}}
	if err := d.SaveProfiles([]SavedProfile{p}); err != nil {
		t.Fatal(err)
	}
	if list, err := d.Profiles(nil); err != nil || len(list) != 1 || len(list[0].Tunnels) != 1 || list[0].Tunnels[0].Listen != 1080 {
		t.Fatal("saved tunnels", list, err)
	}
	p.Tunnels = []TunnelSpec{{Kind: "L", Host: "bad host", Port: 1}}
	if d.SaveProfiles([]SavedProfile{p}) == nil {
		t.Fatal("saved an invalid tunnel")
	}
}

// socksClient sends one SOCKS5 CONNECT and returns the reply code.
func socksClient(t *testing.T, c net.Conn, request []byte) byte {
	t.Helper()
	if _, err := c.Write([]byte{5, 1, 0}); err != nil {
		t.Fatal(err)
	}
	method := make([]byte, 2)
	if _, err := io.ReadFull(c, method); err != nil || !bytes.Equal(method, []byte{5, 0}) {
		t.Fatal("method", method, err)
	}
	if _, err := c.Write(request); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 10)
	if _, err := io.ReadFull(c, reply); err != nil {
		t.Fatal("reply", err)
	}
	return reply[1]
}

func TestSocks5(t *testing.T) {
	for _, c := range []struct {
		request []byte
		target  string
		code    byte
	}{
		{[]byte{5, 1, 0, 3, 11, 'd', 'b', '.', 'i', 'n', 't', 'e', 'r', 'n', 'a', 'l', 0x0c, 0xea}, "db.internal:3306", 0},
		{[]byte{5, 1, 0, 1, 10, 0, 0, 7, 0, 80}, "10.0.0.7:80", 0},
		{append(append([]byte{5, 1, 0, 4}, net.ParseIP("2001:db8::1")...), 1, 187), "[2001:db8::1]:443", 0},
		{[]byte{5, 1, 0, 1, 10, 0, 0, 8, 0, 81}, "10.0.0.8:81", 5},
		{[]byte{5, 2, 0, 1, 10, 0, 0, 7, 0, 80}, "", 7},
	} {
		server, client := net.Pipe()
		got := make(chan string, 1)
		go func() {
			remote, target, err := socks5(server, func(target string) (net.Conn, error) {
				if strings.HasSuffix(target, ":81") {
					return nil, errors.New("refused")
				}
				a, b := net.Pipe()
				go func() { b.Write([]byte("hi")); b.Close() }()
				return a, nil
			})
			if err == nil {
				buf := make([]byte, 2)
				io.ReadFull(remote, buf)
				target += "/" + string(buf)
			}
			got <- target
			server.Close()
		}()
		code := socksClient(t, client, c.request)
		target := <-got
		client.Close()
		if code != c.code || !strings.HasPrefix(target, c.target) || (code == 0 && !strings.HasSuffix(target, "/hi")) {
			t.Fatal(c.target, code, target)
		}
	}
	// A client that offers only username/password is turned away.
	server, client := net.Pipe()
	go func() { socks5(server, nil); server.Close() }()
	client.Write([]byte{5, 1, 2})
	reply := make([]byte, 2)
	if _, err := io.ReadFull(client, reply); err != nil || reply[1] != 0xff {
		t.Fatal("auth", reply, err)
	}
	client.Close()
}

// testRemoteTunnels runs against tests/openssh.sh, whose sshd permits
// forwarding only to 127.0.0.1:BLU_TEST_ECHO. It leaves one SOCKS proxy
// open and returns its address, so the caller can see a new login close it.
func testRemoteTunnels(t *testing.T, d *Desktop) string {
	t.Helper()
	port, err := strconv.Atoi(os.Getenv("BLU_TEST_ECHO"))
	if err != nil {
		t.Fatal("BLU_TEST_ECHO", err)
	}
	echo, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	roundTrip := func(name string, c net.Conn) {
		t.Helper()
		c.SetDeadline(time.Now().Add(10 * time.Second))
		defer c.Close()
		if _, err := c.Write([]byte("ping " + name)); err != nil {
			t.Fatal(name, err)
		}
		buf := make([]byte, len("ping "+name))
		if _, err := io.ReadFull(c, buf); err != nil || string(buf) != "ping "+name {
			t.Fatal(name, string(buf), err)
		}
	}
	dial := func(name, addr string) net.Conn {
		t.Helper()
		c, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err != nil {
			t.Fatal(name, err)
		}
		return c
	}
	state := func(id int) TunnelState {
		for _, s := range d.Tunnels() {
			if s.ID == id {
				return s
			}
		}
		return TunnelState{}
	}

	local, err := d.StartTunnel(TunnelSpec{Kind: "L", Host: "127.0.0.1", Port: port})
	if err != nil || !local.Running || !strings.HasPrefix(local.Address, "127.0.0.1:") {
		t.Fatal("local", local, err)
	}
	roundTrip("local", dial("local", local.Address))

	remote, err := d.StartTunnel(TunnelSpec{Kind: "R", Host: "127.0.0.1", Port: port})
	if err != nil || !remote.Running {
		t.Fatal("remote", err)
	}
	// The test server is this computer, so its loopback port is reachable here.
	roundTrip("remote", dial("remote", remote.Address))

	socks, err := d.StartTunnel(TunnelSpec{Kind: "D"})
	if err != nil {
		t.Fatal("socks", err)
	}
	c := dial("socks", socks.Address)
	if code := socksClient(t, c, []byte{5, 1, 0, 1, 127, 0, 0, 1, byte(port >> 8), byte(port)}); code != 0 {
		t.Fatal("socks reply", code)
	}
	roundTrip("socks", c)

	// sshd refuses other destinations; the tunnel stays open and says why.
	denied, err := d.StartTunnel(TunnelSpec{Kind: "L", Host: "127.0.0.1", Port: port + 1})
	if err != nil {
		t.Fatal(err)
	}
	c = dial("denied", denied.Address)
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	if n, _ := c.Read(make([]byte, 1)); n != 0 {
		t.Fatal("denied destination answered")
	}
	c.Close()
	for i := 0; i < 50 && state(denied.ID).Error == ""; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if s := state(denied.ID); !s.Running || !strings.Contains(s.Error, "ไม่อนุญาต") {
		t.Fatal("denied state", s)
	}
	if _, err := d.StartTunnel(TunnelSpec{Kind: "L", Listen: mustPort(local.Address), Host: "127.0.0.1", Port: port}); err == nil {
		t.Fatal("reused a busy local port")
	}

	for i := 0; i < 50 && state(local.ID).Active != 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if s := state(local.ID); s.Total != 1 || s.Active != 0 || s.Sent != 10 || s.Received != 10 {
		t.Fatal("counters", s)
	}
	if err := d.StopTunnel(local.ID); err != nil || state(local.ID).ID != 0 {
		t.Fatal("stop", err)
	}
	if c, err := net.DialTimeout("tcp", local.Address, time.Second); err == nil {
		c.Close()
		t.Fatal("stopped tunnel still listens")
	}

	// A lost link stops every tunnel and frees its port; the next start reconnects.
	d.tunnels.abort()
	for i := 0; i < 50 && state(socks.ID).Running; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if s := state(socks.ID); s.Running || s.Error != tunnelLinkClosed {
		t.Fatal("after link loss", s)
	}
	if c, err := net.DialTimeout("tcp", socks.Address, time.Second); err == nil {
		c.Close()
		t.Fatal("socks port open after link loss")
	}
	again, err := d.StartTunnel(TunnelSpec{Kind: "L", Host: "127.0.0.1", Port: port})
	if err != nil {
		t.Fatal("restart", err)
	}
	roundTrip("again", dial("again", again.Address))
	for _, s := range d.Tunnels() {
		if err := d.StopTunnel(s.ID); err != nil {
			t.Fatal(err)
		}
	}
	if len(d.Tunnels()) != 0 {
		t.Fatal("tunnels left")
	}
	left, err := d.StartTunnel(TunnelSpec{Kind: "D"})
	if err != nil {
		t.Fatal(err)
	}
	return left.Address
}

func mustPort(addr string) int {
	_, p, _ := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(p)
	return n
}
