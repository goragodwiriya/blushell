package main

import (
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

func TestWatchLifecycle(t *testing.T) {
	d := &Desktop{}
	defer d.Disconnect()
	p := Profile{Target: Target{"example.org", 22, "user"}, Fingerprint: "pin"}
	if _, err := d.StartWatch(1, Profile{Target: p.Target}, "test", ""); err == nil {
		t.Fatal("empty pin")
	}
	if ok, err := d.startWatch(1, p, func() (*credential, error) { return nil, nil }); ok || err != nil || len(d.fleet.active) != 0 {
		t.Fatal("picker cancellation", err)
	}
	old, ctx, err := d.fleet.reserve(1, p.Target)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = d.fleet.reserve(2, Target{"EXAMPLE.org", 22, "other"}); err == nil {
		t.Fatal("duplicate endpoint")
	}
	if _, err = d.WatchTick(1); err == nil {
		t.Fatal("pending login sampled")
	}
	d.StopWatch(1)
	if ctx.Err() == nil {
		t.Fatal("pending watch not cancelled")
	}
	for i := 1; i <= watchLimit; i++ {
		if _, _, err = d.fleet.reserve(i, Target{"example.org", i, "u"}); err != nil {
			t.Fatal(err)
		}
	}
	d.fleet.remove(1, old)
	if len(d.fleet.active) != watchLimit {
		t.Fatal("late cleanup removed new session")
	}
	if _, _, err = d.fleet.reserve(4, Target{"other", 22, "u"}); err == nil {
		t.Fatal("missing limit")
	}
	d.Disconnect()
	if len(d.fleet.active) != 0 {
		t.Fatal("disconnect leaked sessions")
	}
}

func TestCancelWatchHandshake(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	d := &Desktop{}
	defer d.Disconnect()
	p := Profile{Target: Target{"127.0.0.1", l.Addr().(*net.TCPAddr).Port, "test"}, Fingerprint: "pin"}
	done := make(chan error, 1)
	go func() { _, err := d.StartWatch(1, p, "fixture", ""); done <- err }()
	l.(*net.TCPListener).SetDeadline(time.Now().Add(3 * time.Second))
	c, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	d.StopWatches()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("unexpected SSH login")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stop blocked by handshake")
	}
}

func testRemoteWatches(t *testing.T, d *Desktop, p Profile) {
	t.Helper()
	main := d.live
	choose := func() (*credential, error) {
		key, err := loadKey(os.Getenv("BLU_TEST_KEY"), "")
		if err != nil {
			return nil, err
		}
		return keyLogin(key), nil
	}
	if _, err := d.startWatch(1, p, choose); err == nil {
		t.Fatal("extra connection for active host")
	}
	secondary := p
	secondary.Target.Host = "localhost"
	bad := secondary
	bad.Fingerprint = "other"
	if _, err := d.startWatch(1, bad, choose); !errors.Is(err, changed) {
		t.Fatal("pin mismatch", err)
	}
	if ok, err := d.startWatch(2, secondary, choose); !ok || err != nil {
		t.Fatal("watch login", err)
	}
	if _, err := d.startWatch(3, secondary, choose); err == nil {
		t.Fatal("duplicate watch")
	}
	w := d.fleet.active[2]
	conn := w.live.conn
	v, err := d.WatchTick(2)
	if err != nil || v.CPU != nil || v.Memory == 0 || v.Disk == 0 || v.Processes != nil {
		t.Fatal("watch sample", err)
	}
	if _, err := d.Tick(false, false); err != nil {
		t.Fatal("primary interrupted", err)
	}
	time.Sleep(100 * time.Millisecond)
	v, err = d.WatchTick(2)
	if err != nil || v.CPU == nil || v.Services != nil || w.live.conn != conn {
		t.Fatal("watch reuse", err)
	}
	if path, _ := keyRecord(secondary); path != "" {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("saved watch key")
		}
	}
	conn.Close()
	if _, err := d.WatchTick(2); err == nil {
		t.Fatal("dead connection sampled")
	}
	if len(d.fleet.active) != 0 {
		t.Fatal("failed watch remained active")
	}
	if ok, err := d.startWatch(3, secondary, choose); !ok || err != nil {
		t.Fatal(err)
	}
	d.StopWatches()
	if _, err := d.WatchTick(3); err == nil {
		t.Fatal("sampled after stop")
	}
	if d.live != main || d.profile != p {
		t.Fatal("main login replaced")
	}
}
