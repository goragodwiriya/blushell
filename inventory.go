package main

import (
	"encoding/json"
	"errors"
	"strings"
)

// All SQL and shell text originates here, never in a remote row or a form.
// Fetch one category at a time. Deliberately omit passwords and private keys,
// arbitrary command lines, job arguments, mail content and audit payloads.
var inventories = map[string]string{
	"web":       `SELECT json_array(s.primary_domain,u.username,s.php_version,s.status,s.ssl_mode,'BluHost') FROM sites s JOIN users u ON u.id=s.owner_user_id ORDER BY 1`,
	"customers": `SELECT json_array(username,system_user,service_status,quota_domains,quota_databases,quota_emails,disk_quota_mb,date(expiry_at,'unixepoch'),sftp_enabled) FROM users WHERE role='webadmin' ORDER BY username`,
	"dns":       `SELECT json_array(d.domain,d.type,d.www_alias,r.name,r.type,substr(r.value,1,300),r.ttl,r.priority) FROM domains d LEFT JOIN dns_records r ON r.domain_id=d.id ORDER BY d.domain,r.name`,
	"ssl":       `SELECT json_array(domain,issuer,status,date(not_after,'unixepoch'),auto_renew) FROM certificates ORDER BY not_after`,
	"db":        `SELECT json_array(b.db_name,u.username,b.charset,b.size_bytes) FROM databases_ b LEFT JOIN users u ON u.id=b.owner_user_id ORDER BY b.db_name`,
	"mail":      `SELECT json_array(m.local_part||'@'||d.domain,m.enabled,m.quota_mb,d.mail_enabled) FROM mailboxes m JOIN domains d ON d.id=m.domain_id ORDER BY d.domain,m.local_part`,
	"security":  `SELECT json_array(datetime(ts,'unixepoch'),actor_name,action,result) FROM audit_log ORDER BY id DESC`,
	"logs":      `SELECT json_array(s.primary_domain,t.day,t.requests,t.visitors,t.errors_4xx,t.errors_5xx,t.bytes_sent) FROM site_traffic_daily t JOIN sites s ON s.id=t.site_id ORDER BY t.day DESC`,
	"jobs":      `SELECT json_array(name,schedule,enabled,datetime(last_run_at,'unixepoch'),last_status) FROM scheduled_jobs ORDER BY name`,
	"runtime":   "",
	"backup":    "",
}

type Inventory struct {
	Source string
	Rows   [][]any
	More   bool
}

const panelInventory = `db=/var/lib/phpcp/panel.db
if [ -r "$db" ]; then
  query=$(cat <<'SQL'
{{query}} LIMIT 501
SQL
)
  query_panel(){
    if command -v sqlite3 >/dev/null; then
      sqlite3 -batch -init /dev/null -readonly "$db" "$query"
    elif command -v python3 >/dev/null; then
      python3 -I -B -c 'import sys,sqlite3
db=sqlite3.connect("file:"+sys.argv[1]+"?mode=ro",uri=True,timeout=2)
for row in db.execute(sys.argv[2]): print(row[0])' "$db" "$query"
    else return 1; fi
  }
  if rows=$(query_panel 2>/dev/null); then
    echo PANEL
    if [ -n "$rows" ]; then printf '%s\n' "$rows"; fi
  else echo UNAVAILABLE; fi
else echo NO_PANEL; fi
`

// Only files matching our prefix and header are offered as BluShell sites.
const desktopInventory = `for engine in nginx apache2; do
  for file in /etc/"$engine"/sites-available/blu-*.conf; do
    [ -f "$file" ] && [ ! -L "$file" ] && [ -r "$file" ] || continue
    domain=${file##*/blu-}
    domain=${domain%.conf}
    case "$domain" in *[!a-z0-9.-]*) continue;; esac
    first=$(head -n 1 "$file")
    [ "$first" = "# BluShell $domain" ] || [ "$first" = "# BluPanel Desktop $domain" ] || continue
    state=disabled
    if [ -L "/etc/$engine/sites-enabled/blu-$domain.conf" ]; then state=enabled; fi
    printf '["%s","%s",null,"%s",null,"BluShell"]\n' "$domain" "$engine" "$state"
  done
done
`

func inventoryScript(group string) (string, error) {
	query, ok := inventories[group]
	if !ok {
		return "", errors.New("ไม่พบหมวดนี้")
	}
	script := "echo BLUINVENTORY\n"
	if group == "web" {
		script += desktopInventory
	}
	if query != "" {
		script += strings.Replace(panelInventory, "{{query}}", query, 1)
	}
	switch group {
	case "runtime":
		script += `for dir in /etc/php/*; do
  [ -d "$dir" ] || continue
  v=${dir##*/}
  case "$v" in *[!0-9.]*) continue;; esac
  fpm=no; cli=no
  [ ! -d "$dir/fpm" ] || fpm=yes
  [ ! -d "$dir/cli" ] || cli=yes
  printf '["%s","%s","%s"]\n' "$v" "$fpm" "$cli"
done
`
	case "backup":
		script += `for dir in "$HOME"/blu-backups/*; do
  [ -d "$dir" ] && [ ! -L "$dir" ] || continue
  name=${dir##*/}
  case "$name" in *[!a-zA-Z0-9._-]*) continue;; esac
  type=incomplete
  if [ -f "$dir/files.sha256" ]; then type=files; elif [ -f "$dir/database.sha256" ]; then
    if [ -f "$dir/database.pg" ]; then type=PostgreSQL; else type=MariaDB; fi
  fi
  printf '["%s","%s"]\n' "$name" "$type"
done
`
	}
	return script + "echo END\n", nil
}

func parseInventory(data []byte) (Inventory, error) {
	result := Inventory{Source: "system", Rows: [][]any{}}
	_, raw, start := strings.Cut(string(data), "BLUINVENTORY\n")
	if !start || !strings.HasSuffix(raw, "END\n") {
		return Inventory{}, errors.New("อ่านข้อมูลโฮสติ้งไม่ครบ")
	}
	for _, line := range strings.Split(strings.TrimSuffix(raw, "END\n"), "\n") {
		switch line {
		case "":
			continue
		case "PANEL", "NO_PANEL", "UNAVAILABLE":
			result.Source = line
		default:
			var row []any
			if json.Unmarshal([]byte(line), &row) != nil || len(row) == 0 {
				return Inventory{}, errors.New("ข้อมูลโฮสติ้งผิดรูปแบบ")
			}
			if len(result.Rows) == 500 {
				result.More = true
				continue
			}
			result.Rows = append(result.Rows, row)
		}
	}
	return result, nil
}
func (d *Desktop) Hosting(group string) (Inventory, error) {
	script, err := inventoryScript(group)
	if err != nil {
		return Inventory{}, err
	}
	data, err := d.runReport(script)
	if err != nil {
		return Inventory{}, err
	}
	return parseInventory(data)
}
