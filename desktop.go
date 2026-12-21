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
	ctx       context.Context
	mu        sync.Mutex
	path      string
	selected  Profile
	profile   Profile
	access    *access // How features reach the server; nil when disconnected.
	prompts   prompts
	shells    terminals
	files     fileSession
	live      *monitor
	fleet     watchGroup
	logs      logSession
	tunnels   tunnelSession
	transfers transferQueue
	sizes     sizeRun
	dropped   droppedFiles
	imports   importSet
	epoch     uint64 // Changes on every login reset; stale log transports are refused.
}

// Only the OS file chooser supplies a filename. The webview gets the basename.
func (d *Desktop) ChooseKey(p Profile) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	path, err := runtime.OpenFileDialog(d.ctx, runtime.OpenDialogOptions{
		Title:            "เลือก SSH Private Key",
		DefaultDirectory: keyDirectory(d.path),
		// Keys live in ~/.ssh, which GTK hides unless asked to show dotfiles.
		ShowHiddenFiles: true,
	})
	if err != nil || path == "" {
		return "", err
	}
	d.path = path
	d.selected = p
	return filepath.Base(path), nil
}

// keyDirectory opens the chooser where keys usually are: the folder of the
// last selected key, then ~/.ssh, then the home folder.
func keyDirectory(last string) string {
	var dirs []string
	if last != "" {
		dirs = append(dirs, filepath.Dir(last))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".ssh"), home)
	}
	for _, dir := range dirs {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

// loadKey reads an OpenSSH, PEM or PuTTY (.ppk) private key. An encrypted
// key is used through a local agent that already holds it; otherwise it
// needs the passphrase, which is used once here and never stored.
func loadKey(path, passphrase string) (ssh.Signer, error) {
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
	if isPPK(data) {
		return loadPPK(data, passphrase)
	}
	key, err := ssh.ParsePrivateKey(data)
	var encrypted *ssh.PassphraseMissingError
	if errors.As(err, &encrypted) {
		if passphrase != "" {
			// The format parsed far enough to ask for a passphrase, so a
			// failure now means the passphrase did not decrypt it.
			if key, err = ssh.ParsePrivateKeyWithPassphrase(data, []byte(passphrase)); err != nil {
				return nil, wrongPassphrase
			}
			return key, nil
		}
		pub := encrypted.PublicKey
		if pub == nil {
			// Legacy encrypted PEM has no public half; OpenSSH keeps one beside it.
			if sidecar, e := os.ReadFile(path + ".pub"); e == nil {
				pub, _, _, _, _ = ssh.ParseAuthorizedKey(sidecar)
			}
		}
		if pub != nil && agentHas(pub) {
			return localSigner{public: pub}, nil
		}
		return nil, locked
	}
	if err != nil {
		return nil, errors.New("อ่าน Private Key ไม่ได้ โปรดเลือกไฟล์กุญแจ SSH ในรูปแบบ OpenSSH, PEM หรือ PuTTY (.ppk)")
	}
	return key, nil
}

func loadPPK(data []byte, passphrase string) (ssh.Signer, error) {
	k, err := readPPK(data)
	if err != nil {
		return nil, err
	}
	if k.encrypted() && passphrase == "" {
		if pub, err := ssh.ParsePublicKey(k.public); err == nil && agentHas(pub) {
			return localSigner{public: pub}, nil
		}
		return nil, locked
	}
	private, err := k.unlock([]byte(passphrase))
	if err != nil {
		return nil, err
	}
	defer clear(private)
	return k.signer(private)
}

// Login opens either the Linux dashboard or an interactive SSH-only workspace.
// passphrase unlocks an encrypted key file for this login only; the decrypted
// key lives in memory until disconnect, like a password.
func (d *Desktop) Login(p Profile, rememberPath bool, password string, direct bool, passphrase string) (Snapshot, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p.Fingerprint == "" || p.Jump.set() && p.Jump.Fingerprint == "" {
		return Snapshot{}, errors.New("กรุณายืนยัน Host Key")
	}
	auth, err := d.credential(p, password, passphrase)
	if err != nil {
		return Snapshot{}, err
	}
	rememberPath = rememberPath && password == ""
	c, _, err := handshake(p, auth)
	if err != nil {
		return Snapshot{}, err
	}
	a := &access{profile: p, auth: auth}
	if auth.asked.Load() {
		// The answers, such as a one-time code, cannot be given again for
		// each feature's connection: every feature shares this one.
		a.shared = newMaster(p, auth, c)
		if c, err = a.shared.open(); err != nil {
			a.close()
			return Snapshot{}, err
		}
	}
	var v Snapshot
	if !direct {
		v, err = snapshot(c)
		if err != nil {
			c.Close()
			a.close()
			return Snapshot{}, errors.New("SSH เข้าสู่ระบบได้ แต่อ่านข้อมูล Linux ไม่สำเร็จ เลือกเปิด Terminal โดยตรงแล้วลองใหม่")
		}
	}
	if rememberPath {
		if saveKeyPath(p, d.path) != nil {
			v.Warning = "เชื่อมต่อได้ แต่บันทึกตำแหน่งไฟล์ไม่ได้"
		} else {
			forgetImportedKey(p.Target)
		}
	}
	d.reset()
	d.access = a
	d.profile = p
	if direct {
		v.TerminalOnly = true
		v.Hostname = p.Target.Host
		d.shells.ready = c
	} else {
		d.live = &monitor{conn: c}
	}
	return v, nil
}

// credential builds a login from the dialog: the password, or the key file
// selected or remembered for p, unlocked with passphrase. Questions of the
// server's own, such as a one-time code, go to the window. Caller holds d.mu.
func (d *Desktop) credential(p Profile, password, passphrase string) (*credential, error) {
	if password != "" {
		return &credential{password: password, ask: d.prompts.ask}, nil
	}
	if d.selected != p || d.path == "" {
		file, err := d.restoreKey(p)
		if err != nil {
			return nil, err
		}
		if file == "" {
			return nil, errors.New("กรุณาเลือกกุญแจของเครื่องนี้")
		}
	}
	key, err := loadKey(d.path, passphrase)
	if err != nil {
		return nil, err
	}
	return &credential{signer: key, ask: d.prompts.ask}, nil
}

func (d *Desktop) reset() {
	d.prompts.decline()
	if d.access != nil {
		d.access.close()
	}
	d.epoch++
	d.logs.drop()
	d.StopWatches()
	d.stop()
	d.shells.closeAll()
	d.files.abort()
	d.tunnels.abort()
	d.transfers.abort()
	d.sizes.abort()
	d.access = nil
	d.profile = Profile{}
	d.path = ""
	d.selected = Profile{}
}

func (d *Desktop) Refresh() (Snapshot, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stop()
	if d.access == nil {
		return Snapshot{}, errors.New("กรุณาเชื่อมต่อก่อน")
	}
	c, err := d.access.open()
	if err != nil {
		return Snapshot{}, err
	}
	defer c.Close()
	return snapshot(c)
}

func (d *Desktop) Disconnect() {
	// A login waiting for the user's answers holds the lock: decline first.
	d.prompts.decline()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.reset()
}
