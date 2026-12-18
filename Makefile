.PHONY: linux windows test
linux:
	go build -trimpath -tags 'desktop production webkit2_41' -ldflags '-s -w' -o dist/BluPanelDesktop .
windows:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags 'desktop production' -ldflags '-s -w -H windowsgui' -o dist/BluPanelDesktop.exe .
test:
	go test ./...
	go vet ./...
	for f in ui/*.js; do node --check "$$f" || exit 1; done
