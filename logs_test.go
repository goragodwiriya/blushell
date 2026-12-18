package main

import (
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogQueries(t *testing.T) {
	logRoot = "/var/log"
	for _, good := range []LogQuery{
		{Source: "journal"},
		{Source: "journal", Unit: "nginx.service", Priority: "err", Since: "1h"},
		{Source: "journal", Unit: "systemd-logind.service", Cursor: "s=ab;i=1f;b=cd;m=82;t=66;x=4d"},
		{Source: "kernel", Unit: "ignored'unit", Since: "boot"},
		{Source: "file", Path: "/var/log/nginx/error.log"},
		{Source: "file", Path: "/var/log/syslog.2.gz", Offset: 10, Inode: "123"},
	} {
		if _, err := logScript(good); err != nil {
			t.Fatal(good, err)
		}
	}
	for _, bad := range []LogQuery{
		{Source: "shell"},
		{Source: "journal", Unit: "nginx; reboot"},
		{Source: "journal", Unit: "nginx"},
		{Source: "journal", Priority: "loud"},
		{Source: "journal", Since: "-1h; id"},
		{Source: "journal", Cursor: "s=1'$(id)"},
		{Source: "file", Path: "/etc/shadow"},
		{Source: "file", Path: "/var/log/../shadow"},
		{Source: "file", Path: "/var/log/a b.log"},
		{Source: "file", Path: "/var/log/$(id).log"},
		{Source: "file", Path: "/var/log/a/b/c/d/e.log"},
		{Source: "file", Path: "/var/log/x.log", Inode: "1;id"},
		{Source: "file", Path: "/var/log/x.log", Offset: -1},
	} {
		if _, err := logScript(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	q, _ := LogQuery{Source: "journal", Lines: 99999}.check()
	if q.Lines != logMaxLines {
		t.Fatal("line cap", q.Lines)
	}
	script, _ := logScript(LogQuery{Source: "journal", Unit: "a@b.service", Priority: "warning", Since: "24h", Lines: 10})
	if !strings.Contains(script, "-n 10 --since=-24h -p warning -u 'a@b.service'") {
		t.Fatal(script)
	}
	script, _ = logScript(LogQuery{Source: "journal", Since: "24h", Cursor: "s=1;i=2"})
	if strings.Contains(script, "--since") || strings.Contains(script, "TAIL") || !strings.Contains(script, "--after-cursor='s=1;i=2'") {
		t.Fatal("follow must resume from the cursor only", script)
	}
}

func TestJournalParse(t *testing.T) {
	data := "BLULOG JOURNAL\nBLULOG DATA\n" +
		`{"__CURSOR":"s=1;i=1","__REALTIME_TIMESTAMP":"1797589195722453","PRIORITY":"3","SYSLOG_IDENTIFIER":"nginx","_PID":"12","MESSAGE":"bind() failed \u001b[31mred\u001b[0m"}` + "\n" +
		`{"__CURSOR":"s=1;i=2","__REALTIME_TIMESTAMP":"1797589195722999","_COMM":"kernel","MESSAGE":[104,105,255]}` + "\n" +
		"-- No entries --\n" +
		`{"__CURSOR":"bad'cursor","MESSAGE":"skipped"}` + "\n"
	empty, err := parseLog([]byte("BLULOG JOURNAL\nBLULOG TAIL s=9;i=9\nBLULOG DATA\n"), LogQuery{Source: "journal", Lines: 10})
	if err != nil || empty.Cursor != "s=9;i=9" || len(empty.Entries) != 0 {
		t.Fatal("tail cursor", empty, err)
	}
	r, err := parseLog([]byte(strings.Replace(data, "DATA", "TAIL bad'x\nBLULOG DATA", 1)), LogQuery{Source: "journal", Lines: 10})
	if err != nil || len(r.Entries) != 2 || r.Cursor != "s=1;i=2" || r.Partial {
		t.Fatal(r, err)
	}
	if e := r.Entries[0]; e.Level != 3 || e.Source != "nginx[12]" || e.Text != "bind() failed red" || e.Time != 1797589195722453 {
		t.Fatal(e)
	}
	if e := r.Entries[1]; e.Level != -1 || e.Source != "kernel" || e.Text != "hi\uFFFD" {
		t.Fatal(e)
	}
	if _, err := parseLog([]byte("BLULOG NOJOURNAL\n"), LogQuery{Source: "journal"}); err == nil {
		t.Fatal("missing journalctl")
	}
	if _, err := parseLog([]byte("garbage"), LogQuery{Source: "journal"}); err == nil {
		t.Fatal("accepted output without data marker")
	}
}

func TestLogText(t *testing.T) {
	if got := cleanLine("a\tb\x00\x07c\x1b]0;title\x07d\r"); got != "a\tbcd" {
		t.Fatalf("%q", got)
	}
	long := cleanLine(strings.Repeat("ก", logLineBytes))
	if !strings.HasSuffix(long, " …") || len(long) > logLineBytes+8 || strings.ContainsRune(long, '\uFFFD') {
		t.Fatal("long line")
	}
	for text, level := range map[string]int{
		"2026/12/18 [error] 12#12: open() failed": 3, "PHP Warning: x": 4, "[notice] reload": 5,
		"DEBUG start": 7, "GET / HTTP/1.1 200": -1, "terror": -1,
	} {
		if guessLevel(text) != level {
			t.Fatal(text, guessLevel(text))
		}
	}
	list := parseLogFiles([]byte("10 1700000000 1 /var/log/syslog\n5 1 0 /var/log/a b\n7 1 0 /var/log/auth.log\nx 1 1 /var/log/y\n3 1 1 /etc/passwd\n"))
	if len(list) != 2 || list[0].Path != "/var/log/auth.log" || list[0].Readable || !list[1].Readable || list[1].Size != 10 {
		t.Fatal(list)
	}
}

func runFileScript(t *testing.T, q LogQuery) LogResult {
	t.Helper()
	script, err := logScript(q)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	q, _ = q.check()
	r, err := parseLog(out, q)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func texts(r LogResult) string {
	var out []string
	for _, e := range r.Entries {
		out = append(out, e.Text)
	}
	return strings.Join(out, "|")
}

func TestFileFollow(t *testing.T) {
	logRoot = t.TempDir()
	defer func() { logRoot = "/var/log" }()
	name := filepath.Join(logRoot, "app.log")
	write := func(text string, flag int) {
		f, err := os.OpenFile(name, flag|os.O_WRONLY|os.O_CREATE, 0600)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(text)
		f.Close()
	}
	write("one\ntwo error\nthree\npart", os.O_TRUNC)
	r := runFileScript(t, LogQuery{Source: "file", Path: name, Lines: 2})
	if texts(r) != "two error|three" || r.Pending != "part" || r.Offset != 20 || r.Inode == "" || !r.Partial || r.Entries[0].Level != 3 {
		t.Fatal(texts(r), r)
	}
	write("ial\nfour\n", os.O_APPEND)
	r = runFileScript(t, LogQuery{Source: "file", Path: name, Lines: 2, Offset: r.Offset, Inode: r.Inode})
	if texts(r) != "partial|four" || r.Pending != "" || r.Rotated || r.Partial {
		t.Fatal("follow", texts(r), r)
	}
	again := runFileScript(t, LogQuery{Source: "file", Path: name, Offset: r.Offset, Inode: r.Inode})
	if len(again.Entries) != 0 || again.Offset != r.Offset {
		t.Fatal("idle follow", again)
	}
	os.Rename(name, name+".1")
	write("fresh\n", os.O_TRUNC)
	r = runFileScript(t, LogQuery{Source: "file", Path: name, Offset: r.Offset, Inode: r.Inode})
	if !r.Rotated || texts(r) != "fresh" || r.Offset != 6 {
		t.Fatal("rotation", texts(r), r)
	}
	write("x\n", os.O_TRUNC)
	r = runFileScript(t, LogQuery{Source: "file", Path: name, Offset: r.Offset, Inode: r.Inode})
	if !r.Rotated || texts(r) != "x" {
		t.Fatal("truncation", r)
	}
	big := strings.Repeat("0123456789abcde\n", logByteLimit/16+100)
	write(big+"tail\n", os.O_TRUNC)
	r = runFileScript(t, LogQuery{Source: "file", Path: name, Lines: logMaxLines})
	if !r.Partial || len(r.Entries) != logMaxLines || r.Entries[len(r.Entries)-1].Text != "tail" || r.Offset != int64(len(big)+5) {
		t.Fatal("skip", len(r.Entries), r.Offset)
	}
	gz, _ := os.Create(name + ".2.gz")
	w := gzip.NewWriter(gz)
	w.Write([]byte("old one\nold two\n"))
	w.Close()
	gz.Close()
	r = runFileScript(t, LogQuery{Source: "file", Path: name + ".2.gz", Lines: 1})
	if texts(r) != "old two" || !r.Ended || r.Inode != "" {
		t.Fatal("gzip", r)
	}
	os.Symlink(name, name+".link")
	if _, err := parseLog([]byte("BLULOG MISSING\n"), LogQuery{Source: "file"}); err == nil {
		t.Fatal("missing")
	}
	script, _ := logScript(LogQuery{Source: "file", Path: name + ".link"})
	out, _ := exec.Command("sh", "-c", script).Output()
	if !strings.Contains(string(out), "BLULOG MISSING") {
		t.Fatal("followed a symlink", string(out))
	}
}

func testRemoteLogs(t *testing.T, d *Desktop) {
	logRoot = t.TempDir()
	defer func() { logRoot = "/var/log" }()
	name := filepath.Join(logRoot, "nginx", "error.log")
	os.Mkdir(filepath.Dir(name), 0700)
	os.WriteFile(name, []byte("first\nsecond [error]\n"), 0600)
	os.WriteFile(filepath.Join(logRoot, "wtmp"), nil, 0600)
	files, err := d.LogFiles(false)
	if err != nil || len(files) != 1 || files[0].Path != name || !files[0].Readable || files[0].Size != 21 {
		t.Fatal(files, err)
	}
	r, err := d.ReadLog(LogQuery{Source: "file", Path: name, Lines: 50})
	if err != nil || texts(r) != "first|second [error]" || r.Entries[1].Level != 3 {
		t.Fatal(r, err)
	}
	conn := d.logs.conn.Load()
	f, _ := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("third\n")
	f.Close()
	r, err = d.ReadLog(LogQuery{Source: "file", Path: name, Offset: r.Offset, Inode: r.Inode})
	if err != nil || texts(r) != "third" || d.logs.conn.Load() != conn {
		t.Fatal("remote follow", r, err)
	}
	if _, err := d.ReadLog(LogQuery{Source: "file", Path: filepath.Join(logRoot, "none.log")}); err == nil {
		t.Fatal("missing file")
	}
	if _, err := exec.LookPath("journalctl"); err == nil {
		r, err := d.ReadLog(LogQuery{Source: "journal", Lines: 5, Since: "7d"})
		if err != nil || len(r.Entries) > 5 {
			t.Fatal("journal", err)
		}
	}
	d.mu.Lock()
	d.reset()
	d.mu.Unlock()
	if d.logs.conn.Load() != nil {
		t.Fatal("log transport survived reset")
	}
	if _, err := d.ReadLog(LogQuery{Source: "file", Path: name}); err == nil {
		t.Fatal("read after reset")
	}
}

func TestSaveLog(t *testing.T) {
	name := filepath.Join(t.TempDir(), "out.log")
	if err := writeNew(name, "a\nb\n"); err != nil {
		t.Fatal(err)
	}
	if err := writeNew(name, "x"); err == nil {
		t.Fatal("overwrote an existing file")
	}
	if b, _ := os.ReadFile(name); string(b) != "a\nb\n" {
		t.Fatal(string(b))
	}
}
