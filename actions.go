package main

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Only the interactive PTY accepts free-form input. UI actions use fixed
// commands with narrow argument formats. No invocation uses a local shell.
var reports = map[string]string{
	"space": "df -hT", "inodes": "df -hi", "volumes": "lsblk -f",
	"hardware": "lscpu", "memory": "free -h", "traffic": "ip -s link",
	"routes": "ip route show", "addresses": "ip -brief address", "time": "timedatectl",
	"sessions": "who -a", "logins": "last -n 25", "errors": "journalctl -p err -n 100 --no-pager",
	"follow": "journalctl -f -n 40", "failed": "systemctl --failed --no-pager",
	"timers": "systemctl list-timers --all --no-pager", "jobs": "crontab -l", "edit-cron": "crontab -e",
	"versions": "for app in php node python3 go java dotnet ruby rustc docker podman nginx apache2 mariadb psql; do command -v \"$app\" || :; done",
	"docker":   "docker ps -a", "containers": "podman ps -a", "nginx": "nginx -t",
	"apache": "apachectl configtest", "certs": "certbot certificates", "firewall": "ufw status verbose",
	"packages": "if command -v apt >/dev/null; then apt list --upgradable; elif command -v dnf >/dev/null; then dnf check-update; else echo 'No apt/dnf'; fi",
	"top":      "top", "php": "php -v", "mysql": "mariadb", "postgres": "psql",
}
var unitPattern = regexp.MustCompile(`^[A-Za-z0-9_@][A-Za-z0-9_.:@-]{0,250}\.service$`)
var accountPattern = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,30}[$]?$`)

func buildAction(action, target string, elevate bool) (string, error) {
	bad := errors.New("คำสั่งหรือชื่อเป้าหมายนี้ไม่รองรับในโหมด UI")
	prefix := ""
	if elevate {
		prefix = "sudo -- "
	}
	if strings.HasPrefix(action, "health/") {
		return healthCommand(strings.TrimPrefix(action, "health/"), target, elevate)
	}
	if strings.HasPrefix(action, "host/") {
		return hostingCommand(strings.TrimPrefix(action, "host/"), target, elevate)
	}
	if action == "" {
		return "", nil
	}
	if cmd, ok := reports[action]; ok {
		if elevate {
			switch action {
			case "nginx", "apache", "certs", "firewall", "errors", "follow", "logins":
			default:
				return "", bad
			}
		}
		return prefix + cmd, nil
	}
	switch action {
	case "start", "stop", "restart", "reload", "enable", "disable", "status", "logs", "tail":
		if !unitPattern.MatchString(target) {
			return "", bad
		}
		if action == "logs" || action == "tail" {
			flags := "-n 150 --no-pager"
			if action == "tail" {
				flags = "-n 30 -f"
			}
			return prefix + "journalctl " + flags + " -u " + target, nil
		}
		return prefix + "systemctl --no-pager " + action + " -- " + target, nil
	case "id", "passwd", "create-user", "lock", "unlock", "expiry", "user-jobs":
		if !accountPattern.MatchString(target) {
			return "", bad
		}
		if (action == "lock" || action == "unlock") && target == "root" {
			return "", bad
		}
		template := map[string]string{"id": "id -- ", "passwd": "passwd -- ", "create-user": "useradd -m -- ", "lock": "usermod -L -- ", "unlock": "usermod -U -- ", "expiry": "chage -l -- ", "user-jobs": "crontab -l -u "}
		return prefix + template[action] + target, nil
	case "process", "terminate":
		n, err := strconv.Atoi(target)
		if err != nil || n <= 0 || strconv.Itoa(n) != target {
			return "", bad
		}
		if action == "process" {
			return prefix + "ps -p " + target + " -o pid,user,ppid,stat,etime,pcpu,pmem,comm", nil
		}
		if n == 1 {
			return "", bad
		}
		return prefix + "/bin/kill -TERM -- " + target, nil
	case "edit":
		if elevate || !validPath(target) || strings.ContainsAny(target, "!") {
			return "", bad
		}
		return prefix + "vi -- '" + strings.ReplaceAll(target, "'", "'\\''") + "'", nil
	}
	return "", bad
}
func (d *Desktop) Preview(action, target string, elevate bool) (string, error) {
	return buildAction(action, target, elevate)
}

// Only probe the fixed report dependencies, never execute the reports here.
func (d *Desktop) Tools() (map[string]bool, error) {
	var script strings.Builder
	script.WriteString("for cmd in apt dnf")
	for code, cmd := range reports {
		if code != "versions" && code != "packages" {
			script.WriteString(" " + strings.Fields(cmd)[0])
		}
	}
	script.WriteString("; do if command -v \"$cmd\" >/dev/null 2>&1; then echo \"$cmd\"; fi; done\n")
	out, err := d.runReport(script.String())
	if err != nil {
		return nil, errors.New("ตรวจคำสั่งไม่ได้ ต้องใช้ sh บนเซิร์ฟเวอร์")
	}
	found := make(map[string]bool)
	for _, name := range strings.Fields(string(out)) {
		found[name] = true
	}
	result := make(map[string]bool)
	for code, cmd := range reports {
		result[code] = found[strings.Fields(cmd)[0]]
	}
	result["versions"] = true // Uses only shell built-ins.
	result["packages"] = found["apt"] || found["dnf"]
	return result, nil
}
