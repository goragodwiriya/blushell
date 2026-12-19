package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The UI receives field names and labels only. Preview and OpenShell both
// rebuild the exact command from the same catalog and validated arguments.
type Operation struct {
	Group, Code, Label, Fields string
	Write, Sudo                bool
	script                     string
}

//go:embed virtualhost.sh
var virtualHost string

const archiveStart = `umask 077
base="$HOME/blu-backups"
mkdir -p -- "$base"
dir=$(mktemp -d "$base/{{name}}.XXXXXXXX")
cd "$dir"
echo "$dir"
`
const verifyArchive = `cd "$HOME/blu-backups/{{backup}}"
test -f files.tar.gz
test -s files.sha256
test "$(sha256sum files.tar.gz | cut -d' ' -f1)" = "$(cat files.sha256)"
echo "SHA256 OK"
tar -tzf files.tar.gz >/dev/null`

var operations = []Operation{
	{"web", "new-static", "สร้างเว็บ Static", "engine domain user", true, true, ""},
	{"web", "new-php", "สร้างเว็บ PHP-FPM", "engine domain user version", true, true, ""},
	{"web", "new-proxy", "สร้าง Reverse Proxy", "engine domain port", true, true, ""},
	{"web", "site-off", "ปิด Virtual Host ของ BluShell", "engine domain", true, true, ""},
	{"web", "site-on", "เปิด Virtual Host ของ BluShell", "engine domain", true, true, ""},
	{"web", "site-alias", "เพิ่มชื่อโดเมนให้เว็บ BluShell", "engine domain alias", true, true, ""},
	{"web", "site-php", "เปลี่ยน PHP เว็บ BluShell", "engine domain version", true, true, ""},
	{"web", "site-port", "เปลี่ยนพอร์ต Reverse Proxy", "engine domain port", true, true, ""},
	{"web", "web-config", "ตรวจค่าทั้งสองเว็บเซิร์ฟเวอร์", "", false, true, `if command -v nginx >/dev/null; then nginx -t; fi
if command -v apache2ctl >/dev/null; then apache2ctl configtest; fi`},
	{"web", "vhost-list", "ดู Virtual Hosts ของ Apache", "", false, true, "apache2ctl -S"},
	{"web", "web-size", "ขนาดโฟลเดอร์เว็บ", "path", false, false, "du -sh -- {{path}}"},
	{"web", "web-logs", "ติดตาม Log เว็บ BluShell", "engine domain", false, true, "tail -n 60 -F /var/log/{{engine}}/blu-{{domain}}.access.log /var/log/{{engine}}/blu-{{domain}}.error.log"},

	{"customers", "customer-add", "สร้างบัญชี Linux แบบ nologin", "user", true, true, `test -x /usr/sbin/nologin
useradd -m -s /usr/sbin/nologin -- {{user}}
passwd -- {{user}}`},
	{"customers", "customer-info", "ข้อมูลบัญชีและกลุ่ม", "user", false, false, "id -- {{user}}\ngetent passwd {{user}} | cut -d: -f1,3,4,6,7"},
	{"customers", "customer-disk", "พื้นที่ใช้จริงใน Home", "user", false, true, `home=$(getent passwd {{user}} | cut -d: -f6)
test -n "$home"
test "$home" != /
du -sh -- "$home"`},
	{"customers", "customer-quota", "โควตา Linux", "user", false, true, "quota -u -s {{user}}"},
	{"customers", "customer-backups", "ชุดสำรองใน Home ของลูกค้า", "user", false, false, `home=$(getent passwd {{user}} | cut -d: -f6)
test -n "$home"
ls -lh -- "$home/backup/"`},
	{"customers", "customer-expiry", "ตั้งวันหมดอายุ Linux", "user date", true, true, `test "$(id -u {{user}})" -ge 1000
test "{{user}}" != "${SUDO_USER:-$(id -un)}"
chage -E {{date}} -- {{user}}`},
	{"customers", "customer-cron", "แก้ Cron ของบัญชี", "user", true, true, "crontab -u {{user}} -e"},
	{"customers", "customer-password", "เปลี่ยนรหัสผ่าน Linux", "user", true, true, "passwd -- {{user}}"},

	{"runtime", "php-versions", "PHP-FPM และ Socket ที่ติดตั้ง", "", false, false, `ls -1 /etc/php/
ls -l /run/php/
systemctl list-units 'php*-fpm.service' --all --no-pager`},
	{"runtime", "php-candidates", "เวอร์ชัน PHP ที่ติดตั้งได้", "", false, false, "apt-cache search '^php[0-9]+[.][0-9]+-fpm$'"},
	{"runtime", "php-add", "ติดตั้ง PHP-FPM และ CLI", "version", true, true, "apt-get install php{{version}}-fpm php{{version}}-cli"},
	{"runtime", "php-modules", "ส่วนขยาย PHP CLI", "version", false, false, "php{{version}} -m"},
	{"runtime", "php-check", "ตรวจการตั้งค่า FPM", "version", false, true, "php-fpm{{version}} -t"},
	{"runtime", "php-reload", "ตรวจแล้วโหลด FPM ใหม่", "version", true, true, "php-fpm{{version}} -t && systemctl reload php{{version}}-fpm.service"},
	{"runtime", "php-ini", "ค่าจำกัดของ PHP-FPM", "version", false, false, "grep -E '^(memory_limit|post_max_size|upload_max_filesize|max_execution_time|max_input_vars)[[:space:]]*=' /etc/php/{{version}}/fpm/php.ini"},
	{"runtime", "php-config", "ตั้งค่าขนาดไฟล์และ RAM ทั้งรุ่น", "version memory upload", true, true, `dir=/etc/php/{{version}}/fpm/conf.d
file="$dir/99-bludesktop.ini"
test ! -L "$file"
tmp=$(mktemp "$dir/.blu.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
had=0
if test -f "$file"; then cp -p "$file" "$tmp"; had=1; else test ! -e "$file"; fi
restore(){ if test "$had" = 1; then mv -f "$tmp" "$file"; else rm -f "$file"; fi; rm -f "$tmp"; }
trap restore EXIT
printf 'memory_limit={{memory}}M\nupload_max_filesize={{upload}}M\npost_max_size=%sM\n' "$(({{upload}}+8))" >"$file"
php-fpm{{version}} -t
systemctl reload php{{version}}-fpm.service
trap - EXIT
rm -f "$tmp"`},

	{"dns", "zone-list", "รายชื่อโซน BIND", "", false, true, "named-checkconf -l"},
	{"dns", "zone-status", "รายละเอียดโซน", "domain", false, true, "rndc zonestatus {{domain}}"},
	{"dns", "zone-test", "ตรวจไฟล์โซน", "domain zone", false, true, "named-checkzone {{domain}} /etc/bind/{{zone}}"},
	{"dns", "zone-apply", "ตรวจและโหลดโซน", "domain zone", true, true, "named-checkzone {{domain}} /etc/bind/{{zone}} && named-checkconf -z && rndc reload {{domain}}"},
	{"dns", "dns-add", "เพิ่ม A / AAAA ใน BIND เครื่องนี้", "domain fqdn ip ttl", true, true, "nsupdate -l <<'DNS'\nzone {{domain}}.\nupdate add {{fqdn}}. {{ttl}} {{rrtype}} {{ip}}\nsend\nDNS"},
	{"dns", "dns-remove", "ลบเฉพาะ A / AAAA ที่ระบุ", "domain fqdn ip", true, true, "nsupdate -l <<'DNS'\nzone {{domain}}.\nupdate delete {{fqdn}}. {{rrtype}} {{ip}}\nsend\nDNS"},
	{"dns", "zone-check", "ตรวจทุกโซน", "", false, true, "named-checkconf -z"},
	{"dns", "zone-query", "ตรวจ DNS จากเครื่องนี้", "domain record", false, false, "dig +noall +answer +time=3 +tries=1 {{domain}} {{record}}"},

	{"ssl", "ssl-list", "ใบรับรอง Certbot", "", false, true, "certbot certificates"},
	{"ssl", "ssl-show", "ข้อมูลใบรับรองในเครื่อง", "domain", false, true, "openssl x509 -in /etc/letsencrypt/live/{{domain}}/cert.pem -noout -subject -issuer -dates -ext subjectAltName"},
	{"ssl", "ssl-issue", "ออกและติดตั้ง HTTPS ด้วย Certbot", "plugin domain", true, true, "certbot --{{plugin}} -d {{domain}}"},
	{"ssl", "ssl-dry", "ทดสอบต่ออายุ", "domain", true, true, "certbot renew --dry-run --cert-name {{domain}}"},
	{"ssl", "ssl-renew", "ต่ออายุเมื่อถึงกำหนด", "domain", true, true, "certbot renew --cert-name {{domain}}"},
	{"ssl", "ssl-timer", "ตั้งเวลาต่ออายุ Certbot", "", true, true, "systemctl enable --now certbot.timer"},

	{"db", "db-sizes", "ฐานและขนาด MariaDB", "", false, true, `mariadb -e "SELECT table_schema,ROUND(SUM(data_length+index_length)/1048576,2) AS MiB FROM information_schema.tables GROUP BY table_schema ORDER BY MiB DESC"`},
	{"db", "db-list", "รายชื่อฐาน MariaDB", "", false, true, "mariadb -e 'SHOW DATABASES'"},
	{"db", "db-new", "สร้างฐาน MariaDB", "database", true, true, "mariadb -e 'CREATE DATABASE {{database}} CHARACTER SET utf8mb4'"},
	{"db", "db-check", "ตรวจตาราง MariaDB", "database", false, true, "mariadb-check --check {{database}}"},
	{"db", "db-grant", "ให้สิทธิ์บัญชี MariaDB เดิม", "database dbuser grant", true, true, `test "$(mariadb -NBe "SELECT COUNT(*) FROM mysql.user WHERE User='{{dbuser}}' AND Host='localhost'")" = 1
mariadb -e "GRANT {{grant}} ON {{database}}.* TO '{{dbuser}}'@'localhost'"`},
	{"db", "db-revoke", "ถอนสิทธิ์ MariaDB ระดับฐาน", "database dbuser grant", true, true, `mariadb -e "REVOKE {{grant}} ON {{database}}.* FROM '{{dbuser}}'@'localhost'"`},
	{"db", "db-grants", "สิทธิ์บัญชี MariaDB", "dbuser", false, true, `mariadb -e "SELECT TABLE_SCHEMA, PRIVILEGE_TYPE FROM information_schema.SCHEMA_PRIVILEGES WHERE GRANTEE=CONCAT(CHAR(39),'{{dbuser}}',CHAR(39),'@',CHAR(39),'localhost',CHAR(39))"`},
	{"db", "pg-list", "รายชื่อฐาน PostgreSQL", "", false, false, "psql -l"},
	{"db", "pg-new", "สร้างฐาน PostgreSQL", "database", true, false, "createdb -- {{database}}"},
	{"db", "pg-info", "ตาราง PostgreSQL", "database", false, false, `psql -X -d {{database}} -c '\dt+'`},

	{"mail", "mail-queue", "คิวส่งออก Postfix", "", false, true, "postqueue -p"},
	{"mail", "mail-retry", "ส่งซ้ำเฉพาะรายการ", "queue", true, true, "postqueue -i {{queue}}"},
	{"mail", "mail-hold", "พักการส่ง", "queue", true, true, "postsuper -h {{queue}}"},
	{"mail", "mail-release", "ปล่อยจากคิวพัก", "queue", true, true, "postsuper -H {{queue}}"},
	{"mail", "mail-check", "ตรวจการตั้งค่าเมล", "", true, true, "postfix check\ndoveconf -n >/dev/null\necho OK"},
	{"mail", "mail-reload", "ตรวจและโหลดเมลใหม่", "", true, true, "postfix check\ndoveconf -n >/dev/null\nsystemctl reload postfix dovecot"},
	{"mail", "mail-quota", "โควตากล่องจดหมาย", "email", false, true, "doveadm quota get -u {{email}}"},
	{"mail", "mail-stats", "เซสชัน Dovecot", "", false, true, "doveadm who"},
	{"mail", "mail-dkim", "ตรวจค่า Rspamd", "", false, true, "rspamadm configtest"},

	{"backup", "files-backup", "สำรองโฟลเดอร์เป็น tar.gz", "path name", true, false, archiveStart + `case "$(realpath "$base")/" in "$(realpath {{path}})/"*) echo 'Backup inside source' >&2; exit 1;; esac
tar -czf files.tar.gz -C {{path}} .
sha256sum files.tar.gz | cut -d' ' -f1 >files.sha256
tar -tzf files.tar.gz >/dev/null
echo OK`},
	{"backup", "files-verify", "ตรวจ SHA256 และไฟล์ tar", "backup", false, false, verifyArchive},
	{"backup", "files-restore", "แตกไฟล์ในโฟลเดอร์ใหม่", "backup", true, false, verifyArchive + `
umask 077
dest=$(mktemp -d "$HOME/blu-restore.XXXXXXXX")
echo "$dest"
tar -xzf files.tar.gz -C "$dest" --no-same-owner --no-same-permissions`},
	{"backup", "db-backup", "สำรอง MariaDB พร้อม SHA256", "database name", true, false, archiveStart + `mariadb-dump --single-transaction --quick --routines --events {{database}} | gzip >database.sql.gz
gzip -t database.sql.gz
sha256sum database.sql.gz | cut -d' ' -f1 >database.sha256
echo OK`},
	{"backup", "db-restore", "กู้ SQL ที่เชื่อถือได้เข้าฐานใหม่", "backup database", true, false, `cd "$HOME/blu-backups/{{backup}}"
test -s database.sha256
test "$(sha256sum database.sql.gz | cut -d' ' -f1)" = "$(cat database.sha256)"
gzip -t database.sql.gz
mariadb -e 'CREATE DATABASE {{database}} CHARACTER SET utf8mb4'
gzip -dc database.sql.gz | mariadb --binary-mode --one-database {{database}}`},
	{"backup", "pg-backup", "สำรอง PostgreSQL", "database name", true, false, archiveStart + `pg_dump -Fc -f database.pg {{database}}
pg_restore -l database.pg >/dev/null
sha256sum database.pg | cut -d' ' -f1 >database.sha256`},
	{"backup", "pg-restore", "กู้ PostgreSQL เข้าฐานใหม่", "backup database", true, false, `cd "$HOME/blu-backups/{{backup}}"
test -s database.sha256
test "$(sha256sum database.pg | cut -d' ' -f1)" = "$(cat database.sha256)"
createdb -- {{database}}
pg_restore --exit-on-error --no-owner -d {{database}} database.pg`},
	{"backup", "backup-list", "ชุดสำรอง BluShell", "", false, false, `du -sh -- "$HOME"/blu-backups/*`},

	{"security", "ssh-test", "ตรวจการตั้งค่า SSH", "", false, true, "sshd -t && echo OK"},
	{"security", "ssh-info", "นโยบาย SSH", "", false, true, "sshd -T | grep -E '^(port|permitrootlogin|passwordauthentication|pubkeyauthentication|maxauthtries|allowusers|allowgroups) '"},
	{"security", "ufw-info", "รายการกฎ UFW", "", false, true, "ufw status numbered"},
	{"security", "ufw-web", "เปิดพอร์ตเว็บ UFW", "webport", true, true, "ufw allow {{webport}}/tcp"},
	{"security", "jail-info", "สถานะ Fail2ban", "", false, true, "fail2ban-client status"},
	{"security", "jail-show", "รายละเอียด Jail", "jail", false, true, "fail2ban-client status {{jail}}"},
	{"security", "jail-reload", "ตรวจและโหลด Fail2ban", "", true, true, "fail2ban-client -t && fail2ban-client reload"},
	{"security", "audit-packages", "ตรวจสถานะแพ็กเกจ", "", false, true, "dpkg --audit"},
	{"security", "integrity", "ตรวจไฟล์แพ็กเกจ Debian", "", false, true, "dpkg --verify"},

	{"logs", "log-open", "ดู 150 บรรทัดล่าสุด", "log", false, true, "tail -n 150 -- /var/log/{{log}}"},
	{"logs", "log-follow", "ติดตาม Log", "log", false, true, "tail -n 40 -F -- /var/log/{{log}}"},
	{"logs", "log-summary", "สรุป HTTP Status 10,000 รายการล่าสุด", "engine domain", false, true, `tail -n 10000 /var/log/{{engine}}/blu-{{domain}}.access.log | awk '$9 ~ /^[0-9][0-9][0-9]$/ {n[$9]++} END {for(k in n)print k,n[k]}' | sort`},
	{"logs", "log-disk", "พื้นที่ Journal", "", false, true, "journalctl --disk-usage"},

	{"jobs", "job-list", "Systemd timers", "", false, false, "systemctl list-timers --all --no-pager"},
	{"jobs", "job-cron", "แก้ไข Cron ของฉัน", "", true, false, "crontab -e"},
	{"jobs", "job-view", "Cron ของระบบ", "", false, true, "ls -l /etc/cron.d/\ncat /etc/crontab"},
	{"jobs", "job-fail", "บริการที่ทำงานผิดพลาด", "", false, false, "systemctl --failed --no-pager"},
	{"jobs", "job-updates", "อัปเดตรายการแพ็กเกจ", "", true, true, "apt-get update"},
	{"jobs", "job-upgrade", "อัปเกรดแพ็กเกจแบบถามก่อน", "", true, true, "apt-get upgrade"},
	{"jobs", "job-reboot-required", "ตรวจว่าต้องรีบูตหรือไม่", "", false, false, `if test -f /var/run/reboot-required; then cat /var/run/reboot-required; else echo "No reboot flag"; fi`},
	{"jobs", "job-hostname", "ตั้งชื่อเครื่อง", "domain", true, true, "hostnamectl set-hostname {{domain}}"},
}

func (d *Desktop) Operations() []Operation { return operations }

var hostLabel = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var policies = map[string]*regexp.Regexp{
	"engine":   regexp.MustCompile("^(nginx|apache2)$"),
	"plugin":   regexp.MustCompile("^(nginx|apache)$"),
	"user":     regexp.MustCompile("^[a-z_][a-z0-9_-]{0,30}$"),
	"dbuser":   regexp.MustCompile("^[A-Za-z][A-Za-z0-9_]{0,30}$"),
	"database": regexp.MustCompile("^[A-Za-z][A-Za-z0-9_]{0,62}$"),
	"version":  regexp.MustCompile("^[5789][.][0-9]{1,2}$"),
	"grant":    regexp.MustCompile("^(SELECT|SELECT,INSERT,UPDATE,DELETE|ALL PRIVILEGES)$"),
	"queue":    regexp.MustCompile("^[A-Za-z0-9]{5,32}$"),
	"record":   regexp.MustCompile("^(A|AAAA|CNAME|TXT|MX|NS|SOA|CAA)$"),
	"zone":     regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9.-]{0,253}$"),
	"webport":  regexp.MustCompile("^(80|443)$"),
	"name":     regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,50}$"),
	"backup":   regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,50}[.][a-zA-Z0-9]{8}$"),
	"jail":     regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$"),
	"path":     regexp.MustCompile("^/[a-zA-Z0-9._/-]{1,1000}$"),
	"log":      regexp.MustCompile("^(auth[.]log|syslog|mail[.]log|ufw[.]log|fail2ban[.]log|mysql/error[.]log|nginx/(access|error)[.]log|apache2/(access|error)[.]log|letsencrypt/letsencrypt[.]log)$"),
}

func hostValue(key, s string) bool {
	switch key {
	case "ip":
		addr, err := netip.ParseAddr(s)
		return err == nil && addr.Zone() == "" && !addr.Is4In6()
	case "ttl":
		n, err := strconv.Atoi(s)
		return err == nil && strconv.Itoa(n) == s && n >= 60 && n <= 86400
	case "domain", "alias", "fqdn":
		if len(s) > 253 || !strings.Contains(s, ".") {
			return false
		}
		for _, label := range strings.Split(s, ".") {
			if !hostLabel.MatchString(label) {
				return false
			}
		}
		return true
	case "email":
		user, domain, ok := strings.Cut(s, "@")
		return ok && regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._+-]{0,63}$").MatchString(user) && hostValue("domain", domain)
	case "date":
		t, e := time.Parse("2006-01-02", s)
		return e == nil && t.After(time.Now())
	case "port", "memory", "upload":
		n, e := strconv.Atoi(s)
		return e == nil && strconv.Itoa(n) == s && n > 0 && n <= 65535
	case "path":
		return validPath(s) && policies[key].MatchString(s)
	}
	p := policies[key]
	return p != nil && p.MatchString(s)
}

func hostingCommand(code, raw string, sudo bool) (string, error) {
	bad := errors.New("ไม่รองรับงานนี้หรือรูปแบบข้อมูลไม่ถูกต้อง")
	var values map[string]string
	if len(raw) > 8192 || json.Unmarshal([]byte(raw), &values) != nil || values == nil {
		return "", bad
	}
	for _, op := range operations {
		if op.Code != code {
			continue
		}
		fields := strings.Fields(op.Fields)
		if len(fields) != len(values) || (sudo && !op.Sudo) {
			return "", bad
		}
		body := op.script
		if body == "" {
			body = "mode=" + code + "\nengine={{engine}}\ndomain={{domain}}\n"
			for _, key := range fields {
				if key == "engine" || key == "domain" {
					continue
				}
				name := key
				if key == "user" {
					name = "owner"
				}
				body += name + "={{" + key + "}}\n"
			}
			body += virtualHost
		}
		for _, key := range fields {
			v := values[key]
			if !hostValue(key, v) {
				return "", fmt.Errorf("ตรวจสอบค่า %s อีกครั้ง", key)
			}
			if key == "database" && (code == "db-grant" || code == "db-revoke") && strings.Contains(v, "_") {
				// MariaDB treats underscores as wildcards in database-level grants.
				return "", errors.New("ให้สิทธิ์ผ่านเมนูนี้ได้เฉพาะชื่อฐานที่ไม่มี _")
			}
			body = strings.ReplaceAll(body, "{{"+key+"}}", v)
		}
		if code == "dns-add" || code == "dns-remove" {
			if values["domain"] != values["fqdn"] && !strings.HasSuffix(values["fqdn"], "."+values["domain"]) {
				return "", errors.New("ชื่อเรคคอร์ดต้องอยู่ในโซนที่เลือก")
			}
			typ := "A"
			if strings.Contains(values["ip"], ":") {
				typ = "AAAA"
			}
			body = strings.ReplaceAll(body, "{{rrtype}}", typ)
		}
		if strings.Contains(body, "{{") {
			return "", bad
		}
		prefix := ""
		if sudo {
			prefix = "sudo -- "
		}
		return prefix + "bash -euo pipefail -c '" + strings.ReplaceAll(body, "'", "'\\''") + "'", nil
	}
	return "", bad
}
