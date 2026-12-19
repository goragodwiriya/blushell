#!/bin/sh
# Builds dist/blushell_amd64.deb from dist/blushell and
# dist/THIRD_PARTY_NOTICES.txt (make linux notices). The version comes from
# main.go; the library dependencies from dpkg-shlibdeps, so build on the
# oldest release the package should install on.
set -eu
cd "$(dirname "$0")/.."

version=$(sed -n 's/^const version = "\(.*\)"$/\1/p' main.go)
test -n "$version" || { echo "deb.sh: no version in main.go" >&2; exit 1; }
for f in dist/blushell dist/THIRD_PARTY_NOTICES.txt; do
  test -s "$f" || { echo "deb.sh: $f is missing, run make linux notices" >&2; exit 1; }
done
: "${SOURCE_DATE_EPOCH:=$(git log -1 --format=%ct 2>/dev/null || date +%s)}"
export SOURCE_DATE_EPOCH

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
root=$work/root
doc=$root/usr/share/doc/blushell

install -Dm755 dist/blushell "$root/usr/bin/blushell"
install -Dm644 packaging/blushell.desktop "$root/usr/share/applications/blushell.desktop"
install -Dm644 packaging/blushell.svg "$root/usr/share/icons/hicolor/scalable/apps/blushell.svg"
install -Dm644 packaging/blushell.png "$root/usr/share/icons/hicolor/256x256/apps/blushell.png"
install -d "$root/usr/share/man/man1" "$doc"
sed -e "s/@VERSION@/$version/" -e "s/@DATE@/$(date -u -d "@$SOURCE_DATE_EPOCH" '+%B %Y')/" packaging/blushell.1 |
  gzip -9n >"$root/usr/share/man/man1/blushell.1.gz"
install -m644 packaging/copyright "$doc/copyright"
gzip -9n <dist/THIRD_PARTY_NOTICES.txt >"$doc/THIRD_PARTY_NOTICES.txt.gz"
cat <<CHANGES | gzip -9n >"$doc/changelog.gz"
blushell ($version) unstable; urgency=medium

  * Release $version:
    https://github.com/goragodwiriya/blushell/releases/tag/v$version

 -- Goragod Wiriya <admin@goragod.com>  $(date -u -R -d "@$SOURCE_DATE_EPOCH")
CHANGES
chmod 644 "$root/usr/share/man/man1/blushell.1.gz" "$doc"/*.gz

# dpkg-shlibdeps reads the package name from a debian/control.
mkdir -p "$work/src/debian"
printf 'Source: blushell\n\nPackage: blushell\nArchitecture: amd64\n' >"$work/src/debian/control"
depends=$(cd "$work/src" && dpkg-shlibdeps -O "$root/usr/bin/blushell" 2>/dev/null | sed -n 's/^shlibs:Depends=//p')
test -n "$depends" || { echo "deb.sh: dpkg-shlibdeps found no dependencies" >&2; exit 1; }

mkdir -p "$root/DEBIAN"
(cd "$root" && find usr -type f -print0 | sort -z | xargs -0 md5sum) >"$root/DEBIAN/md5sums"
size=$(du -s -k --apparent-size "$root/usr" | cut -f1)
cat >"$root/DEBIAN/control" <<CONTROL
Package: blushell
Version: $version
Architecture: amd64
Maintainer: Goragod Wiriya <admin@goragod.com>
Installed-Size: $size
Depends: $depends
Section: net
Priority: optional
Homepage: https://goragodwiriya.github.io/blushell/
Description: desktop SSH client for managing Linux servers (Thai interface)
 BluShell opens terminal tabs, browses and edits files over SFTP (with sudo
 when needed), queues uploads and downloads, forwards ports, follows logs,
 checks server health and manages user accounts, websites and MariaDB
 databases. Nothing needs to be installed on the server: everything runs
 over SSH. It reads PuTTY keys and sessions, ~/.ssh/config and known_hosts,
 and works through jump hosts and two-factor logins.
CONTROL
find "$root" -type d -exec chmod 755 {} +
dpkg-deb --root-owner-group -Zxz --build "$root" dist/blushell_amd64.deb >/dev/null
echo "dist/blushell_amd64.deb ($version)"
