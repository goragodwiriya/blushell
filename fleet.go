package main

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const watchLimit = 3

// Watches never own workspace credentials, terminals or file sessions.
// The group mutex protects membership and polling flags, never network I/O.
type watchGroup struct {
	mu     sync.Mutex
	active map[int]*serverWatch
}

type serverWatch struct {
	target  Target
	cancel  context.CancelFunc
	live    *monitor
	polling bool
}

func sameEndpoint(a, b Target) bool {
	return a.Port == b.Port && strings.EqualFold(a.Host, b.Host)
}

func (g *watchGroup) reserve(id int, target Target) (*serverWatch, context.Context, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.active) >= watchLimit {
		return nil, nil, errors.New("ติดตามได้สูงสุด 3 เครื่องเพิ่มเติม")
	}
	if id <= 0 || g.active[id] != nil {
		return nil, nil, errors.New("รหัสติดตามไม่ถูกต้อง")
	}
	for _, other := range g.active {
		if sameEndpoint(other.target, target) {
			return nil, nil, errors.New("กำลังติดตามเครื่องนี้อยู่")
		}
	}
	if g.active == nil {
		g.active = make(map[int]*serverWatch)
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &serverWatch{target: target, cancel: cancel}
	g.active[id] = w
	return w, ctx, nil
}

// An empty password requests a fresh native file choice, never a saved path;
// passphrase unlocks that key file when it is encrypted.
// Cancellation in the chooser returns false without disturbing the main login.
func (d *Desktop) StartWatch(id int, p Profile, password, passphrase string) (bool, error) {
	return d.startWatch(id, p, func() (*credential, error) {
		if password != "" {
			return passwordLogin(password), nil
		}
		path, err := runtime.OpenFileDialog(d.ctx, runtime.OpenDialogOptions{
			Title:            "เลือก Private Key เพื่อติดตาม " + p.Target.Host,
			DefaultDirectory: keyDirectory(""), ShowHiddenFiles: true,
		})
		if err != nil || path == "" {
			return nil, err
		}
		key, err := loadKey(path, passphrase)
		if err != nil {
			return nil, err
		}
		return keyLogin(key), nil
	})
}

func (d *Desktop) startWatch(id int, p Profile, choose func() (*credential, error)) (bool, error) {
	if !p.Target.valid() || p.Fingerprint == "" {
		return false, errors.New("เลือกโปรไฟล์ที่ยืนยันลายนิ้วมือ SSH แล้ว")
	}
	// Reserve first so closing the overview cancels even a request waiting
	// for a primary dashboard tick to release the workspace mutex.
	w, ctx, err := d.fleet.reserve(id, p.Target)
	if err != nil {
		return false, err
	}
	d.mu.Lock()
	primary := d.live != nil && sameEndpoint(d.profile.Target, p.Target)
	d.mu.Unlock()
	if ctx.Err() != nil {
		return false, nil
	}
	if primary {
		d.fleet.remove(id, w)
		return false, errors.New("เครื่องหลักมีข้อมูลสดอยู่แล้ว")
	}
	auth, err := choose()
	if err != nil || auth == nil || ctx.Err() != nil {
		d.fleet.remove(id, w)
		return false, err
	}
	conn, _, err := handshakeContext(ctx, p, auth)
	if err != nil {
		d.fleet.remove(id, w)
		return false, err
	}
	d.fleet.mu.Lock()
	defer d.fleet.mu.Unlock()
	if d.fleet.active[id] != w {
		conn.Close()
		return false, nil
	}
	w.live = &monitor{conn: conn}
	return true, nil
}

func (d *Desktop) WatchTick(id int) (Sample, error) {
	g := &d.fleet
	g.mu.Lock()
	w := g.active[id]
	if w == nil || w.live == nil || w.polling {
		g.mu.Unlock()
		return Sample{}, errors.New("เครื่องนี้ยังไม่พร้อมอ่านข้อมูล")
	}
	w.polling = true
	g.mu.Unlock()

	v, err := w.live.poll(false, false)
	if err != nil {
		g.remove(id, w)
		return Sample{}, errors.New("อ่านข้อมูลสดไม่ได้ ตรวจสอบ SSH และสิทธิ์อ่านข้อมูล Linux")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active[id] != w {
		return Sample{}, offline
	}
	w.polling = false
	return v, nil
}

// An old poll or pending login must never remove a newer watch with the same ID.
func (g *watchGroup) remove(id int, expected *serverWatch) {
	g.mu.Lock()
	w := g.active[id]
	if w == nil || (expected != nil && w != expected) {
		g.mu.Unlock()
		return
	}
	delete(g.active, id)
	g.mu.Unlock()
	w.close()
}
func (w *serverWatch) close() {
	w.cancel()
	if w.live != nil {
		w.live.conn.Close()
	}
}
func (d *Desktop) StopWatch(id int) { d.fleet.remove(id, nil) }
func (d *Desktop) StopWatches() {
	g := &d.fleet
	g.mu.Lock()
	old := g.active
	g.active = nil
	g.mu.Unlock()
	for _, w := range old {
		w.close()
	}
}
