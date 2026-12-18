set -eu
export LC_ALL=C
echo BLUUSERS
# Only the account identifiers, groups, home and shell leave the server.
id -un | awk '{print "SELF:" $1}'
if [ -r /etc/login.defs ]; then
  awk '$1=="UID_MIN" || $1=="UID_MAX" {print $1 ":" $2}' /etc/login.defs
fi
awk -F: '
  FILENAME=="/etc/group" {
    g[$3]=$1
    n=split($4,m,",")
    for(i=1;i<=n;i++)if(m[i]!="")groups[m[i]]=groups[m[i]] "," $1
    next
  }
  NF==7 && $3~/^[0-9]+$/ {
    print "U:" $1 ":" $3 ":" $4 ":" $6 ":" $7 ":" g[$4] groups[$1]
  }
' /etc/group /etc/passwd
who 2>/dev/null | awk 'NF{print "W:" $1}'
db=/var/lib/phpcp/panel.db
if [ -r "$db" ]; then
  query="SELECT 'C:'||hex(u.username)||':'||hex(coalesce(u.system_user,''))||':'||u.service_status||':'||(SELECT count(*) FROM sites s WHERE s.owner_user_id=u.id) FROM users u WHERE u.role='webadmin'"
  customers(){
    if command -v sqlite3 >/dev/null; then
      sqlite3 -batch -init /dev/null -readonly "$db" "$query"
    elif command -v python3 >/dev/null; then
      python3 -I -B -c 'import sys,sqlite3
db=sqlite3.connect("file:"+sys.argv[1]+"?mode=ro",uri=True,timeout=2)
for row in db.execute(sys.argv[2]): print(row[0])' "$db" "$query"
    else
      return 1
    fi
  }
  if rows=$(customers 2>/dev/null); then
    echo PANEL
    if [ -n "$rows" ]; then printf '%s\n' "$rows"; fi
  fi
fi
echo END
