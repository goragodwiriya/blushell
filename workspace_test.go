package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testRemoteFiles(t *testing.T, d *Desktop) {
	dir := t.TempDir()
	sub := dir + "/folder"
	if err := d.FileAction("mkdir", sub, "", false); err != nil {
		t.Fatal(err)
	}
	name := "hello ทดสอบ.txt"
	local := filepath.Join(dir, name)
	if err := os.WriteFile(local, []byte("สวัสดี"), 0600); err != nil {
		t.Fatal(err)
	}
	upload := func(dir string, overwrite bool, paths ...string) Transfer {
		t.Helper()
		if _, err := d.queueUpload(dir, paths, overwrite); err != nil {
			t.Fatal(err)
		}
		return lastTransfer(t, d)
	}
	download := func(dir, name, local string, overwrite bool) Transfer {
		t.Helper()
		if _, err := d.queueDownload(dir, []string{name}, "", local, overwrite); err != nil {
			t.Fatal(err)
		}
		return lastTransfer(t, d)
	}
	if b := upload(sub, false, local); b.State != "done" || b.Files != 1 || b.Moved != int64(len("สวัสดี")) {
		t.Fatal("upload", b)
	}
	session := d.files.current.Load()
	// The same name again is skipped unless overwrite was chosen.
	os.WriteFile(local, []byte("changed"), 0600)
	if b := upload(sub, false, local); b.State != "done" || b.Skipped != 1 {
		t.Fatal("overwrote existing file", b)
	}
	if err := d.FileAction("remove", sub, "", false); err == nil {
		t.Fatal("removed non-empty folder")
	}
	// A refused operation keeps the SFTP session instead of reconnecting.
	if session == nil || d.files.current.Load() != session {
		t.Fatal("SFTP session dropped after an ordinary error")
	}
	folder, err := d.Files(sub, false)
	if err != nil || len(folder.Entries) != 1 || folder.Entries[0].Name != name || folder.Entries[0].Mode != "-rw-------" {
		t.Fatal(err, folder)
	}
	remote := sub + "/" + name
	if err = d.FileAction("rename", remote, "../escape", false); err == nil {
		t.Fatal("accepted traversal")
	}
	if err = d.FileAction("rename", remote, "copy", false); err != nil {
		t.Fatal(err)
	}
	remote = sub + "/copy"
	if text, err := d.ReadText(remote, false); err != nil || text != "สวัสดี" {
		t.Fatal(err, text)
	}
	if err = d.FileAction("chmod", remote, "640", false); err != nil {
		t.Fatal(err)
	}
	// Overwriting replaces the content and keeps the replaced file's mode.
	replacement := filepath.Join(t.TempDir(), "copy")
	os.WriteFile(replacement, []byte("ใหม่"), 0600)
	if b := upload(sub, true, replacement); b.State != "done" || b.Skipped != 0 {
		t.Fatal("overwrite", b)
	}
	if text, _ := d.ReadText(remote, false); text != "ใหม่" {
		t.Fatal("overwrite content", text)
	}
	if folder, _ = d.Files(sub, false); len(folder.Entries) != 1 || folder.Entries[0].Mode != "-rw-r-----" {
		t.Fatal("overwrite mode", folder)
	}
	if b := download(sub, "copy", local, false); b.Skipped != 1 {
		t.Fatal("overwrote local file", b)
	}
	if b, _ := os.ReadFile(local); string(b) != "changed" {
		t.Fatal("local file changed")
	}
	if b := download(sub, "copy", dir+"/copy", false); b.State != "done" || b.Skipped != 0 {
		t.Fatal("download", b)
	}
	if b, _ := os.ReadFile(dir + "/copy"); string(b) != "ใหม่" {
		t.Fatal("downloaded content", string(b))
	}
	if b := download(sub, "copy", local, true); b.State != "done" {
		t.Fatal("local overwrite", b)
	}
	if b, _ := os.ReadFile(local); string(b) != "ใหม่" {
		t.Fatal("local overwrite content", string(b))
	}
	if err = d.FileAction("remove", remote, "", false); err != nil {
		t.Fatal(err)
	}
	// Concurrent writes must still produce the exact bytes, in order.
	blob := make([]byte, 5<<20+12345)
	rand.Read(blob)
	bulk := filepath.Join(dir, "bulk.bin")
	os.WriteFile(bulk, blob, 0600)
	if b := upload(sub, false, bulk); b.State != "done" || b.Moved != int64(len(blob)) || b.Done != b.Bytes {
		t.Fatal("bulk upload", b)
	}
	if b := download(sub, "bulk.bin", dir+"/bulk.back", false); b.State != "done" {
		t.Fatal("bulk download", b)
	}
	if back, _ := os.ReadFile(dir + "/bulk.back"); !bytes.Equal(back, blob) {
		t.Fatal("transferred file differs")
	}
	if err = d.FileAction("remove", sub+"/bulk.bin", "", false); err != nil {
		t.Fatal(err)
	}
	large := strings.Repeat("ก", 90000)
	if err := os.WriteFile(local, []byte(large), 0600); err != nil {
		t.Fatal(err)
	}
	if b := upload(sub, false, local); b.State != "done" {
		t.Fatal(b)
	}
	if text, err := d.ReadText(sub+"/"+name, false); err != nil || !strings.Contains(text, "256 KiB") || strings.ContainsRune(text, '�') {
		t.Fatal("truncated UTF-8 preview", err)
	}
	if err := d.FileAction("remove", sub+"/"+name, "", false); err != nil {
		t.Fatal(err)
	}
	if err = d.FileAction("remove", sub, "", false); err != nil {
		t.Fatal(err)
	}
}
func testRemotePTY(t *testing.T, d *Desktop) {
	id, err := d.OpenShell(80, 25, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	defer d.CloseShell(id)
	if err = d.ResizeShell(id, 97, 31); err != nil {
		t.Fatal(err)
	}
	if err = d.ShellWrite(id, base64.StdEncoding.EncodeToString([]byte("stty size; printf 'works_%s\\n' 'tty'; exit\r"))); err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for {
		out, err := d.ShellRead(id)
		if err != nil {
			t.Fatal(err)
		}
		if out == "" {
			break
		}
		buf, _ := base64.StdEncoding.DecodeString(out)
		text.Write(buf)
	}
	if !strings.Contains(text.String(), "31 97") || !strings.Contains(text.String(), "works_tty") {
		t.Fatal("PTY did not return resized output")
	}
}
func testReports(t *testing.T, d *Desktop) {
	inventory, err := d.Hosting("runtime")
	if err != nil || inventory.Source != "system" {
		t.Fatal(err)
	}
	idHost, err := d.OpenShell(80, 25, "host/job-reboot-required", "{}", false)
	if err != nil {
		t.Fatal(err)
	}
	defer d.CloseShell(idHost)
	if b, err := d.ShellRead(idHost); err != nil || b == "" {
		t.Fatal(err)
	}
	tools, err := d.Tools()
	if err != nil || !tools["space"] || !tools["versions"] || len(tools) != len(reports) {
		t.Fatal(tools, err)
	}
	id, err := d.OpenShell(80, 25, "space", "", false)
	if err != nil {
		t.Fatal(err)
	}
	defer d.CloseShell(id)
	d.Pause()
	var total int
	for {
		out, err := d.ShellRead(id)
		if err != nil {
			t.Fatal(err)
		}
		if out == "" {
			break
		}
		total += len(out)
	}
	if total == 0 {
		t.Fatal("no output from df")
	}
}
func TestActions(t *testing.T) {
	if cmd, err := buildAction("edit", "/tmp/a'b.txt", false); err != nil || cmd != `vi -- '/tmp/a'\''b.txt'` {
		t.Fatal(cmd, err)
	}

	for _, pair := range [][2]string{{"start", "x.service;id"}, {"logs", "*"}, {"create-user", "a b"}, {"terminate", "-1"}, {"terminate", "1"}, {"lock", "root"}, {"unknown", "foo"}} {
		if _, err := buildAction(pair[0], pair[1], true); err == nil {
			t.Fatal(pair)
		}
	}
	if cmd, err := buildAction("restart", "nginx.service", true); err != nil || cmd != "sudo -- systemctl --no-pager restart -- nginx.service" {
		t.Fatal(cmd, err)
	}
}
