package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var sampleFields = map[string]string{
	"domain": "shop.example.org", "ip": "2001:db8::202", "fqdn": "api.shop.example.org", "ttl": "300", "alias": "www.shop.example.org", "user": "shop", "date": "2089-01-01", "engine": "nginx", "version": "8.4", "path": "/var/www/shop", "port": "8080", "memory": "128", "upload": "32", "zone": "db.example.org", "record": "MX", "plugin": "nginx", "email": "test@example.org", "queue": "ABCDE1", "jail": "sshd", "webport": "443", "name": "daily", "database": "shop", "dbuser": "shopuser", "grant": "SELECT", "backup": "shop.ABCDefgh", "log": "auth.log",
}

func form(op Operation, overrides map[string]string) string {
	args := map[string]string{}
	for _, field := range strings.Fields(op.Fields) {
		args[field] = sampleFields[field]
		if s, ok := overrides[field]; ok {
			args[field] = s
		}
	}
	b, _ := json.Marshal(args)
	return string(b)
}

func TestOperations(t *testing.T) {
	seen := map[string]bool{}
	for _, op := range operations {
		if seen[op.Code] {
			t.Fatal("duplicate", op.Code)
		}
		seen[op.Code] = true
		if _, ok := inventories[op.Group]; !ok {
			t.Fatal("group", op.Group)
		}
		raw := form(op, nil)
		cmd, err := buildAction("host/"+op.Code, raw, false)
		if err != nil {
			t.Fatal(op.Code, err)
		}
		// Syntax checks only. The catalog includes privileged mutations.
		if b, err := exec.Command("sh", "-n", "-c", cmd).CombinedOutput(); err != nil {
			t.Fatal(op.Code, string(b))
		}
		script := strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(cmd, "bash -euo pipefail -c '"), "'"), "'\\''", "'")
		if b, err := exec.Command("bash", "-n", "-c", script).CombinedOutput(); err != nil {
			t.Fatal(op.Code, string(b))
		}
		sudo, err := buildAction("host/"+op.Code, raw, true)
		if (op.Sudo && (err != nil || sudo != "sudo -- "+cmd)) || (!op.Sudo && err == nil) {
			t.Fatal("sudo policy", op.Code)
		}
		for _, field := range strings.Fields(op.Fields) {
			for _, bad := range []string{"-f", "x;id", "$(id)", "a\nb", "../..", "*", "'", "a b"} {
				if _, err := hostingCommand(op.Code, form(op, map[string]string{field: bad}), false); err == nil {
					t.Fatal("accepted", op.Code, field, bad)
				}
			}
		}
	}
	if _, err := hostingCommand("new-static", `{"engine":"nginx","domain":"a.org","bogus":"shop"}`, false); err == nil {
		t.Fatal("missing field")
	}
	if _, err := hostingCommand("db-grant", `{"database":"a_b","dbuser":"demo","grant":"SELECT"}`, true); err == nil {
		t.Fatal("database wildcard")
	}
	if _, err := inventoryScript("other;id"); err == nil {
		t.Fatal("arbitrary inventory")
	}
}

func taskFixture(t *testing.T, code string, overrides map[string]string) string {
	t.Helper()
	for _, o := range operations {
		if o.Code == code {
			cmd, err := hostingCommand(code, form(o, overrides), false)
			if err != nil {
				t.Fatal(err)
			}
			return cmd
		}
	}
	t.Fatal(code)
	return ""
}

func TestBackupCycle(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	source := root + "/source"
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source+"/fixture.txt", []byte("ทดสอบ"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := taskFixture(t, "files-backup", map[string]string{"path": source})
	if b, err := exec.Command("sh", "-c", cmd).CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	matches, _ := filepath.Glob(root + "/blu-backups/daily.*")
	if len(matches) != 1 {
		t.Fatal(matches)
	}
	opts := map[string]string{"backup": filepath.Base(matches[0])}
	restore := taskFixture(t, "files-restore", opts)
	if b, err := exec.Command("sh", "-c", restore).CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	dest, _ := filepath.Glob(root + "/blu-restore.*/fixture.txt")
	if len(dest) != 1 {
		t.Fatal(dest)
	}
	if b, err := os.ReadFile(dest[0]); err != nil || string(b) != "ทดสอบ" {
		t.Fatal(err)
	}
	if err := os.WriteFile(matches[0]+"/files.tar.gz", []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if exec.Command("sh", "-c", restore).Run() == nil {
		t.Fatal("corrupt backup restored")
	}
}

func TestVirtualHostRollback(t *testing.T) {
	for _, engine := range []string{"nginx", "apache2"} {
		t.Run(engine, func(t *testing.T) {
			root := t.TempDir()
			dir := root + "/" + engine
			for _, d := range []string{dir + "/sites-available", dir + "/sites-enabled", root + "/bin"} {
				if err := os.MkdirAll(d, 0700); err != nil {
					t.Fatal(err)
				}
			}
			// Stub all service interactions. No access to real system config.
			for _, name := range []string{"nginx", "apache2ctl", "systemctl"} {
				if err := os.WriteFile(root+"/bin/"+name, []byte(`#!/bin/sh
if [ -f "$TEST_ROOT/fail" ]; then
 if [ "$1" = reload ] || grep -qs 'www.shop' "$TEST_ROOT"/*/sites-enabled/*.conf; then exit 1; fi
fi
exit 0
`), 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("TEST_ROOT", root)
			t.Setenv("PATH", root+"/bin:/usr/bin:/bin")
			file := dir + "/sites-available/blu-shop.example.org.conf"
			link := strings.Replace(file, "sites-available", "sites-enabled", 1)
			run := func(code string, pass bool) {
				t.Helper()
				cmd := taskFixture(t, code, map[string]string{"engine": engine})
				cmd = strings.ReplaceAll(cmd, "dir=/etc/$engine", "dir=$TEST_ROOT/$engine")
				if strings.Contains(cmd, "dir=/etc/") {
					t.Fatal("real target")
				}
				if b, err := exec.Command("sh", "-c", cmd).CombinedOutput(); (err == nil) != pass {
					t.Fatalf("%s %v %s", code, err, b)
				}
			}
			fail := root + "/fail"
			if err := os.WriteFile(fail, nil, 0600); err != nil {
				t.Fatal(err)
			}
			run("new-proxy", false)
			if _, err := os.Lstat(file); !os.IsNotExist(err) {
				t.Fatal("failed reload left file")
			}
			os.Remove(fail)
			run("new-proxy", true)
			run("new-proxy", false)
			before, err := os.ReadFile(file)
			if err != nil || !bytes.Contains(before, []byte("127.0.0.1:8080")) {
				t.Fatal(err)
			}
			if err := os.WriteFile(fail, nil, 0600); err != nil {
				t.Fatal(err)
			}
			run("site-off", false)
			if dest, err := os.Readlink(link); err != nil || dest != file {
				t.Fatal("failed to restore link")
			}
			run("site-alias", false)
			if b, err := os.ReadFile(file); err != nil || !bytes.Equal(b, before) {
				t.Fatal("failed to revert alias")
			}
			os.Remove(fail)
			run("site-port", true)
			run("site-alias", true)
			if b, err := os.ReadFile(file); err != nil || !bytes.Contains(b, []byte("www.shop.example.org")) {
				t.Fatal("alias not added")
			}
			run("site-off", true)
			run("site-on", true)
			// A site made before the rename starts with the app's old name.
			b, err := os.ReadFile(file)
			if err != nil || !bytes.HasPrefix(b, []byte("# BluShell shop.example.org\n")) {
				t.Fatalf("header: %q %v", b[:min(len(b), 40)], err)
			}
			b = bytes.Replace(b, []byte("# BluShell"), []byte("# BluPanel Desktop"), 1)
			if err := os.WriteFile(file, b, 0644); err != nil {
				t.Fatal(err)
			}
			run("site-off", true)
			run("site-on", true)
			script, _ := inventoryScript("web")
			script = strings.ReplaceAll(script, "/etc/", root+"/")
			script = strings.ReplaceAll(script, "/var/lib/phpcp/panel.db", root+"/missing")
			data, err := exec.Command("sh", "-c", script).Output()
			rows, e := parseInventory(data)
			if err != nil || e != nil || len(rows.Rows) != 1 || rows.Rows[0][0] != "shop.example.org" || rows.Rows[0][5] != "BluShell" {
				t.Fatal(string(data), err, e)
			}
		})
	}
}

func TestPanelInventory(t *testing.T) {
	// Optional cross-project parity check against the actual migration set.
	files, _ := filepath.Glob("../BluHost/db/migrations/*.sql")
	if len(files) == 0 {
		t.Skip("BluHost migrations unavailable")
	}
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 unavailable")
	}
	var sql bytes.Buffer
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		sql.Write(b)
		sql.WriteString("\n")
	}
	sql.WriteString(`INSERT INTO users(id,username,system_user,password_hash,role,created_at,updated_at) VALUES(1,'shop','shop','hidden_secret','webadmin',1,1);
INSERT INTO sites(id,primary_domain,docroot,php_version,owner_user_id,created_at,updated_at) VALUES(1,'shop.example.org','','8.4',1,1,1);
INSERT INTO domains(id,site_id,domain,type,created_at) VALUES(1,1,'shop.example.org','primary',1);
INSERT INTO mailboxes(domain_id,local_part,password_hash,created_at) VALUES(1,'hello','hidden_secret',1);
INSERT INTO dns_records(domain_id,type,name,value) VALUES(1,'TXT','@','<b>safe</b>'||char(10)||'test');
`)
	db := t.TempDir() + "/panel.db"
	create := exec.Command("sqlite3", "-bail", db)
	create.Stdin = &sql
	if b, err := create.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	before, _ := os.ReadFile(db)
	for group, query := range inventories {
		if query == "" {
			continue
		}
		script, _ := inventoryScript(group)
		script = strings.ReplaceAll(script, "/var/lib/phpcp/panel.db", db)
		script = strings.ReplaceAll(script, "/etc/", filepath.Dir(db)+"/")
		data, err := exec.Command("sh", "-c", script).Output()
		rows, e := parseInventory(data)
		if err != nil || e != nil || rows.Source != "PANEL" || bytes.Contains(data, []byte("hidden_secret")) {
			t.Fatal(group, string(data), err, e)
		}
		switch group {
		case "customers", "web", "dns", "mail":
			if len(rows.Rows) != 1 {
				t.Fatal(group, string(data))
			}
		}
	}
	after, _ := os.ReadFile(db)
	if !bytes.Equal(before, after) {
		t.Fatal("modified panel database")
	}
}
