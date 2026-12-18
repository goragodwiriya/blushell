package main

import (
	"strings"
	"testing"
	"time"
)

func TestTextName(t *testing.T) {
	at := time.Date(2026, 12, 18, 20, 45, 0, 0, time.Local)
	for _, c := range []struct{ host, label, want string }{
		{"web1.example.org", "Shell 3", "web1.example.org-Shell-3-20261218-204500.txt"},
		{"", "Shell 1", "Shell-1-20261218-204500.txt"},
		{"2001:db8::1", "../../etc/passwd", "2001db81-etcpasswd-20261218-204500.txt"},
		{"..", "ข้อความ", "20261218-204500.txt"},
	} {
		got := textName(c.host, c.label, at)
		if got != c.want {
			t.Errorf("textName(%q, %q) = %q, want %q", c.host, c.label, got, c.want)
		}
		if !localSafe(got) || strings.ContainsAny(got, `/\:`) {
			t.Errorf("textName(%q, %q) = %q is not a plain filename", c.host, c.label, got)
		}
	}
}
