#!/bin/sh
# Prints the licenses of everything compiled into or bundled with BluShell:
# the Go runtime, every Go module in the Linux and Windows builds, and the
# JavaScript libraries in ui/vendor. Fails when a module has no license file.
set -eu
cd "$(dirname "$0")/.."

section() {
  printf '\n%s\n%s\n\n' "$1" "--------------------------------------------------------------------------------"
}

modules() {
  GOOS=linux CGO_ENABLED=1 go list -deps -tags 'desktop production webkit2_41' \
    -f '{{with .Module}}{{if not .Main}}{{.Path}}@{{.Version}}{{end}}{{end}}' .
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go list -deps -tags 'desktop production' \
    -f '{{with .Module}}{{if not .Main}}{{.Path}}@{{.Version}}{{end}}{{end}}' .
}

echo "BluShell includes the following third-party software. Each is used under"
echo "the license that follows its name."

section "Go standard library and runtime ($(go env GOVERSION))"
cat "$(go env GOROOT)/LICENSE"

for module in $(modules | sort -u); do
  dir=$(go list -m -f '{{.Dir}}' "${module%@*}")
  files=$(find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' -o -name PATENTS \) | sort)
  if [ -z "$files" ]; then
    echo "notices.sh: no license file in $module ($dir)" >&2
    exit 1
  fi
  section "$module"
  for f in $files; do
    cat "$f"
    echo
  done
done

for f in ui/vendor/xterm-LICENSE.txt:xterm.js \
         ui/vendor/addon-fit-LICENSE.txt:@xterm/addon-fit \
         ui/vendor/codemirror/LICENSE:CodeMirror \
         ui/vendor/diff-LICENSE.txt:jsdiff; do
  section "${f#*:} (ui/vendor)"
  cat "${f%%:*}"
done
