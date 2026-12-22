package main

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

// fakeSudo plays sudo's side of the handshake over pipes: script gets the
// password lines sent and writes what sudo would.
func fakeSudo(t *testing.T, script func(stdin *bufio.Reader, stdout, stderr io.Writer), ask func(bool) (string, error)) error {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	errR, errW := io.Pipe()
	go func() {
		script(bufio.NewReader(inR), outW, errW)
		errW.Close()
		outW.Close()
	}()
	defer inW.Close()
	return sudoHandshake(inW, bufio.NewReader(outR), errR, ask)
}

func TestSudoHandshake(t *testing.T) {
	never := func(bool) (string, error) { t.Error("asked for a password"); return "", errDeclined }
	// NOPASSWD: sudo says nothing; a login shell's chatter comes first.
	err := fakeSudo(t, func(_ *bufio.Reader, out, _ io.Writer) {
		io.WriteString(out, "Welcome\n"+sudoReady+"\n")
	}, never)
	if err != nil {
		t.Fatal("nopasswd", err)
	}
	// A wrong password, then the right one; the prompt arrives in pieces.
	var asked []bool
	err = fakeSudo(t, func(in *bufio.Reader, out, errs io.Writer) {
		io.WriteString(errs, "We trust you have received the usual lecture.\n[blu-")
		time.Sleep(10 * time.Millisecond)
		io.WriteString(errs, "sudo]")
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			if line == "s3cret\n" {
				io.WriteString(out, sudoReady+"\n")
				return
			}
			io.WriteString(errs, "Sorry, try again.\n"+sudoPrompt)
		}
	}, func(again bool) (string, error) {
		asked = append(asked, again)
		if again {
			return "s3cret", nil
		}
		return "wrong", nil
	})
	if err != nil || len(asked) != 2 || asked[0] || !asked[1] {
		t.Fatal("password", err, asked)
	}
	// Declining, and sudo's refusals, end the handshake with a reason.
	prompt := func(_ *bufio.Reader, _, errs io.Writer) {
		io.WriteString(errs, sudoPrompt)
		time.Sleep(time.Second)
	}
	if err := fakeSudo(t, prompt, func(bool) (string, error) { return "", errDeclined }); err == nil || err.Error() != "ยกเลิกการใช้ sudo แล้ว" {
		t.Fatal("decline", err)
	}
	for _, c := range []struct{ said, want string }{
		{"sudo: 3 incorrect password attempts\n", "รหัสผ่าน sudo ไม่ถูกต้อง"},
		{"test is not in the sudoers file.\n", "บัญชีนี้ไม่ได้รับอนุญาตให้ใช้ sudo บนเครื่องนี้"},
		{"sudo: sorry, you must have a tty to run sudo\n", "sudo บนเครื่องนี้บังคับให้ใช้ tty (requiretty) จึงเปิดไฟล์ด้วย sudo ไม่ได้"},
		{"sftp-server not found\n", "ไม่พบ sftp-server บนเครื่องนี้ จึงเปิดไฟล์ด้วย sudo ไม่ได้"},
		{"sh: 1: sudo: not found\n", "เครื่องนี้ไม่มีคำสั่ง sudo"},
		{"something else\nmore\n", "เปิดไฟล์ด้วย sudo ไม่ได้: something else"},
	} {
		err := fakeSudo(t, func(_ *bufio.Reader, _, errs io.Writer) { io.WriteString(errs, c.said) }, never)
		if err == nil || err.Error() != c.want {
			t.Error(c.said, err)
		}
	}
	old := sudoWait
	sudoWait = 50 * time.Millisecond
	defer func() { sudoWait = old }()
	if err := fakeSudo(t, func(*bufio.Reader, io.Writer, io.Writer) { time.Sleep(time.Second) }, never); err == nil || !strings.Contains(err.Error(), "ไม่ตอบกลับ") {
		t.Fatal("silent sudo", err)
	}
}

func TestPermissionMessage(t *testing.T) {
	denied := &sftp.StatusError{Code: uint32(sftp.ErrSSHFxPermissionDenied)}
	for _, err := range []error{os.ErrPermission, denied} {
		if permission(err, false) != errNeedRoot || permission(err, true) != errRootStill {
			t.Error(err)
		}
	}
	if err := permission(os.ErrNotExist, false); err != os.ErrNotExist {
		t.Error(err)
	}
}

// sudoStandIn behaves like sudo -S -p PROMPT -- command for the test
// account: it asks for the password s3cret on standard error unless
// nopasswd exists beside it, and refuses everyone when denied exists.
const sudoStandIn = `#!/bin/sh
prompt=
while [ $# -gt 0 ]; do
  case $1 in
    -S) shift;;
    -p) prompt=$2; shift 2;;
    --) shift; break;;
    *) break;;
  esac
done
here=$(dirname "$0")
if [ -e "$here/denied" ]; then echo "$(id -un) is not in the sudoers file." >&2; exit 1; fi
if [ ! -e "$here/nopasswd" ]; then
  tries=0
  while :; do
    printf '%s' "$prompt" >&2
    IFS= read -r pw || { echo "sudo: no password was provided" >&2; exit 1; }
    [ "$pw" = s3cret ] && break
    tries=$((tries+1))
    if [ $tries -ge 3 ]; then echo "sudo: 3 incorrect password attempts" >&2; exit 1; fi
    echo "Sorry, try again." >&2
  done
fi
exec "$@"
`

// testSharedFolder saves and changes files with sudo in a folder other
// accounts can write to.
func testSharedFolder(t *testing.T, d *Desktop) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "index.html")
	os.WriteFile(name, []byte("old\n"), 0o640)
	doc, err := d.OpenEditor(name, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.SaveEditor(name, doc.Revision, "new\n", true); err != nil {
		t.Fatal("shared save", err)
	}
	if st, err := os.Stat(name); err != nil || st.Mode().Perm() != 0o640 {
		t.Fatal(st, err)
	}
	for _, a := range [][3]string{{"chmod", name, "644"}, {"rename", name, "home.html"}, {"mkdir", filepath.Join(dir, "img"), ""},
		{"chmod", filepath.Join(dir, "img"), "700"}, {"remove", filepath.Join(dir, "img"), ""}} {
		if err := d.FileAction(a[0], a[1], a[2], true); err != nil {
			t.Fatal(a, err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(dir, "home.html"))
	st, _ := os.Stat(filepath.Join(dir, "home.html"))
	list, _ := os.ReadDir(dir)
	if string(b) != "new\n" || st.Mode().Perm() != 0o644 || len(list) != 1 {
		t.Fatal(string(b), st.Mode(), len(list))
	}
}

// testRemoteSudo runs the file session's sudo mode against OpenSSH with
// the stand-in, which starts the real sftp-server as the test account.
func testRemoteSudo(t *testing.T, d *Desktop) {
	// The stand-in's root is this account.
	saved := privateOwner
	privateOwner = uint32(os.Getuid())
	defer func() { privateOwner = saved }()
	dir := t.TempDir()
	program := filepath.Join(dir, "sudo")
	if err := os.WriteFile(program, []byte(sudoStandIn), 0o755); err != nil {
		t.Fatal(err)
	}
	defer func(saved string) { sudoProgram = saved }(sudoProgram)
	sudoProgram = program
	var rounds []Prompt
	answers := []string{"wrong", "s3cret"}
	d.prompts.attach(func(name string, data any) {
		if p, ok := data.(Prompt); ok && name == "blu:prompt" && len(p.Questions) > 0 {
			rounds = append(rounds, p)
			answer := answers[0]
			answers = answers[1:]
			go d.Answer(p.ID, []string{answer}, true)
		}
	})
	defer d.prompts.attach(nil)
	work := t.TempDir()
	locked := filepath.Join(work, "locked.conf")
	os.WriteFile(locked, []byte("x"), 0o000)
	// Without permission the account is told sudo may help.
	if _, err := d.OpenEditor(locked, false); err != errNeedRoot {
		t.Fatal("need root", err)
	}
	// sudo asks for the password, again after a wrong one, and opens SFTP.
	folder, err := d.Files(work, true)
	if err != nil || len(folder.Entries) != 1 || len(rounds) != 2 || !rounds[0].Sudo || rounds[0].Instruction != "" || rounds[1].Instruction == "" {
		t.Fatal("sudo listing", err, rounds)
	}
	// The stand-in is not root: still denied, with the reason for root.
	if _, err := d.OpenEditor(locked, true); err != errRootStill {
		t.Fatal("still denied", err)
	}
	// The editor saves through the root session; the password is not asked again.
	name := filepath.Join(work, "site.conf")
	os.WriteFile(name, []byte("old\n"), 0o640)
	doc, err := d.OpenEditor(name, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.SaveEditor(name, doc.Revision, "new\n", true); err != nil {
		t.Fatal("sudo save", err)
	}
	if b, _ := os.ReadFile(name); string(b) != "new\n" || len(rounds) != 2 {
		t.Fatal("saved", string(b), len(rounds))
	}
	if err := d.FileAction("rename", name, "renamed.conf", true); err != nil {
		t.Fatal(err)
	}
	testSharedFolder(t, d)
	// Home stays the account's home under sudo.
	home, err := d.Files("", true)
	if err != nil || home.Path != os.Getenv("HOME") {
		t.Fatal("home", home.Path, err)
	}
	// Turning sudo off ends the root session; turning it on asks again.
	if _, err := d.Files(work, false); err != nil || d.files.root != nil {
		t.Fatal("sudo off", err)
	}
	os.WriteFile(filepath.Join(dir, "nopasswd"), nil, 0o600)
	if _, err := d.Files(work, true); err != nil || len(rounds) != 2 {
		t.Fatal("nopasswd", err, len(rounds))
	}
	d.Files(work, false)
	os.WriteFile(filepath.Join(dir, "denied"), nil, 0o600)
	if _, err := d.Files(work, true); err == nil || err.Error() != "บัญชีนี้ไม่ได้รับอนุญาตให้ใช้ sudo บนเครื่องนี้" {
		t.Fatal("denied", err)
	}
	os.Remove(filepath.Join(dir, "denied"))
	os.Remove(filepath.Join(dir, "nopasswd"))
	answers = []string{"wrong", "wrong", "wrong"}
	if _, err := d.Files(work, true); err == nil || err.Error() != "รหัสผ่าน sudo ไม่ถูกต้อง" {
		t.Fatal("wrong password", err)
	}
	// The account's own session keeps working after sudo failed.
	if _, err := d.Files(work, false); err != nil {
		t.Fatal(err)
	}
}
