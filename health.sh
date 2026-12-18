# BluPanel Desktop health facts. Read-only: prints facts, changes nothing.
# Root-only checks run when the account is root or the app uses sudo -n.
export LC_ALL=C
t(){ if command -v timeout >/dev/null 2>&1; then timeout 20 "$@"; else "$@"; fi; }
root=0; [ "$(id -u)" = 0 ] && root=1
echo "BLUHEALTH $root"
echo "CPU $(getconf _NPROCESSORS_ONLN 2>/dev/null || nproc 2>/dev/null || echo 1)"
read -r l1 l5 l15 rest < /proc/loadavg && echo "LOAD $l1 $l5 $l15"
awk '/^MemTotal:/{t=$2}/^MemAvailable:/{a=$2}/^SwapTotal:/{st=$2}/^SwapFree:/{sf=$2}END{print "MEM",t,a,st,sf}' /proc/meminfo
skip='-x tmpfs -x devtmpfs -x squashfs -x overlay -x efivarfs -x fuse.snapfuse -x devfs'
df -P -k $skip 2>/dev/null | awk 'NR>1 && $2>0 {print "DISK",$2,$3,$5,$6}'
df -P -i $skip 2>/dev/null | awk 'NR>1 && $2>0 {print "INODE",$5,$6}'
if [ -f /var/run/reboot-required ]; then echo "REBOOT $(head -n 6 /var/run/reboot-required.pkgs 2>/dev/null | tr '\n' ' ')"; fi
if [ -x /usr/lib/update-notifier/apt-check ]; then
  # The counts are the last "updates;security" line on stderr, after any warnings.
  r=$(t /usr/lib/update-notifier/apt-check 2>&1 >/dev/null | grep -E '^[0-9]+;[0-9]+$' | tail -n 1)
  [ -z "$r" ] || echo "UPDATES ${r%;*} ${r#*;}"
elif command -v apt >/dev/null 2>&1; then
  l=$(t apt list --upgradable 2>/dev/null)
  echo "UPDATES $(printf '%s\n' "$l" | grep -c upgradable) $(printf '%s\n' "$l" | grep -c -- '-security')"
fi
if command -v timedatectl >/dev/null 2>&1; then
  s=$(timedatectl show -p NTPSynchronized --value 2>/dev/null) && echo "NTP $s $(timedatectl show -p NTP --value 2>/dev/null)"
fi
if command -v systemctl >/dev/null 2>&1; then
  echo FAILCHECK
  systemctl list-units --state=failed --no-legend --plain --no-pager 2>/dev/null | awk '{print $1}' | head -n 20 | while read -r u; do
    case "$u" in ''|*[!A-Za-z0-9_.:@-]*) continue;; esac
    echo "FAILED $u"
    journalctl -u "$u" -n 4 -o cat --no-pager -q 2>/dev/null | tail -n 4 | while IFS= read -r m; do echo "FAILLOG $u $m"; done
  done
fi
if command -v journalctl >/dev/null 2>&1; then
  echo "OOM $(journalctl -k --since -24h --no-pager -q 2>/dev/null | grep -c -i -E 'out of memory|oom-kill')"
  [ ! -d /var/log/journal ] || echo "JOURNAL $(du -sk /var/log/journal 2>/dev/null | awk '{print $1*1024}')"
fi
if [ "$root" = 1 ]; then
  echo WEBCHECK
  if command -v nginx >/dev/null 2>&1; then
    if out=$(t nginx -t 2>&1); then echo 'WEBCONF nginx ok'; else echo 'WEBCONF nginx fail'; printf '%s\n' "$out" | grep -v 'test failed' | tail -n 3 | while IFS= read -r m; do echo "WEBERR nginx $m"; done; fi
  fi
  a=$(command -v apache2ctl || command -v apachectl)
  if [ -n "$a" ]; then
    if out=$(t "$a" configtest 2>&1); then echo 'WEBCONF apache ok'; else echo 'WEBCONF apache fail'; printf '%s\n' "$out" | tail -n 3 | while IFS= read -r m; do echo "WEBERR apache $m"; done; fi
  fi
  if command -v openssl >/dev/null 2>&1 && [ -d /etc/letsencrypt/live ]; then
    echo CERTCHECK
    for c in /etc/letsencrypt/live/*/cert.pem; do
      [ -f "$c" ] || continue
      d=${c%/cert.pem}; d=${d##*/}
      e=$(openssl x509 -enddate -noout -in "$c" 2>/dev/null | cut -d= -f2)
      [ -z "$e" ] || echo "CERT $d $e"
    done
  fi
  s=$(command -v sshd || echo /usr/sbin/sshd)
  if [ -x "$s" ]; then
    echo SSHDCHECK
    t "$s" -T 2>/dev/null | awk '$1=="permitrootlogin"||$1=="passwordauthentication"{print "SSHD",$1,$2}'
  fi
fi
if command -v ufw >/dev/null 2>&1; then
  if [ "$root" = 1 ]; then s=$(ufw status 2>/dev/null | head -n 1); echo "UFW ${s#Status: }"; else echo 'UFW unknown'; fi
else echo 'UFW none'; fi
if command -v fail2ban-client >/dev/null 2>&1 || [ -d /etc/fail2ban ]; then s=$(systemctl is-active fail2ban 2>/dev/null | head -n 1); echo "F2B ${s:-inactive}"; else echo 'F2B none'; fi
# Web scanners: 401/403/404/444 per client address in recent access log lines.
logs='/var/log/nginx/*access*.log /var/log/apache2/*access*.log /home/*/logs/*/access.log /home/*/domains/*/logs/access.log'
n=0
for f in $logs; do [ -f "$f" ] && [ ! -L "$f" ] && [ -r "$f" ] && n=$((n+1)); done
echo "SCANLOGS $n"
for f in $logs; do
  [ -f "$f" ] && [ ! -L "$f" ] && [ -r "$f" ] || continue
  tail -n 5000 -- "$f" 2>/dev/null
done | awk '$9 ~ /^(401|403|404|444)$/ {n[$1]++} END {for (ip in n) if (n[ip] >= 100) print "SCAN", ip, n[ip]}' | sort -k3,3nr | head -n 8
echo END
