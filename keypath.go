package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Keep file paths on the native side. A host key change, a different user
// or a different port must never silently reuse a file selection.
func keyRecord(p Profile) (string, error) {
	root, err := os.UserConfigDir()
	if err != nil || !p.Target.valid() || p.Fingerprint == "" {
		return "", errors.New("ไม่พบที่ตั้งสำหรับบันทึกโปรไฟล์")
	}
	id := fmt.Sprintf("%s\x00%d\x00%s\x00%s", p.Target.Host, p.Target.Port, p.Target.User, p.Fingerprint)
	return filepath.Join(root, "BluPanelDesktop", "key-paths", fmt.Sprintf("%x", sha256.Sum256([]byte(id)))), nil
}

func saveKeyPath(p Profile, path string) error {
	name, err := keyRecord(p)
	if err != nil {
		return err
	}
	return writePrivate(name, []byte(path))
}

func writePrivate(name string, data []byte) error {
	var err error
	dir := filepath.Dir(name)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".path-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	err = f.Close()
	if writeErr != nil {
		return writeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}

// ForgetKey removes only BluPanel's reference. Never delete the SSH key itself.
func (d *Desktop) ForgetKey(p Profile) error {
	name, err := keyRecord(p)
	if err != nil {
		return err
	}
	if err = os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("ลบตำแหน่งไฟล์ที่จำไว้ไม่ได้")
	}
	return nil
}

func (d *Desktop) SavedKey(p Profile) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.restoreKey(p)
}
func (d *Desktop) restoreKey(p Profile) (string, error) {
	d.path = ""
	d.selected = Profile{}
	name, err := keyRecord(p)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", errors.New("อ่านตำแหน่งกุญแจที่บันทึกไว้ไม่ได้ กรุณาเลือกไฟล์ใหม่")
	}
	path := string(b)
	info, err := os.Stat(path)
	if err != nil || !filepath.IsAbs(path) || !info.Mode().IsRegular() {
		return "", errors.New("ไม่พบไฟล์ Private Key เดิม กรุณาเลือกไฟล์ใหม่")
	}
	d.path = path
	d.selected = p
	return filepath.Base(path), nil
}

type SavedProfile struct {
	Target        Target
	Fingerprint   string
	RememberKey   bool     `json:"rememberKey"`
	PasswordLogin bool     `json:"passwordLogin"`
	Direct        bool     `json:"direct"`
	Customers     []string `json:"customers"`
	// Opened automatically after each login to this server.
	Tunnels []TunnelSpec `json:"tunnels,omitempty"`
}

func profileFile() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "BluPanelDesktop", "profiles.json"), nil
}

// Import existing WebView metadata once. Never accept key paths from JS.
func (d *Desktop) Profiles(legacy []SavedProfile) ([]SavedProfile, error) {
	name, err := profileFile()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		if len(legacy) > 0 {
			if err = d.SaveProfiles(legacy); err != nil {
				return nil, err
			}
		}
		return legacy, nil
	}
	if err != nil {
		return nil, err
	}
	var list []SavedProfile
	if err = json.Unmarshal(b, &list); err != nil {
		return nil, errors.New("อ่านโปรไฟล์ที่บันทึกไว้ไม่ได้")
	}
	return list, nil
}
func (d *Desktop) SaveProfiles(list []SavedProfile) error {
	name, err := profileFile()
	if err != nil {
		return err
	}
	for _, p := range list {
		if !p.Target.valid() || p.Fingerprint == "" || len(p.Tunnels) > tunnelLimit {
			return errors.New("ข้อมูลโปรไฟล์ไม่ถูกต้อง")
		}
		for _, t := range p.Tunnels {
			if t.valid() != nil {
				return errors.New("ข้อมูล Port forwarding ในโปรไฟล์ไม่ถูกต้อง")
			}
		}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return writePrivate(name, b)
}
