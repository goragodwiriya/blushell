package main

import (
	"encoding/base64"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/crypto/ssh"
)

// Each PTY has independent flow control and deadlines. Stopping the dashboard
// cannot close an editor or an interactive sudo prompt.
type terminals struct {
	mu    sync.Mutex
	next  int
	ready *transport
	items map[int]*pty
}
type pty struct {
	conn   *transport
	s      *ssh.Session
	stdin  io.WriteCloser
	output *io.PipeReader
}

var offline = errors.New("ยังไม่ได้เชื่อมต่อ SSH")
var ended = errors.New("ปิด Terminal แล้ว")

func (t *terminals) closeAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ready != nil {
		t.ready.Close()
		t.ready = nil
	}
	for id, p := range t.items {
		p.close()
		delete(t.items, id)
	}
}
func (p *pty) close() {
	p.output.Close()
	p.conn.Close()
}
func (t *terminals) get(id int) *pty {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.items[id]
}

func (d *Desktop) OpenShell(cols, rows int, action, target string, elevate bool) (int, error) {
	command, err := buildAction(action, target, elevate)
	if err != nil {
		return 0, err
	}
	if !dimensions(cols, rows) {
		return 0, errors.New("ขนาด Terminal ไม่ถูกต้อง")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.auth == nil {
		return 0, offline
	}
	t := &d.shells
	c := t.ready
	t.ready = nil
	if c == nil {
		c, _, err = handshake(d.profile, d.auth)
		if err != nil {
			return 0, err
		}
	}
	c.netConn.SetDeadline(time.Now().Add(15 * time.Second))
	s, err := c.NewSession()
	if err != nil {
		c.Close()
		return 0, err
	}
	input, err := s.StdinPipe()
	if err != nil {
		c.Close()
		return 0, err
	}
	reader, writer := io.Pipe()
	s.Stdout = writer
	s.Stderr = writer
	if err = s.RequestPty("xterm-256color", rows, cols, ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 38400, ssh.TTY_OP_OSPEED: 38400}); err != nil {
		c.Close()
		return 0, errors.New("เครื่องปลายทางไม่อนุญาตให้ใช้ PTY")
	}
	if command == "" {
		err = s.Shell()
	} else {
		err = s.Start(command)
	}
	if err != nil {
		c.Close()
		return 0, err
	}
	c.netConn.SetDeadline(time.Time{})
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.items == nil {
		t.items = make(map[int]*pty)
	}
	t.next++
	id := t.next
	t.items[id] = &pty{c, s, input, reader}
	go func() {
		err := s.Wait()
		writer.CloseWithError(err)
		c.Close()
	}()
	return id, nil
}

// A single outstanding read per tab gives backpressure even for very noisy tools.
func (d *Desktop) ShellRead(id int) (string, error) {
	p := d.shells.get(id)
	if p == nil {
		return "", ended
	}
	buf := make([]byte, 32768)
	n, err := p.output.Read(buf)
	if n == 0 {
		d.CloseShell(id)
		if err == io.EOF {
			return "", nil
		}
		var exit *ssh.ExitError
		if errors.As(err, &exit) {
			return "", errors.New(exit.Error())
		}
		return "", ended
	}
	return base64.StdEncoding.EncodeToString(buf[:n]), nil
}
func (d *Desktop) ShellWrite(id int, data string) error {
	p := d.shells.get(id)
	if p == nil {
		return ended
	}
	if len(data) > 1<<20 {
		return errors.New("ข้อความยาวเกินไป")
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return err
	}
	p.conn.netConn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	defer p.conn.netConn.SetWriteDeadline(time.Time{})
	_, err = p.stdin.Write(b)
	return err
}
func dimensions(cols, rows int) bool { return cols >= 2 && rows >= 1 && cols <= 1000 && rows <= 500 }
func (d *Desktop) ResizeShell(id, cols, rows int) error {
	p := d.shells.get(id)
	if p == nil || !dimensions(cols, rows) {
		return ended
	}
	return p.s.WindowChange(rows, cols)
}
func (d *Desktop) CloseShell(id int) {
	t := &d.shells
	t.mu.Lock()
	defer t.mu.Unlock()
	if p := t.items[id]; p != nil {
		delete(t.items, id)
		p.close()
	}
}

// SaveTerminalText writes a tab's text to a file the user picks. The page
// supplies the text and a label; the path comes only from the dialog.
func (d *Desktop) SaveTerminalText(label, text string) (bool, error) {
	if len(text) > 64<<20 {
		return false, errors.New("ข้อความยาวเกินไป")
	}
	d.mu.Lock()
	host := d.profile.Target.Host
	d.mu.Unlock()
	file, err := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{
		Title:           "บันทึกข้อความใน Terminal",
		DefaultFilename: textName(host, label, time.Now()),
		Filters:         []runtime.FileFilter{{DisplayName: "ข้อความ (*.txt)", Pattern: "*.txt"}},
	})
	if err != nil || file == "" {
		return false, err
	}
	// Terminal output often holds secrets: keep a new file private.
	return true, os.WriteFile(file, []byte(text), 0o600)
}

// textName builds a portable default filename such as
// web1.example.org-Shell-3-20261218-204500.txt.
func textName(host, label string, at time.Time) string {
	keep := func(s string) string {
		return strings.Map(func(r rune) rune {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
				return r
			case r == ' ':
				return '-'
			}
			return -1
		}, s)
	}
	var parts []string
	for _, part := range []string{keep(host), keep(label), at.Format("20060102-150405")} {
		if part = strings.Trim(part, ".-"); part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "-") + ".txt"
}
