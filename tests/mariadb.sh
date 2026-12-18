#!/bin/sh
# Starts a throwaway MariaDB under the current user (no network, private
# socket) and runs the database tests against it. The system server is untouched.
set -eu
[ "$(id -u)" != 0 ] || exit 1
command -v mariadbd >/dev/null && command -v mariadb-install-db >/dev/null || { echo 'MariaDB server not installed: skipped'; exit 0; }
dir=$(mktemp -d "${TMPDIR:-/tmp}/blu-mariadb.XXXXXXXX")
trap 'if [ -n "${pid:-}" ]; then kill "$pid" 2>/dev/null; wait "$pid" 2>/dev/null || true; fi; rm -rf "$dir"' EXIT
mariadb-install-db --no-defaults --datadir="$dir/data" --auth-root-authentication-method=socket --skip-test-db >"$dir/install.log" 2>&1
mariadbd --no-defaults --datadir="$dir/data" --socket="$dir/sock" --skip-networking --pid-file="$dir/pid" --log-error="$dir/error.log" &
pid=$!
i=0
until [ -S "$dir/sock" ] && mariadb --no-defaults --socket="$dir/sock" -e 'SELECT 1' >/dev/null 2>&1; do
  i=$((i+1)); [ "$i" -lt 60 ] || { cat "$dir/error.log"; exit 1; }; sleep 0.5
done
BLU_TEST_MARIADB="$dir/sock" go test -count=1 -run 'TestMariaDB' -v . | grep -E '^(---|PASS|FAIL|ok|\s+\S+_test.go)'
