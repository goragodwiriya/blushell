package main

import (
	"os"
	"regexp"
	"testing"
)

// The sidebar shows the version the packages are built with.
func TestVersion(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(version) {
		t.Fatalf("version %q is not MAJOR.MINOR.PATCH", version)
	}
	b, err := os.ReadFile("ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`<small>BluShell · ` + regexp.QuoteMeta(version) + `</small>`).Match(b) {
		t.Fatalf("ui/index.html does not show BluShell · %s", version)
	}
}
