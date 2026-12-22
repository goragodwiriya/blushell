package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
)

// Files and the editor work as root by running the server's own
// sftp-server through sudo on the file session's connection, as WinSCP's
// sudo mode does. Every check of the editor and of the file actions then
// holds as root, and sftp-server logs each change to syslog.

const (
	sudoPrompt = "[blu-sudo]"
	sudoReady  = "BLU-SUDO-READY"
)

// rootScript runs as root. It starts sftp-server from where distributions
// install it, after a line that tells the app sudo let it through. One
// line: the login shell may be csh, which refuses newlines in quotes.
const rootScript = `for p in /usr/lib/openssh/sftp-server /usr/libexec/openssh/sftp-server /usr/lib/ssh/sftp-server /usr/libexec/ssh/sftp-server /usr/libexec/sftp-server /usr/lib/sftp-server "$(command -v sftp-server 2>/dev/null)"; do if [ -n "$p" ] && [ -x "$p" ]; then printf '` + sudoReady + `\n'; exec "$p" -l INFO; fi; done; echo 'sftp-server not found' >&2; exit 127`

// sudoProgram is replaced in tests by a stand-in that behaves like sudo.
var sudoProgram = "sudo"

func rootCommand() string {
	// env sets the locale for any login shell; C keeps sudo's messages,
	// which the app reads, in English.
	return "env LC_ALL=C " + sudoProgram + " -S -p " + quote(sudoPrompt) + " -- sh -c " + quote(rootScript)
}

var (
	errNeedRoot  = errors.New("บัญชี SSH นี้ไม่มีสิทธิ์ทำรายการนี้ · ใช้ sudo เพื่อทำด้วยสิทธิ์ root")
	errRootStill = errors.New("ไม่มีสิทธิ์แม้ใช้ sudo · ไฟล์อาจถูกล็อก (chattr +i) หรือระบบไฟล์เมานต์แบบอ่านอย่างเดียว")
)

// permission turns SFTP's permission denied into a message that says
// whether sudo would help.
func permission(err error, sudo bool) error {
	var status *sftp.StatusError
	denied := errors.Is(err, os.ErrPermission) || errors.Is(err, sftp.ErrSSHFxPermissionDenied) ||
		errors.As(err, &status) && status.FxCode() == sftp.ErrSSHFxPermissionDenied
	switch {
	case !denied:
		return err
	case sudo:
		return errRootStill
	}
	return errNeedRoot
}

// sudoWait bounds each wait for sudo: for its first word, and after a
// password, for its answer, which PAM delays by a few seconds when wrong.
var sudoWait = 20 * time.Second

// openRoot starts sftp-server as root on c. ask gets the sudo password
// when sudo wants one; again is true after a wrong one.
func openRoot(c *transport, ask func(again bool) (string, error)) (*sftp.Client, error) {
	s, err := c.NewSession()
	if err != nil {
		return nil, errors.New("เปิด SSH session สำหรับ sudo ไม่สำเร็จ")
	}
	stdin, err := s.StdinPipe()
	if err != nil {
		s.Close()
		return nil, err
	}
	stdout, err := s.StdoutPipe()
	if err != nil {
		s.Close()
		return nil, err
	}
	stderr, err := s.StderrPipe()
	if err != nil {
		s.Close()
		return nil, err
	}
	if err := s.Start(rootCommand()); err != nil {
		s.Close()
		return nil, errors.New("เซิร์ฟเวอร์ไม่อนุญาตให้เรียกคำสั่ง")
	}
	out := bufio.NewReader(stdout)
	if err := sudoHandshake(stdin, out, stderr, ask); err != nil {
		s.Close()
		return nil, err
	}
	// sudo let it through; sftp-server's greeting should follow at once.
	c.netConn.SetDeadline(time.Now().Add(15 * time.Second))
	client, err := sftp.NewClientPipe(out, stdin, sftp.UseConcurrentWrites(true))
	if err != nil {
		s.Close()
		return nil, errors.New("เปิด SFTP ด้วย sudo ไม่สำเร็จ")
	}
	c.netConn.SetDeadline(time.Time{})
	go func() {
		client.Wait()
		s.Close()
	}()
	return client, nil
}

// sudoHandshake answers sudo's password prompts until the script reports
// that sftp-server starts. It never sends a password unless sudo asked
// for one: with NOPASSWD, standard input already belongs to sftp-server.
func sudoHandshake(stdin io.Writer, out *bufio.Reader, stderr io.Reader, ask func(again bool) (string, error)) error {
	ready := make(chan error, 1)
	go func() {
		// A login shell's rc files may print before the script runs.
		for read := 0; read < 64*1024; {
			line, err := out.ReadString('\n')
			read += len(line)
			if strings.TrimRight(line, "\r\n") == sudoReady {
				ready <- nil
				return
			}
			if err != nil {
				ready <- io.EOF
				return
			}
		}
		ready <- errors.New("ข้อความก่อนเริ่ม sftp-server ยาวเกินไป")
	}()
	words := &sudoWords{prompts: make(chan struct{}, 4), done: make(chan struct{})}
	go words.read(stderr)
	asked := 0
	timer := time.NewTimer(sudoWait)
	defer timer.Stop()
	for {
		select {
		case err := <-ready:
			if err == nil {
				return nil
			}
			// The session ended: wait for sudo's last words, then explain.
			select {
			case <-words.done:
			case <-time.After(2 * time.Second):
			}
			return sudoFailure(words.text(), asked)
		case <-words.prompts:
			timer.Stop()
			password, err := ask(asked > 0)
			if err != nil {
				if errors.Is(err, errDeclined) {
					return errors.New("ยกเลิกการใช้ sudo แล้ว")
				}
				return err
			}
			asked++
			if _, err := io.WriteString(stdin, password+"\n"); err != nil {
				return errors.New("ส่งรหัสผ่านให้ sudo ไม่สำเร็จ")
			}
			timer.Reset(sudoWait)
		case <-timer.C:
			return errors.New("sudo ไม่ตอบกลับภายในเวลาที่กำหนด")
		}
	}
}

// sudoWords reads sudo's standard error: its prompts, which it writes
// without a newline, and its messages, kept for the error. After
// sftp-server starts it keeps reading, so its log lines never block.
type sudoWords struct {
	mu      sync.Mutex
	kept    bytes.Buffer
	prompts chan struct{}
	done    chan struct{}
}

func (w *sudoWords) read(r io.Reader) {
	defer close(w.done)
	buf := make([]byte, 4096)
	var tail []byte
	for {
		n, err := r.Read(buf)
		if n > 0 {
			chunk := append(tail, buf[:n]...)
			for {
				i := bytes.Index(chunk, []byte(sudoPrompt))
				if i < 0 {
					break
				}
				w.keep(chunk[:i])
				chunk = chunk[i+len(sudoPrompt):]
				select {
				case w.prompts <- struct{}{}:
				default:
				}
			}
			// Hold back what could be the start of a prompt split between reads.
			cut := max(0, len(chunk)-len(sudoPrompt)+1)
			w.keep(chunk[:cut])
			tail = append([]byte(nil), chunk[cut:]...)
		}
		if err != nil {
			w.keep(tail)
			return
		}
	}
}

func (w *sudoWords) keep(b []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if room := 4096 - w.kept.Len(); room > 0 {
		w.kept.Write(b[:min(len(b), room)])
	}
}

func (w *sudoWords) text() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.kept.String()
}

// sudoFailure explains why sudo ended before sftp-server started.
func sudoFailure(message string, asked int) error {
	m := strings.ToLower(message)
	switch {
	case strings.Contains(m, "incorrect password") || asked > 0 && strings.Contains(m, "sorry, try again"):
		return errors.New("รหัสผ่าน sudo ไม่ถูกต้อง")
	case strings.Contains(m, "not in the sudoers") || strings.Contains(m, "is not allowed to") || strings.Contains(m, "may not run sudo"):
		return errors.New("บัญชีนี้ไม่ได้รับอนุญาตให้ใช้ sudo บนเครื่องนี้")
	case strings.Contains(m, "must have a tty") || strings.Contains(m, "requiretty"):
		return errors.New("sudo บนเครื่องนี้บังคับให้ใช้ tty (requiretty) จึงเปิดไฟล์ด้วย sudo ไม่ได้")
	case strings.Contains(m, "sftp-server not found"):
		return errors.New("ไม่พบ sftp-server บนเครื่องนี้ จึงเปิดไฟล์ด้วย sudo ไม่ได้")
	case strings.Contains(m, "sudo: not found") || strings.Contains(m, "sudo: command not found") || strings.Contains(m, "no such file"):
		return errors.New("เครื่องนี้ไม่มีคำสั่ง sudo")
	}
	if line := firstLine(strings.ReplaceAll(message, sudoPrompt, "")); line != "" {
		return errors.New("เปิดไฟล์ด้วย sudo ไม่ได้: " + line)
	}
	return errors.New("เปิดไฟล์ด้วย sudo ไม่ได้")
}
