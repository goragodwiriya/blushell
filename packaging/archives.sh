#!/bin/sh
# Packs the Linux binary and the Windows program with their licenses:
# dist/blushell_linux_amd64.tar.gz and dist/BluShell_windows_amd64.zip.
# Files are staged outside the source tree so they carry plain permissions.
set -eu
cd "$(dirname "$0")/.."
for f in dist/blushell dist/BluShell.exe dist/THIRD_PARTY_NOTICES.txt; do
  test -s "$f" || { echo "archives.sh: $f is missing, run make linux windows notices" >&2; exit 1; }
done
: "${SOURCE_DATE_EPOCH:=$(git log -1 --format=%ct 2>/dev/null || date +%s)}"
out=$(pwd)/dist
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir -m755 "$work/blushell" "$work/BluShell"
install -m755 dist/blushell "$work/blushell/blushell"
install -m644 LICENSE dist/THIRD_PARTY_NOTICES.txt packaging/blushell.desktop packaging/blushell.png "$work/blushell/"
tar -C "$work" --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$SOURCE_DATE_EPOCH" \
  -czf "$out/blushell_linux_amd64.tar.gz" blushell

install -m644 dist/BluShell.exe LICENSE dist/THIRD_PARTY_NOTICES.txt "$work/BluShell/"
find "$work/BluShell" -exec touch -d "@$SOURCE_DATE_EPOCH" {} +
rm -f "$out/BluShell_windows_amd64.zip"
(cd "$work" && zip -qrX "$out/BluShell_windows_amd64.zip" BluShell)
