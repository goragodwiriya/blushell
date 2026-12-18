#!/bin/sh
# Local fixture, runs the same read-only query against a temporary database.
set -eu
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
sqlite3 "$dir/panel.db" <<'SQL'
CREATE TABLE users(id, username, system_user, role, service_status);
CREATE TABLE sites(owner_user_id);
INSERT INTO users VALUES(1,'shop','hosted','webadmin','active'),(2,'waiting',NULL,'webadmin','expired'),(3,'ops',NULL,'superadmin','active');
INSERT INTO sites VALUES(1),(1);
SQL
sed "s|^db=/var/lib/phpcp/panel.db|db=$dir/panel.db|" accounts.sh > "$dir/read.sh"
before=$(sha256sum "$dir/panel.db")
sh "$dir/read.sh" | grep '^C:' > "$dir/customers"
grep -qx 'C:73686F70:686F73746564:active:2' "$dir/customers"
grep -qx 'C:77616974696E67::expired:0' "$dir/customers"
test "$(wc -l < "$dir/customers")" -eq 2
test "$before" = "$(sha256sum "$dir/panel.db")"
echo "Customer source OK"
