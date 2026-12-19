package main

import (
	"os"
	"strings"
	"testing"
)

func TestEditorLimits(t *testing.T) {
	for _, text := range []string{"\xff", "a\x00", strings.Repeat("ก", editLimit/3+1)} {
		if checkEditText(text) == nil {
			t.Fatal("accepted invalid text")
		}
	}
	if checkEditText(strings.Repeat(" ", editLimit)) != nil {
		t.Fatal("rejected limit")
	}
	d := &Desktop{}
	if _, err := d.OpenEditor("/offline", false); err == nil {
		t.Fatal("opened offline")
	}
}

func testRemoteEditor(t *testing.T, d *Desktop) {
	dir := t.TempDir()
	name := dir + "/hello 'ทดสอบ'.conf"
	original := "\ufeff# เดิม\r\n" + strings.Repeat("a", 256*1024) + "\r\n"
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		body, err := os.ReadFile(name)
		if err != nil || string(body) != want {
			t.Fatal("unexpected file", err)
		}
	}
	write(original)
	if err := os.Chmod(name, 0640); err != nil {
		t.Fatal(err)
	}
	doc, err := d.OpenEditor(name, false)
	if err != nil || doc.Text != original || doc.Revision == "" {
		t.Fatal("open", err)
	}
	if _, err = d.SaveEditor(name, "", "oops", false); err == nil {
		t.Fatal("missing revision")
	}
	if _, err = d.SaveEditor(name, doc.Revision, "bad\x00", false); err == nil {
		t.Fatal("binary save")
	}
	check(original)
	write("external edit")
	if _, err = d.SaveEditor(name, doc.Revision, "oops", false); err == nil {
		t.Fatal("stale revision")
	}
	check("external edit")
	write(original)
	if err = os.Chmod(name, 0400); err != nil {
		t.Fatal(err)
	}
	if _, err = d.SaveEditor(name, doc.Revision, "oops", false); err == nil {
		t.Fatal("mode change")
	}
	readonly, err := d.OpenEditor(name, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.SaveEditor(name, readonly.Revision, "oops", false); err == nil {
		t.Fatal("read-only file")
	}
	if err = os.Chmod(name, 0640); err != nil {
		t.Fatal(err)
	}
	saved, err := d.SaveEditor(name, doc.Revision, "# ใหม่", false)
	if err != nil || len(saved.Versions) != 1 || saved.Revision == doc.Revision {
		t.Fatal("save", err)
	}
	check("# ใหม่")
	st, err := os.Stat(name)
	if err != nil || st.Mode() != 0640 {
		t.Fatal("mode", err)
	}
	id := saved.Versions[0].ID
	if _, err = d.EditorVersion(name+"x", id); err == nil {
		t.Fatal("cross-file backup")
	}
	old, err := d.EditorVersion(name, id)
	if err != nil || old != original {
		t.Fatal("backup", err)
	}
	check("# ใหม่")
	restored, err := d.SaveEditor(name, saved.Revision, old, false)
	if err != nil || len(restored.Versions) != 2 {
		t.Fatal("restore", err)
	}
	check(original)
	for i := 0; i < backupLimit; i++ {
		restored, err = d.SaveEditor(name, restored.Revision, strings.Repeat("x", i), false)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = d.EditorVersion(name, id); err == nil || len(restored.Versions) != backupLimit {
		t.Fatal("history limit")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatal("staging cleanup", err)
	}
	if err = os.Symlink(name, dir+"/link"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{dir + "/link", dir, dir + "/../x"} {
		if _, err = d.OpenEditor(bad, false); err == nil {
			t.Fatal("invalid file", bad)
		}
	}
	for _, bad := range []string{"binary\x00", strings.Repeat("x", editLimit+1)} {
		write(bad)
		if _, err = d.OpenEditor(name, false); err == nil {
			t.Fatal("invalid content")
		}
	}
}
