package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// The log viewer only reads. Every command is assembled here from validated
// fields; remote text is parsed as data and never becomes part of a command.
var logRoot = "/var/log"

// BluHost keeps each website's logs inside the owner's home, never in /var/log:
// <home>/logs/<domain>/ in the cPanel layout, <home>/domains/<domain>/logs/ in
// the phpcp layout, and one PHP-FPM log per account and version in <home>/logs.
var panelDB = "/var/lib/phpcp/panel.db"

const (
	logMaxLines  = 5000
	logByteLimit = 2 << 20
	logLineBytes = 4096
	logFileLimit = 400
)

type LogQuery struct {
	Source, Unit, Priority, Since, Path, Cursor, Inode string
	Lines                                              int
	Offset                                             int64
	Sudo                                               bool
}

type LogEntry struct {
	Time   int64 // Unix microseconds. Zero for text files.
	Level  int   // Syslog priority 0–7, or -1 when unknown.
	Source string
	Text   string
}

type LogResult struct {
	Entries                         []LogEntry
	Cursor, Inode, Warning, Pending string
	Offset                          int64
	Rotated, Partial, Ended         bool
}

type LogFile struct {
	Path           string
	Size, Modified int64
	Readable       bool
}

// One transport for all log reads. Reads are serialized, but they never hold
// the workspace mutex during network I/O, so the dashboard keeps ticking and
// disconnecting closes the transport at once.
type logSession struct {
	mu   sync.Mutex
	conn atomic.Pointer[transport]
}

func (l *logSession) drop() {
	if c := l.conn.Swap(nil); c != nil {
		c.Close()
	}
}

var (
	logPriorities = map[string]bool{"emerg": true, "alert": true, "crit": true, "err": true, "warning": true, "notice": true, "info": true, "debug": true}
	logSince      = map[string]string{"": "", "15m": "-15min", "1h": "-1h", "6h": "-6h", "24h": "-24h", "7d": "-7d", "boot": "boot"}
	logUnit       = regexp.MustCompile(`^[A-Za-z0-9_@][A-Za-z0-9_.:@-]{0,250}\.(service|socket|timer|mount|scope|path|target)$`)
	logCursor     = regexp.MustCompile(`^[A-Za-z0-9=;_-]{1,512}$`)
	logSegment    = regexp.MustCompile(`^[A-Za-z0-9_@+-][A-Za-z0-9._@+-]{0,127}$`)
	logInode      = regexp.MustCompile(`^[0-9]{1,20}$`)
	siteLogPath   = regexp.MustCompile(`^(/[A-Za-z0-9_][A-Za-z0-9._-]{0,127}){1,6}/(logs/[a-z0-9][a-z0-9.-]{0,252}/(access|error)\.log|domains/[a-z0-9][a-z0-9.-]{0,252}/logs/(access|error)\.log|logs/php-[0-9]{1,2}\.[0-9]{1,2}-(error|slow)\.log)(\.[0-9]{1,3}(\.gz)?)?$`)
	ansiCodes     = regexp.MustCompile(`\x1b(\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)?|[@-Z\\-_])`)
	errorWords    = regexp.MustCompile(`(?i)\b(emerg|emergency|alert|crit|critical|fatal|panic|err|error|errors|failed|failure|denied|refused)\b|\[(error|crit|alert|emerg)\]`)
	warnWords     = regexp.MustCompile(`(?i)\b(warn|warning|warnings|deprecated|timeout|timed out)\b|\[warn\]`)
	noticeWords   = regexp.MustCompile(`(?i)\b(notice)\b|\[notice\]`)
	debugWords    = regexp.MustCompile(`(?i)\b(debug|trace)\b|\[debug\]`)
)

// validLogPath accepts real paths below logRoot, up to four levels deep, and
// the per-website and per-account log names that BluHost writes in a home.
func validLogPath(name string) bool {
	if path.Clean(name) != name || strings.Contains(name, "/../") {
		return false
	}
	if siteLogPath.MatchString(name) {
		return true
	}
	rest, ok := strings.CutPrefix(name, logRoot+"/")
	if !ok {
		return false
	}
	parts := strings.Split(rest, "/")
	if len(parts) > 4 {
		return false
	}
	for _, part := range parts {
		if !logSegment.MatchString(part) || part == ".." {
			return false
		}
	}
	return true
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }

func (q LogQuery) check() (LogQuery, error) {
	bad := errors.New("ตัวเลือกการอ่าน Log ไม่ถูกต้อง")
	if q.Lines <= 0 {
		q.Lines = 500
	}
	if q.Lines > logMaxLines {
		q.Lines = logMaxLines
	}
	switch q.Source {
	case "journal", "kernel":
		if (q.Priority != "" && !logPriorities[q.Priority]) || (q.Cursor != "" && !logCursor.MatchString(q.Cursor)) {
			return q, bad
		}
		if _, ok := logSince[q.Since]; !ok {
			return q, bad
		}
		if q.Source == "kernel" {
			q.Unit = ""
		} else if q.Unit != "" && !logUnit.MatchString(q.Unit) {
			return q, errors.New("ชื่อ Unit ต้องลงท้ายด้วย .service, .socket, .timer หรือชนิดที่ systemd รองรับ")
		}
	case "file":
		if !validLogPath(q.Path) {
			return q, errors.New("เลือกไฟล์ภายใต้ " + logRoot + " หรือ Log เว็บของ BluHost เท่านั้น")
		}
		if q.Offset < 0 || (q.Inode != "" && !logInode.MatchString(q.Inode)) {
			return q, bad
		}
	default:
		return q, bad
	}
	return q, nil
}

func journalScript(q LogQuery) string {
	args := []string{"--no-pager", "-o", "json", "-n", strconv.Itoa(q.Lines)}
	if q.Cursor != "" {
		args = append(args, "--after-cursor="+quote(q.Cursor))
	} else if since := logSince[q.Since]; since == "boot" {
		args = append(args, "-b")
	} else if since != "" {
		args = append(args, "--since="+since)
	}
	if q.Source == "kernel" {
		args = append(args, "-k")
	}
	if q.Priority != "" {
		args = append(args, "-p", q.Priority)
	}
	if q.Unit != "" {
		args = append(args, "-u", quote(q.Unit))
	}
	// Without a cursor, record the end of the whole journal before reading,
	// so following an empty selection neither repeats nor skips entries.
	tail := ""
	if q.Cursor == "" {
		tail = "echo \"BLULOG TAIL $(journalctl --no-pager -q -n 0 --show-cursor 2>/dev/null | sed -n 's/^-- cursor: //p')\"\n"
	}
	return `command -v journalctl >/dev/null 2>&1 || { echo 'BLULOG NOJOURNAL'; exit 0; }
fields=
v=$(journalctl --version 2>/dev/null | awk 'NR==1{print $2+0}')
[ "${v:-0}" -lt 236 ] || fields=--output-fields=MESSAGE,PRIORITY,SYSLOG_IDENTIFIER,_COMM,_PID
echo 'BLULOG JOURNAL'
` + tail + `echo 'BLULOG DATA'
exec journalctl $fields ` + strings.Join(args, " ") + "\n"
}

// fileScript reads at most logByteLimit bytes, ending at the size seen by
// stat, so the next follow starts exactly where this read stopped.
func fileScript(q LogQuery) string {
	follow := "0"
	if q.Offset > 0 && q.Inode != "" {
		follow = "1"
	}
	return fmt.Sprintf(`f=%s
limit=%d
offset=%d
inode=%s
follow=%s
if [ -L "$f" ] || [ ! -f "$f" ]; then echo 'BLULOG MISSING'; exit 0; fi
if [ ! -r "$f" ]; then echo 'BLULOG DENIED'; exit 0; fi
# Customers own the folders that hold their logs. Read through one descriptor
# and confirm it is still the regular file the path names, under the same name.
exec 3<"$f" 2>/dev/null || { echo 'BLULOG DENIED'; exit 0; }
opened=$(readlink -f "/proc/$$/fd/3" 2>/dev/null)
if [ ! -f "/proc/$$/fd/3" ] || [ "$opened" != "$(readlink -f -- "$f" 2>/dev/null)" ] || [ "${opened##*/}" != "${f##*/}" ]; then echo 'BLULOG MISSING'; exit 0; fi
meta=$(stat -L -c '%%i %%s %%Y' "/proc/$$/fd/3" 2>/dev/null) || { echo 'BLULOG DENIED'; exit 0; }
set -- $meta
id=$1; size=$2
case "$f" in
*.gz)
  echo "BLULOG FILE $id $size 0 gz"
  echo 'BLULOG DATA'
  gzip -dc <&3 | tail -c "$limit"
  exit 0;;
esac
start=0
if [ "$follow" = 1 ]; then
  if [ "$id" != "$inode" ] || [ "$size" -lt "$offset" ]; then echo 'BLULOG ROTATED'; else start=$offset; fi
fi
if [ $((size - start)) -gt "$limit" ]; then start=$((size - limit)); echo 'BLULOG SKIP'; fi
echo "BLULOG FILE $id $size $start"
echo 'BLULOG DATA'
if [ "$size" -gt "$start" ]; then tail -c +$((start + 1)) <&3 | head -c $((size - start)); fi
`, quote(q.Path), logByteLimit, q.Offset, quote(q.Inode), follow)
}

func logScript(q LogQuery) (string, error) {
	q, err := q.check()
	if err != nil {
		return "", err
	}
	if q.Source == "file" {
		return fileScript(q), nil
	}
	return journalScript(q), nil
}

// Remote text may hold escape sequences or invalid UTF-8. Keep it inert.
func cleanLine(s string) string {
	if len(s) > logLineBytes {
		cut := logLineBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut] + " …"
	}
	s = ansiCodes.ReplaceAllString(strings.ToValidUTF8(s, "\uFFFD"), "")
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, strings.TrimRight(s, "\r"))
}

func guessLevel(s string) int {
	switch {
	case errorWords.MatchString(s):
		return 3
	case warnWords.MatchString(s):
		return 4
	case noticeWords.MatchString(s):
		return 5
	case debugWords.MatchString(s):
		return 7
	}
	return -1
}

// journalText accepts MESSAGE as a string or as a byte array, as journalctl
// emits binary or non-UTF-8 messages that way.
func journalText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var b []byte
	var ints []int
	if json.Unmarshal(raw, &ints) == nil {
		for _, n := range ints {
			if n < 0 || n > 255 {
				return ""
			}
			b = append(b, byte(n))
		}
		return string(b)
	}
	return ""
}

func parseLog(data []byte, q LogQuery) (LogResult, error) {
	result := LogResult{Entries: []LogEntry{}, Offset: q.Offset, Inode: q.Inode, Cursor: q.Cursor}
	header, body, found := bytes.Cut(data, []byte("BLULOG DATA\n"))
	if !found {
		header = data
	}
	var start, size int64
	var gz, skip bool
	for _, line := range strings.Split(string(header), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "BLULOG" {
			continue
		}
		switch f[1] {
		case "NOJOURNAL":
			return result, errors.New("ไม่พบ journalctl บนเครื่องนี้ ลองเปิดไฟล์ใน " + logRoot)
		case "MISSING":
			return result, errors.New("ไม่พบไฟล์ หรือไม่ใช่ไฟล์ปกติ")
		case "DENIED":
			return result, errors.New("ไม่มีสิทธิ์อ่านไฟล์นี้ ลองเลือกใช้ sudo")
		case "TAIL":
			if q.Cursor == "" && len(f) == 3 && logCursor.MatchString(f[2]) {
				result.Cursor = f[2]
			}
		case "ROTATED":
			result.Rotated = true
		case "SKIP":
			skip = true
		case "FILE":
			if len(f) < 5 || !logInode.MatchString(f[2]) {
				return result, invalid
			}
			var err1, err2 error
			size, err1 = strconv.ParseInt(f[3], 10, 64)
			start, err2 = strconv.ParseInt(f[4], 10, 64)
			if err1 != nil || err2 != nil || start < 0 || start > size {
				return result, invalid
			}
			result.Inode = f[2]
			gz = len(f) > 5 && f[5] == "gz"
		}
	}
	if !found {
		return result, invalid
	}
	if q.Source == "file" {
		return parseFileLog(result, body, q, start, size, gz, skip)
	}
	for _, line := range bytes.Split(body, []byte("\n")) {
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var raw map[string]json.RawMessage
		if json.Unmarshal(line, &raw) != nil {
			continue
		}
		var cursor, stamp, priority, ident, comm, pid string
		for key, target := range map[string]*string{"__CURSOR": &cursor, "__REALTIME_TIMESTAMP": &stamp, "PRIORITY": &priority, "SYSLOG_IDENTIFIER": &ident, "_COMM": &comm, "_PID": &pid} {
			if v, ok := raw[key]; ok {
				json.Unmarshal(v, target)
			}
		}
		if !logCursor.MatchString(cursor) {
			continue
		}
		e := LogEntry{Level: -1, Text: cleanLine(journalText(raw["MESSAGE"]))}
		e.Time, _ = strconv.ParseInt(stamp, 10, 64)
		if n, err := strconv.Atoi(priority); err == nil && n >= 0 && n <= 7 {
			e.Level = n
		}
		if ident == "" {
			ident = comm
		}
		if ident != "" && pid != "" {
			ident += "[" + pid + "]"
		}
		e.Source = cleanLine(ident)
		result.Entries = append(result.Entries, e)
		result.Cursor = cursor
	}
	result.Partial = len(result.Entries) >= q.Lines
	return result, nil
}

func parseFileLog(result LogResult, body []byte, q LogQuery, start, size int64, gz, skip bool) (LogResult, error) {
	cut := skip || (gz && len(body) >= logByteLimit)
	if gz {
		result.Ended = true
		result.Inode = ""
	} else {
		if int64(len(body)) > size-start {
			return result, invalid
		}
		// An unfinished last line is shown as pending and read again once
		// complete. A single line filling the whole read is consumed.
		end := bytes.LastIndexByte(body, '\n') + 1
		if end == 0 && len(body) >= logByteLimit {
			end = len(body)
		}
		result.Pending = cleanLine(string(body[end:]))
		body = body[:end]
		result.Offset = start + int64(end)
	}
	if cut {
		if i := bytes.IndexByte(body, '\n'); i >= 0 {
			body = body[i+1:]
		}
	}
	lines := strings.Split(strings.TrimSuffix(string(body), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	fresh := q.Offset == 0 || result.Rotated
	if fresh && len(lines) > q.Lines {
		lines = lines[len(lines)-q.Lines:]
		result.Partial = true
	}
	result.Partial = result.Partial || cut
	for _, line := range lines {
		text := cleanLine(line)
		result.Entries = append(result.Entries, LogEntry{Level: guessLevel(text), Text: text})
	}
	return result, nil
}

// logConn reuses the log transport of the current login, or opens one.
func (d *Desktop) logConn() (*transport, error) {
	d.mu.Lock()
	profile, auth, epoch := d.profile, d.auth, d.epoch
	d.mu.Unlock()
	if auth == nil {
		return nil, offline
	}
	if c := d.logs.conn.Load(); c != nil {
		return c, nil
	}
	c, _, err := handshake(profile, auth)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.epoch != epoch || d.auth == nil {
		c.Close()
		return nil, offline
	}
	d.logs.conn.Store(c)
	return c, nil
}

func (d *Desktop) runLog(script string, sudo bool, limit int64) ([]byte, string, error) {
	d.logs.mu.Lock()
	defer d.logs.mu.Unlock()
	c, err := d.logConn()
	if err != nil {
		return nil, "", err
	}
	fail := func(err error) ([]byte, string, error) {
		d.logs.conn.CompareAndSwap(c, nil)
		c.Close()
		return nil, "", err
	}
	c.netConn.SetDeadline(time.Now().Add(30 * time.Second))
	defer c.netConn.SetDeadline(time.Time{})
	s, err := c.NewSession()
	if err != nil {
		return fail(errors.New("เปิด SSH session สำหรับอ่าน Log ไม่สำเร็จ"))
	}
	defer s.Close()
	out, err := s.StdoutPipe()
	if err != nil {
		return fail(err)
	}
	var stderr limitedBuffer
	s.Stderr = &stderr
	s.Stdin = strings.NewReader(script)
	command := "sh -s"
	if sudo {
		command = "sudo -n -- sh -s"
	}
	if err = s.Start(command); err != nil {
		return fail(errors.New("เซิร์ฟเวอร์ไม่อนุญาตให้เรียก sh"))
	}
	data, err := io.ReadAll(io.LimitReader(out, limit+1))
	if err != nil {
		return fail(errors.New("อ่าน Log ไม่สำเร็จ การเชื่อมต่ออาจขาดหาย"))
	}
	if int64(len(data)) > limit {
		return fail(errors.New("Log มีขนาดเกินกำหนด ลองลดจำนวนบรรทัด"))
	}
	waitErr := s.Wait()
	message := firstLine(stderr.String())
	if waitErr != nil {
		if sudo && strings.Contains(stderr.String(), "password") {
			return nil, "", errors.New("sudo ต้องใช้รหัสผ่าน ตั้ง NOPASSWD สำหรับบัญชีนี้ หรืออ่านโดยไม่ใช้ sudo")
		}
		if message == "" {
			message = "คำสั่งอ่าน Log จบด้วยข้อผิดพลาด"
		}
		return nil, message, errors.New(message)
	}
	// The whole of stderr (at most 4 KiB): a script may print a note before the line that matters.
	return data, strings.TrimSpace(stderr.String()), nil
}

func firstLine(s string) string {
	return strings.TrimSpace(cleanLine(strings.SplitN(strings.TrimSpace(s), "\n", 2)[0]))
}

type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := 4096 - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (d *Desktop) ReadLog(q LogQuery) (LogResult, error) {
	script, err := logScript(q)
	if err != nil {
		return LogResult{}, err
	}
	q, _ = q.check()
	limit := int64(logByteLimit + 4096)
	if q.Source != "file" {
		limit = 24 << 20
	}
	data, warning, err := d.runLog(script, q.Sudo, limit)
	if err != nil {
		return LogResult{}, err
	}
	warning = firstLine(warning)
	result, err := parseLog(data, q)
	if err != nil {
		return LogResult{}, err
	}
	result.Warning = warning
	return result, nil
}

const logListScript = `root=%s
[ -d "$root" ] || exit 0
find "$root" -maxdepth 4 -type f ! -path "$root/journal/*" 2>/dev/null | head -n %d | while IFS= read -r f; do
  case "${f##*/}" in wtmp*|btmp*|lastlog|faillog|*.journal|*.journal~) continue;; esac
  meta=$(stat -c '%%s %%Y' -- "$f" 2>/dev/null) || continue
  r=0; [ -r "$f" ] && r=1
  printf '%%s %%s %%s\n' "$meta" "$r" "$f"
done
`

func parseLogFiles(data []byte) []LogFile {
	list := []LogFile{}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.SplitN(line, " ", 4)
		if len(f) != 4 || !validLogPath(f[3]) {
			continue
		}
		size, err1 := strconv.ParseInt(f[0], 10, 64)
		mod, err2 := strconv.ParseInt(f[1], 10, 64)
		if err1 != nil || err2 != nil || size < 0 {
			continue
		}
		list = append(list, LogFile{f[3], size, mod, f[2] == "1"})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	return list
}

func (d *Desktop) LogFiles(sudo bool) ([]LogFile, error) {
	data, _, err := d.runLog(fmt.Sprintf(logListScript, quote(logRoot), logFileLimit*2), sudo, 1<<20)
	if err != nil {
		return nil, err
	}
	list := parseLogFiles(data)
	if len(list) > logFileLimit {
		list = list[:logFileLimit]
	}
	return list, nil
}

type SiteLog struct {
	Customer, User, Domain, Kind, Path string
	Size, Modified                     int64
	Readable                           bool
}

type SiteRef struct{ Customer, User, Domain string }

type SiteLogs struct {
	Source string // PANEL, NO_PANEL or UNAVAILABLE, as for the hosting inventory
	Sites  []SiteRef
	Files  []SiteLog
}

// The rows come from panel.db, so every field is checked again in the shell
// before it becomes part of a path, and again in Go before it is offered.
const siteLogScript = `db=%s
if [ ! -r "$db" ]; then echo 'BLULOG NO_PANEL'; exit 0; fi
query="SELECT s.primary_domain||' '||u.username||' '||coalesce(nullif(u.system_user,''),u.username) FROM sites s JOIN users u ON u.id=s.owner_user_id ORDER BY u.username,s.primary_domain LIMIT %d"
if command -v sqlite3 >/dev/null; then rows=$(sqlite3 -batch -init /dev/null -readonly "$db" "$query" 2>/dev/null) || { echo 'BLULOG UNAVAILABLE'; exit 0; }
elif command -v python3 >/dev/null; then rows=$(python3 -I -B -c 'import sys,sqlite3
db=sqlite3.connect("file:"+sys.argv[1]+"?mode=ro",uri=True,timeout=2)
for row in db.execute(sys.argv[2]): print(row[0])' "$db" "$query" 2>/dev/null) || { echo 'BLULOG UNAVAILABLE'; exit 0; }
else echo 'BLULOG UNAVAILABLE'; exit 0; fi
echo 'BLULOG PANEL'
emit(){
  [ -f "$4" ] && [ ! -L "$4" ] || return 0
  meta=$(stat -c '%%s %%Y' -- "$4" 2>/dev/null) || return 0
  r=0; [ -r "$4" ] && r=1
  printf 'F %%s %%s %%s %%s %%s %%s\n' "$1" "$2" "$3" "$meta" "$r" "$4"
}
seen=' '
printf '%%s\n' "$rows" | while read -r domain customer user; do
  case "$domain" in ''|*[!a-z0-9.-]*) continue;; esac
  case "$customer$user" in *[!A-Za-z0-9_.-]*) continue;; esac
  echo "S $domain $customer $user"
  home=$(getent passwd "$user" 2>/dev/null | cut -d: -f6)
  case "$home" in /*) ;; *) continue;; esac
  for dir in "$home/logs/$domain" "$home/domains/$domain/logs"; do
    for f in "$dir"/access.log* "$dir"/error.log*; do emit "$domain" "$customer" "$user" "$f"; done
  done
  case "$seen" in *" $user "*) continue;; esac
  seen="$seen$user "
  for f in "$home"/logs/php-*-error.log* "$home"/logs/php-*-slow.log*; do emit - "$customer" "$user" "$f"; done
done
`

var (
	siteDomain = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,252}$`)
	siteUser   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)
	siteKind   = regexp.MustCompile(`(?:^|/)(access|error|php-[0-9.]+-error|php-[0-9.]+-slow)\.log((?:\.[0-9]+)?(?:\.gz)?)$`)
)

func parseSiteLogs(data []byte) (SiteLogs, error) {
	result := SiteLogs{Sites: []SiteRef{}, Files: []SiteLog{}}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 2 && f[0] == "BLULOG":
			result.Source = f[1]
		case len(f) == 4 && f[0] == "S":
			if siteDomain.MatchString(f[1]) && siteUser.MatchString(f[2]) && siteUser.MatchString(f[3]) {
				result.Sites = append(result.Sites, SiteRef{f[2], f[3], f[1]})
			}
		case len(f) == 8 && f[0] == "F":
			e := SiteLog{Customer: f[2], User: f[3], Path: f[7], Readable: f[6] == "1"}
			if f[1] != "-" {
				e.Domain = f[1]
			}
			var err1, err2 error
			e.Size, err1 = strconv.ParseInt(f[4], 10, 64)
			e.Modified, err2 = strconv.ParseInt(f[5], 10, 64)
			kind := siteKind.FindStringSubmatch(e.Path)
			if err1 != nil || err2 != nil || kind == nil || !siteLogPath.MatchString(e.Path) || path.Clean(e.Path) != e.Path ||
				!siteUser.MatchString(e.Customer) || (e.Domain != "" && !siteDomain.MatchString(e.Domain)) {
				continue
			}
			e.Kind = kind[1]
			if kind[2] != "" {
				e.Kind += " (" + strings.TrimPrefix(kind[2], ".") + ")"
			}
			result.Files = append(result.Files, e)
		}
	}
	if result.Source == "" {
		return result, errors.New("อ่านรายการ Log ของ BluHost ไม่ครบ")
	}
	return result, nil
}

// LogSites lists the BluHost websites and the log files found for each owner.
func (d *Desktop) LogSites(sudo bool) (SiteLogs, error) {
	data, _, err := d.runLog(fmt.Sprintf(siteLogScript, quote(panelDB), 2000), sudo, 4<<20)
	if err != nil {
		return SiteLogs{}, err
	}
	return parseSiteLogs(data)
}

// SaveLog writes the lines the user is looking at to a new local file.
func (d *Desktop) SaveLog(name, text string) (bool, error) {
	if len(text) > 32<<20 {
		return false, errors.New("ข้อความยาวเกินไป")
	}
	base := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r < 0x20 {
			return '_'
		}
		return r
	}, name)
	if !filepath.IsLocal(base) {
		base = "log.txt"
	}
	local, err := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{Title: "บันทึกเป็นไฟล์ใหม่", DefaultFilename: base})
	if err != nil || local == "" {
		return false, err
	}
	return true, writeNew(local, text)
}

func writeNew(local, text string) error {
	f, err := os.OpenFile(local, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, text)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(local)
	}
	return err
}
