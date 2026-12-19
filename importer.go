package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// ImportHost is one server found in ~/.ssh/config or PuTTY's saved
// sessions. Key paths stay on the Go side; the page sees only a basename.
type ImportHost struct {
	ID     string
	Source string
	Name   string
	Target Target
	Jump   Target // Zero when the server is reached directly.
	Key    string // Basename of the key file, empty for none.
	// Note explains a setting the app does not carry over.
	Note string
	// Ready means it can be imported; Suggest pre-ticks it.
	Ready, Suggest bool
}

type importSet struct {
	mu    sync.Mutex
	items map[string]importItem
}
type importItem struct {
	host ImportHost
	key  string // Full path, never sent to the page.
}

const sessionLimit = 1000

// ImportSources lists the servers that can be imported. It reads files and
// the registry only; it contacts no server.
func (d *Desktop) ImportSources() []ImportHost {
	home, _ := os.UserHomeDir()
	var hosts []ImportHost
	items := map[string]importItem{}
	add := func(h ImportHost, key string) {
		if _, dup := items[h.ID]; dup || len(items) >= 2*sessionLimit {
			return
		}
		if key != "" {
			h.Key = filepath.Base(key)
		}
		items[h.ID] = importItem{h, key}
		hosts = append(hosts, h)
	}
	if home != "" {
		for _, h := range sshConfigHosts(filepath.Join(home, ".ssh", "config"), home, localUser()) {
			add(h.ImportHost, h.key)
		}
	}
	for _, s := range puttySessions() {
		h, key := s.host()
		add(h, key)
	}
	d.imports.mu.Lock()
	d.imports.items = items
	d.imports.mu.Unlock()
	return hosts
}

// ImportHosts turns the chosen entries into saved profiles without a pin.
// Each one is confirmed, like a new server, on its first connection.
func (d *Desktop) ImportHosts(ids []string) ([]SavedProfile, error) {
	d.imports.mu.Lock()
	defer d.imports.mu.Unlock()
	var list []SavedProfile
	for _, id := range ids {
		item, ok := d.imports.items[id]
		if !ok || !item.host.Ready {
			return nil, errors.New("รายการนำเข้าเปลี่ยนไปแล้ว กรุณาเปิดหน้านำเข้าอีกครั้ง")
		}
		h := item.host
		p := SavedProfile{Target: h.Target, Name: h.Name, RememberKey: item.key != "", PasswordLogin: item.key == ""}
		if h.Jump != (Target{}) {
			p.Jump = Hop{Target: h.Jump}
		}
		if item.key != "" {
			if err := saveImportedKey(h.Target, item.key); err != nil {
				return nil, errors.New("บันทึกตำแหน่งไฟล์กุญแจของ " + h.Name + " ไม่ได้")
			}
		}
		list = append(list, p)
	}
	return list, nil
}

func localUser() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	name := u.Username
	if i := strings.LastIndexAny(name, `\/`); i >= 0 {
		name = name[i+1:] // DOMAIN\user on Windows.
	}
	return name
}

// firstFile returns the first regular file in names.
func firstFile(names ...string) string {
	for _, name := range names {
		if info, err := os.Stat(name); err == nil && info.Mode().IsRegular() {
			return name
		}
	}
	return ""
}

// ---- OpenSSH client configuration ----

type configLine struct {
	key  string // Lowercase.
	args []string
}
type configBlock struct {
	host  []string // Patterns; nil for the part before the first Host.
	match bool     // A Match block: it applies only as "Match all".
	all   bool
	lines []configLine
}
type configHost struct {
	ImportHost
	key string
}

// sshConfigHosts lists the concrete Host aliases of an OpenSSH config with
// their effective settings: the first value obtained wins, as in ssh(1).
func sshConfigHosts(name, home, local string) []configHost {
	lines := readSSHConfig(name, home, 0, new(int))
	blocks := []configBlock{{}}
	var aliases []string
	for _, l := range lines {
		switch l.key {
		case "host":
			blocks = append(blocks, configBlock{host: l.args})
			for _, a := range l.args {
				if !strings.ContainsAny(a, "*?!") && !contains(aliases, a) {
					aliases = append(aliases, a)
				}
			}
		case "match":
			all := len(l.args) == 1 && strings.EqualFold(l.args[0], "all")
			blocks = append(blocks, configBlock{match: true, all: all})
		default:
			b := &blocks[len(blocks)-1]
			b.lines = append(b.lines, l)
		}
	}
	resolve := func(alias string) map[string][]string {
		opts := map[string][]string{}
		for _, b := range blocks {
			if b.match && !b.all || !b.match && b.host != nil && !hostMatches(strings.Join(b.host, ","), strings.ToLower(alias)) {
				continue
			}
			for _, l := range b.lines {
				if l.key == "identityfile" {
					opts[l.key] = append(opts[l.key], l.args...)
				} else if _, set := opts[l.key]; !set && len(l.args) > 0 {
					opts[l.key] = l.args
				}
			}
		}
		return opts
	}
	endpoint := func(alias string, opts map[string][]string) Target {
		t := Target{Host: alias, Port: 22, User: local}
		if v := opts["hostname"]; v != nil {
			t.Host = strings.NewReplacer("%h", alias, "%%", "%").Replace(v[0])
		}
		if v := opts["user"]; v != nil {
			t.User = v[0]
		}
		if v := opts["port"]; v != nil {
			t.Port, _ = strconv.Atoi(v[0])
		}
		t.Host = strings.ToLower(t.Host)
		return t
	}
	var hosts []configHost
	for _, alias := range aliases {
		opts := resolve(alias)
		h := configHost{ImportHost: ImportHost{ID: "ssh:" + alias, Source: "~/.ssh/config", Name: alias, Target: endpoint(alias, opts)}}
		var notes []string
		chained := false
		if v := opts["proxyjump"]; v != nil && !strings.EqualFold(v[0], "none") {
			if chained = strings.Contains(v[0], ","); !chained {
				// The hop's own name goes through the config too, as in ssh(1).
				h.Jump = jumpTarget(v[0], func(a string) Target {
					o := resolve(a)
					if j := o["proxyjump"]; j != nil && !strings.EqualFold(j[0], "none") {
						chained = true
					}
					return endpoint(a, o)
				})
			}
			if chained {
				h.Jump = Target{}
				notes = append(notes, "Jump host หลายทอดยังไม่รองรับ")
			}
		}
		proxy := false
		if v := opts["proxycommand"]; v != nil && !strings.EqualFold(v[0], "none") {
			proxy = true
			notes = append(notes, "ใช้ ProxyCommand ซึ่งแอปไม่รองรับ จะเชื่อมต่อตรง")
		}
		tokens := strings.NewReplacer("%d", home, "%u", local, "%h", h.Target.Host, "%r", h.Target.User, "%p", strconv.Itoa(h.Target.Port), "%%", "%")
		var keys []string
		for _, k := range opts["identityfile"] {
			if strings.EqualFold(k, "none") {
				continue
			}
			k = tokens.Replace(k)
			if k == "~" || strings.HasPrefix(k, "~/") {
				k = filepath.Join(home, k[1:])
			} else if !filepath.IsAbs(k) {
				k = filepath.Join(home, k)
			}
			keys = append(keys, k)
		}
		named := len(keys) > 0
		if !named {
			for _, k := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
				keys = append(keys, filepath.Join(home, ".ssh", k))
			}
		}
		// Like ssh(1), named files replace the defaults even when missing.
		if h.key = firstFile(keys...); h.key == "" && named {
			notes = append(notes, "ไม่พบไฟล์กุญแจ "+filepath.Base(keys[0]))
		}
		h.Ready = h.Target.valid() && (h.Jump == Target{} || h.Jump.valid()) && !chained
		if !h.Target.valid() {
			notes = append(notes, "ชื่อเครื่อง พอร์ต หรือผู้ใช้ไม่ถูกต้อง")
		} else if h.Jump != (Target{}) && !h.Jump.valid() {
			notes = append(notes, "ตั้ง Jump host ไม่ถูกต้อง")
		}
		h.Suggest = h.Ready && !proxy && h.Target.User != "git"
		if h.Ready && h.Target.User == "git" {
			notes = append(notes, "บัญชี git ของบริการ Git มักไม่มี Shell")
		}
		h.Note = strings.Join(notes, " · ")
		hosts = append(hosts, h)
	}
	return hosts
}

// jumpTarget reads a ProxyJump hop, [user@]host[:port] or ssh://..., where
// host may be another alias of the same file.
func jumpTarget(hop string, alias func(string) Target) Target {
	hop = strings.TrimPrefix(hop, "ssh://")
	user, host, named := "", hop, false
	if i := strings.LastIndex(hop, "@"); i >= 0 {
		user, host, named = hop[:i], hop[i+1:], true
	}
	port := 0
	if h, p, err := splitHostPort(host); err == nil {
		host, port = h, p
	}
	t := alias(host)
	if named {
		t.User = user
	}
	if port != 0 {
		t.Port = port
	}
	return t
}

// splitHostPort accepts host:port and [v6]:port.
func splitHostPort(s string) (string, int, error) {
	if strings.HasPrefix(s, "[") {
		if end := strings.Index(s, "]"); end > 0 {
			host, rest := s[1:end], s[end+1:]
			if rest == "" {
				return host, 0, nil
			}
			if p, err := strconv.Atoi(strings.TrimPrefix(rest, ":")); err == nil && strings.HasPrefix(rest, ":") {
				return host, p, nil
			}
		}
		return "", 0, errors.New("bad address")
	}
	host, port, ok := strings.Cut(s, ":")
	if !ok || strings.Contains(port, ":") {
		return s, 0, nil
	}
	p, err := strconv.Atoi(port)
	if err != nil {
		return "", 0, err
	}
	return host, p, nil
}

// readSSHConfig returns the lines of an OpenSSH config with Include files
// spliced in place, relative names resolving under ~/.ssh as ssh(1) does.
func readSSHConfig(name, home string, depth int, total *int) []configLine {
	if depth > 8 || *total > 20000 {
		return nil
	}
	f, err := os.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	var lines []configLine
	scan := bufio.NewScanner(io.LimitReader(f, 4<<20))
	scan.Buffer(make([]byte, 64<<10), 64<<10)
	for scan.Scan() {
		*total++
		key, args := configFields(scan.Text())
		if key == "" {
			continue
		}
		if key != "include" {
			lines = append(lines, configLine{key, args})
			continue
		}
		for _, pattern := range args {
			if strings.HasPrefix(pattern, "~/") {
				pattern = filepath.Join(home, pattern[2:])
			} else if !filepath.IsAbs(pattern) {
				pattern = filepath.Join(home, ".ssh", pattern)
			}
			matches, _ := filepath.Glob(pattern)
			for _, m := range matches {
				lines = append(lines, readSSHConfig(m, home, depth+1, total)...)
			}
		}
	}
	return lines
}

// configFields splits "Keyword value", "Keyword=value" and quoted arguments.
func configFields(line string) (string, []string) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' {
		return "", nil
	}
	end := strings.IndexAny(line, " \t=")
	if end < 0 {
		return strings.ToLower(line), nil
	}
	key, rest := strings.ToLower(line[:end]), strings.TrimLeft(line[end:], " \t")
	rest = strings.TrimLeft(strings.TrimPrefix(rest, "="), " \t")
	var args []string
	for rest != "" {
		var arg string
		if rest[0] == '"' {
			close := strings.IndexByte(rest[1:], '"')
			if close < 0 {
				arg, rest = rest[1:], ""
			} else {
				arg, rest = rest[1:close+1], rest[close+2:]
			}
		} else {
			stop := strings.IndexAny(rest, " \t")
			if stop < 0 {
				stop = len(rest)
			}
			arg, rest = rest[:stop], rest[stop:]
		}
		if strings.HasPrefix(arg, "#") {
			break
		}
		args = append(args, arg)
		rest = strings.TrimLeft(rest, " \t")
	}
	return key, args
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ---- PuTTY saved sessions ----

type puttySession struct {
	name   string
	values map[string]string
}

// Only these settings are read from a session.
var puttyWanted = map[string]bool{"HostName": true, "PortNumber": true, "UserName": true, "Protocol": true, "PublicKeyFile": true, "ProxyMethod": true}

// unescapePutty reverses PuTTY's session name escaping, %XX per byte.
func unescapePutty(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (s puttySession) host() (ImportHost, string) {
	v := s.values
	h := ImportHost{ID: "putty:" + s.name, Source: "PuTTY", Name: s.name}
	var notes []string
	host, user := strings.TrimSpace(v["HostName"]), v["UserName"]
	if i := strings.LastIndex(host, "@"); i >= 0 {
		user, host = host[:i], host[i+1:] // PuTTY lets user@host override UserName.
	}
	if p, port, err := splitHostPort(host); err == nil && port != 0 {
		host = p
	}
	h.Target = Target{Host: strings.ToLower(host), Port: 22, User: user}
	if p, err := strconv.Atoi(v["PortNumber"]); err == nil && p > 0 {
		h.Target.Port = p
	}
	key := ""
	if file := strings.TrimSpace(v["PublicKeyFile"]); file != "" {
		if key = firstFile(file); key == "" {
			notes = append(notes, "ไม่พบไฟล์กุญแจ "+filepath.Base(file))
		}
	}
	protocol := v["Protocol"]
	switch {
	case s.name == "Default Settings":
		notes = append(notes, "ค่าเริ่มต้นของ PuTTY ไม่ใช่เครื่อง")
	case protocol != "" && protocol != "ssh":
		notes = append(notes, "โปรโตคอล "+protocol+" ไม่ใช่ SSH")
	case host == "":
		notes = append(notes, "ไม่มีชื่อเครื่อง")
	case user == "":
		notes = append(notes, "ไม่ได้ตั้งชื่อผู้ใช้ใน PuTTY")
	case !h.Target.valid():
		notes = append(notes, "ชื่อเครื่อง พอร์ต หรือผู้ใช้ไม่ถูกต้อง")
	default:
		h.Ready = true
	}
	h.Suggest = h.Ready
	if m := v["ProxyMethod"]; m != "" && m != "0" && h.Ready {
		h.Suggest = false
		notes = append(notes, "ตั้ง Proxy ไว้ใน PuTTY ซึ่งไม่ได้นำเข้า ตั้ง Jump host เองหลังนำเข้าถ้าจำเป็น")
	}
	h.Note = strings.Join(notes, " · ")
	return h, key
}
