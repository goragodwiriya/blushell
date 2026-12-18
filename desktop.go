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
	ctx      context.Context
	mu       sync.Mutex
	path     string
	selected Profile
	profile  Profile
	key      ssh.Signer
	live     *monitor
}

func (d *Desktop) Inspect(t Target) (string, error) {
	_, fp, err := handshake(Profile{Target: t}, nil)
	return fp, err
}

// Only the OS file chooser supplies a filename. The webview gets the basename.
func (d *Desktop) ChooseKey(p Profile) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	path, err := runtime.OpenFileDialog(d.ctx, runtime.OpenDialogOptions{Title: "เลือก SSH Private Key"})
	if err != nil || path == "" {
		return "", err
	}
	d.path = path
	d.selected = p
	return filepath.Base(path), nil
}

func loadKey(path string) (ssh.Signer, error) {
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
	key, err := ssh.ParsePrivateKey(data)
	var encrypted *ssh.PassphraseMissingError
	if errors.As(err, &encrypted) {
		pub := encrypted.PublicKey
		if pub == nil {
			sidecar, e := os.ReadFile(path + ".pub")
			if e != nil {
				return nil, locked
			}
			pub, _, _, _, e = ssh.ParseAuthorizedKey(sidecar)
			if e != nil {
				return nil, locked
			}
		}
		return localSigner{public: pub}, nil
	}
	if err != nil {
		return nil, errors.New("อ่าน Private Key ไม่ได้ โปรดเลือกไฟล์กุญแจ SSH ในรูปแบบ OpenSSH หรือ PEM")
	}
	return key, nil
}

func (d *Desktop) Connect(p Profile, rememberPath bool) (Snapshot, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.selected != p || d.path == "" {
		file, err := d.restoreKey(p)
		if err != nil {
			return Snapshot{}, err
		}
		if file == "" {
			return Snapshot{}, errors.New("กรุณาเลือกกุญแจของเครื่องนี้")
		}
	}
	key, err := loadKey(d.path)
	if err != nil {
		return Snapshot{}, err
	}
	v, conn, err := readServer(p, key)
	if err == nil {
		if rememberPath {
			if saveKeyPath(p, d.path) != nil {
				v.Warning = "เชื่อมต่อได้ แต่บันทึกตำแหน่งไฟล์ไม่ได้"
			}
		}
		d.stop()
		d.live = &monitor{conn: conn}
		d.key = key
		d.profile = p
		d.path = ""
		d.selected = Profile{}
	}
	return v, err
}

func (d *Desktop) Refresh() (Snapshot, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stop()
	v, c, err := readServer(d.profile, d.key)
	if err == nil {
		c.Close()
	}
	return v, err
}

func (d *Desktop) Disconnect() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stop()
	d.key = nil
	d.path = ""
	d.selected = Profile{}
	d.profile = Profile{}
}
