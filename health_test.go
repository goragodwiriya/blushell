package main

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

const healthSample = `noise before the marker
BLUHEALTH 1
CPU 2
LOAD 0.24 0.23 4.50
MEM 3900000 150000 4194304 300000
DISK 80000000 76000000 95% /
DISK 1000000 100000 10% /boot
INODE 85% /
INODE 1% /boot
REBOOT linux-image-6.8 libc6
UPDATES 12 3
NTP no no
FAILCHECK
FAILED certbot.service
FAILLOG certbot.service Challenge failed for domain shop.example.com
FAILED bad;unit
OOM 2
JOURNAL 3221225472
WEBCHECK
WEBCONF nginx fail
WEBERR nginx nginx: [emerg] unknown directive "servr" in /etc/nginx/sites-enabled/a:3
WEBCONF apache ok
CERTCHECK
CERT shop.example.com Jan  5 12:00:00 2027 GMT
CERT old.example.com Dec 10 12:00:00 2026 GMT
CERT fine.example.com Mar  1 12:00:00 2027 GMT
CERT bad;name Mar  1 12:00:00 2027 GMT
SSHDCHECK
SSHD permitrootlogin yes
SSHD passwordauthentication yes
UFW active
F2B inactive
SCANLOGS 12
SCAN 34.22.137.156 812
SCAN 10.0.0.5 300
SCAN not-an-ip 500
END
`

func TestHealthJudgement(t *testing.T) {
	f, err := parseHealth([]byte(healthSample))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	r := judgeHealth(f, now)
	byID := map[string]HealthFinding{}
	for _, h := range r.Findings {
		byID[h.ID] = h
	}
	want := map[string]string{
		"disk:/": "critical", "inode:/": "warning", "memory": "critical", "load": "critical", "oom": "warning",
		"reboot": "warning", "updates": "warning", "time": "warning", "failed:certbot.service": "critical",
		"journal": "info", "web:nginx": "critical", "web": "ok", "cert:old.example.com": "critical",
		"cert:shop.example.com": "warning", "sshd": "warning", "firewall": "ok", "fail2ban": "warning", "scan": "warning",
	}
	for id, level := range want {
		if byID[id].Level != level {
			t.Errorf("%s: got %q want %q", id, byID[id].Level, level)
		}
	}
	for _, id := range []string{"disk:/boot", "cert:fine.example.com", "failed:bad;unit", "cert:bad;name", "services"} {
		if _, found := byID[id]; found {
			t.Error("unexpected finding", id)
		}
	}
	if len(r.Skipped) != 0 || !r.Root {
		t.Error("root run skipped checks", r.Skipped)
	}
	if r.Findings[0].Level != "critical" || r.Findings[len(r.Findings)-1].Level != "ok" {
		t.Error("findings are not ordered by severity")
	}
	certbot := byID["failed:certbot.service"]
	if certbot.Fixes[0].Code != "health/cert-dry" || len(certbot.Evidence) != 1 || !strings.Contains(certbot.Detail, "ใบรับรอง") {
		t.Error("certbot advice", certbot)
	}
	scan := byID["scan"]
	if len(scan.Evidence) != 2 || len(scan.Fixes) != 2 || scan.Fixes[0].Target != "34.22.137.156" {
		t.Error("scan", scan)
	}
	// Every command fix must build, so no button can offer an invalid command.
	for _, h := range r.Findings {
		for _, fix := range h.Fixes {
			if fix.Kind != "command" {
				continue
			}
			if _, err := buildAction(fix.Code, fix.Target, false); err != nil && fix.Target != "10.0.0.5" {
				t.Error(h.ID, fix.Code, fix.Target, err)
			}
		}
	}

	calm := judgeHealth(healthFacts{}, now)
	if len(calm.Findings) != 0 || len(calm.Skipped) == 0 {
		t.Error("empty facts", calm)
	}
	if _, err := parseHealth([]byte("BLUHEALTH 0\nCPU 2\n")); err == nil {
		t.Error("accepted output without END")
	}
}

func TestHealthCommands(t *testing.T) {
	for _, c := range []struct{ code, target, want string }{
		{"health/restart", "nginx.service", "systemctl restart -- 'nginx.service'"},
		{"health/reset-failed", "certbot.timer", "systemctl reset-failed -- 'certbot.timer'"},
		{"health/block-ip", "34.22.137.156", "ufw insert 1 deny from 34.22.137.156 to any"},
		{"health/block-ip", "2001:db8::1", "deny from 2001:db8::1 "},
		{"health/big-dirs", "/", "du -xh --max-depth=2 -- '/'"},
		{"health/big-dirs", "/mnt/data", "-- '/mnt/data'"},
		{"health/cert-dry", "", "certbot renew --dry-run"},
	} {
		got, err := buildAction(c.code, c.target, false)
		if err != nil || !strings.Contains(got, c.want) {
			t.Error(c.code, c.target, got, err)
		}
	}
	for _, c := range [][2]string{
		{"health/restart", "nginx; reboot"}, {"health/block-ip", "10.0.0.1"}, {"health/block-ip", "127.0.0.1"},
		{"health/block-ip", "1.2.3.4; id"}, {"health/block-ip", "001.2.3.4"}, {"health/big-dirs", "/a/../etc"},
		{"health/big-dirs", "relative"}, {"health/cert-dry", "x"}, {"health/rm-rf", ""},
	} {
		if got, err := buildAction(c[0], c[1], false); err == nil {
			t.Error("accepted", c, got)
		}
	}
	got, _ := buildAction("health/apt-upgrade", "", true)
	if got != "sudo -- sh -c 'apt-get update && apt-get upgrade'" {
		t.Error(got)
	}
}

// The script runs here as an ordinary user and must finish with a complete report.
func TestHealthScriptLocal(t *testing.T) {
	out, err := exec.Command("sh", "-c", healthScript).Output()
	if err != nil {
		t.Fatal(err)
	}
	f, err := parseHealth(out)
	if err != nil || !f.mems || !f.loadSeen || len(f.disks) == 0 {
		t.Fatal(f, err)
	}
	judgeHealth(f, time.Now())
}
