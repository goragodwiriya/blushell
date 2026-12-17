package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/crypto/ssh"
)

type Desktop struct {
	ctx     context.Context
	mu      sync.Mutex
	path    string
	profile Profile
	key     ssh.Signer
}

func (d *Desktop) Inspect(t Target) (string, error) {
	_, fp, err := handshake(Profile{Target: t}, nil)
	return fp, err
}

// Only the OS file chooser supplies a filename. The webview gets the basename.
func (d *Desktop) ChooseKey() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	path, err := runtime.OpenFileDialog(d.ctx, runtime.OpenDialogOptions{Title: "เลือก SSH Private Key"})
	if err != nil || path == "" {
		return "", err
	}
	d.path = path
	return filepath.Base(path), nil
}

func loadKey(path, pass string) (ssh.Signer, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
		return nil, errors.New("อ่านไฟล์กุญแจไม่ได้")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("เปิดไฟล์กุญแจไม่ได้")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 65537))
	defer clear(data)
	if err != nil || len(data) > 65536 {
		return nil, errors.New("อ่านกุญแจไม่สำเร็จ")
	}
	var key ssh.Signer
	if pass == "" {
		key, err = ssh.ParsePrivateKey(data)
	} else {
		key, err = ssh.ParsePrivateKeyWithPassphrase(data, []byte(pass))
	}
	if err != nil {
		return nil, errors.New("ตรวจสอบไฟล์ Private Key และรหัสปลดล็อกกุญแจ")
	}
	return key, nil
}

func (d *Desktop) Connect(p Profile, pass string) (Snapshot, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	key, err := loadKey(d.path, pass)
	if err != nil {
		return Snapshot{}, err
	}
	v, err := readServer(p, key)
	if err == nil {
		d.key = key
		d.profile = p
		d.path = ""
	}
	return v, err
}

func (d *Desktop) Refresh() (Snapshot, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return readServer(d.profile, d.key)
}

func (d *Desktop) Disconnect() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.key = nil
	d.path = ""
	d.profile = Profile{}
}
