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
	if err := d.FileAction("mkdir", sub, ""); err != nil {
		t.Fatal(err)
	}
	name := "hello ทดสอบ.txt"
	local := filepath.Join(dir, name)
	if err := os.WriteFile(local, []byte("สวัสดี"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.upload(local, sub); err != nil {
		t.Fatal(err)
	}
	session := d.files.current.Load()
	if _, err := d.upload(local, sub); err == nil {
		t.Fatal("overwrote existing file")
	}
	if err := d.FileAction("remove", sub, ""); err == nil {
		t.Fatal("removed non-empty folder")
	}
	// A refused operation keeps the SFTP session instead of reconnecting.
	if session == nil || d.files.current.Load() != session {
		t.Fatal("SFTP session dropped after an ordinary error")
	}
	folder, err := d.Files(sub)
	if err != nil || len(folder.Entries) != 1 || folder.Entries[0].Name != name {
		t.Fatal(err, folder)
	}
	remote := sub + "/" + name
	if err = d.FileAction("rename", remote, "../escape"); err == nil {
		t.Fatal("accepted traversal")
	}
	if err = d.FileAction("rename", remote, "copy"); err != nil {
		t.Fatal(err)
	}
	remote = sub + "/copy"
	if text, err := d.ReadText(remote); err != nil || text != "สวัสดี" {
		t.Fatal(err, text)
	}
	if err = d.FileAction("chmod", remote, "640"); err != nil {
		t.Fatal(err)
	}
	if err = d.download(remote, local); err == nil {
		t.Fatal("overwrote local file")
	}
	if err = d.download(remote, dir+"/copy"); err != nil {
		t.Fatal(err)
	}
	if err = d.FileAction("remove", remote, ""); err != nil {
		t.Fatal(err)
	}
	// Concurrent writes must still produce the exact bytes, in order.
	blob := make([]byte, 5<<20+12345)
	rand.Read(blob)
	bulk := filepath.Join(dir, "bulk.bin")
	os.WriteFile(bulk, blob, 0600)
	if _, err := d.upload(bulk, sub); err != nil {
		t.Fatal(err)
	}
	if err = d.download(sub+"/bulk.bin", dir+"/bulk.back"); err != nil {
		t.Fatal(err)
	}
	if back, _ := os.ReadFile(dir + "/bulk.back"); !bytes.Equal(back, blob) {
		t.Fatal("transferred file differs")
	}
	if err = d.FileAction("remove", sub+"/bulk.bin", ""); err != nil {
		t.Fatal(err)
	}
	large := strings.Repeat("ก", 90000)
	if err := os.WriteFile(local, []byte(large), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.upload(local, sub); err != nil {
		t.Fatal(err)
	}
	if text, err := d.ReadText(sub + "/" + name); err != nil || !strings.Contains(text, "256 KiB") || strings.ContainsRune(text, '�') {
		t.Fatal("truncated UTF-8 preview", err)
	}
	if err := d.FileAction("remove", sub+"/"+name, ""); err != nil {
		t.Fatal(err)
	}
	if err = d.FileAction("remove", sub, ""); err != nil {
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
