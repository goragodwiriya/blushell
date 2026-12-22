# The version lives in main.go; ui/index.html must show the same (go test).
VERSION := $(shell sed -n 's/^const version = "\(.*\)"$$/\1/p' main.go)
LINUX_TAGS := desktop production webkit2_41
WINDOWS_TAGS := desktop production

.PHONY: linux windows notices deb release test clean vuln
linux:
	go build -trimpath -buildmode=pie -tags '$(LINUX_TAGS)' -ldflags '-s -w' -o dist/blushell .
windows:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags '$(WINDOWS_TAGS)' -ldflags '-s -w -H windowsgui' -o dist/BluShell.exe .
notices:
	mkdir -p dist
	sh packaging/notices.sh >dist/THIRD_PARTY_NOTICES.txt
deb: linux notices
	sh packaging/deb.sh
# What a GitHub release carries, under names that stay the same between
# versions so releases/latest/download/<name> links keep working.
release: deb windows
	sh packaging/archives.sh
	cd dist && sha256sum blushell_amd64.deb blushell_linux_amd64.tar.gz BluShell_windows_amd64.zip >SHA256SUMS
	@echo "BluShell $(VERSION) in dist/"
test:
	go test ./...
	go vet ./...
	for f in ui/*.js; do node --check "$$f" || exit 1; done
vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...
clean:
	rm -rf dist
