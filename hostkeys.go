package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// HostKey is what the add-server step shows before the user trusts a key.
type HostKey struct {
	Fingerprint string
	KeyType     string
	// Known is "match" when OpenSSH's known_hosts or PuTTY's host key cache
	// on this computer already trusts this key for the address, "other" when
	// they hold a different key for it, and empty when they do not list it.
	Known string
	// Source names where the known key came from.
	Source string
}

type knownKey struct {
	key    ssh.PublicKey
	source string
}

// Inspect reads a server's host key without logging in. A profile that is
// already pinned keeps its key type, so a re-check compares like with like;
// a new one prefers the types this computer already trusts.
func (d *Desktop) Inspect(p Profile) (HostKey, error) {
	if p.Jump.set() {
		return HostKey{}, errors.New("เครื่องที่ผ่าน Jump host ต้องยืนยันตัวตนกับ Jump host ก่อน")
	}
	return inspect(context.Background(), p, nil)
}

// InspectVia reads the host key of a server behind a jump host, logging in
// to the pinned jump host with the dialog's credential. The selected key
// file follows the profile once its pin is known.
func (d *Desktop) InspectVia(p Profile, password, passphrase string) (HostKey, error) {
	if !p.Jump.set() || p.Jump.Fingerprint == "" {
		return HostKey{}, errors.New("ยืนยัน Host Key ของ Jump host ก่อน")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	auth, err := d.credential(p, password, passphrase)
	if err != nil {
		return HostKey{}, err
	}
	key, err := inspect(context.Background(), p, auth)
	if err == nil && d.selected == p {
		d.selected.Fingerprint, d.selected.KeyType = key.Fingerprint, key.KeyType
	}
	return key, err
}

func inspect(ctx context.Context, p Profile, auth *credential) (HostKey, error) {
	if !p.Target.valid() || p.Jump.set() && !p.Jump.Target.valid() {
		return HostKey{}, errors.New("ตรวจสอบชื่อเครื่อง พอร์ต และชื่อผู้ใช้")
	}
	known := knownKeys(p.Target)
	// A given key type is a pin to compare with; otherwise a new server
	// prefers the types this computer trusts, and an old pin the default.
	algorithms := keyAlgorithms(p.KeyType)
	if p.KeyType == "" && p.Fingerprint == "" {
		algorithms = preferKnown(known)
	}
	key, err := hostKey(ctx, p, auth, algorithms)
	if err != nil {
		return HostKey{}, err
	}
	h := HostKey{Fingerprint: ssh.FingerprintSHA256(key), KeyType: key.Type()}
	for _, k := range known {
		if bytes.Equal(k.key.Marshal(), key.Marshal()) {
			h.Known, h.Source = "match", k.source
			return h, nil
		}
	}
	if len(known) > 0 {
		h.Known, h.Source = "other", known[0].source
	}
	return h, nil
}

// hostKey stops the handshake at the server's key, before logging in.
func hostKey(ctx context.Context, p Profile, auth *credential, algorithms []string) (ssh.PublicKey, error) {
	conn, err := dial(ctx, p, auth)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stopCancel := context.AfterFunc(ctx, func() { conn.Close() })
	defer stopCancel()
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	var key ssh.PublicKey
	stop := errors.New("host key read")
	config := &ssh.ClientConfig{User: p.Target.User, HostKeyAlgorithms: algorithms,
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error { key = k; return stop }}
	ssh.NewClientConn(conn, net.JoinHostPort(p.Target.Host, strconv.Itoa(p.Target.Port)), config)
	if key == nil {
		return nil, errors.New("เจรจา SSH ไม่สำเร็จ ตรวจสอบพอร์ตและการรองรับ SSH")
	}
	return key, nil
}

// preferKnown puts the algorithms of keys this computer already trusts
// first, like OpenSSH does, so the server presents a key that can be
// compared. The others follow in case the server no longer has those.
func preferKnown(known []knownKey) []string {
	if len(known) == 0 {
		return nil
	}
	var order []string
	for _, k := range known {
		for _, a := range keyAlgorithms(k.key.Type()) {
			if !slices.Contains(order, a) {
				order = append(order, a)
			}
		}
	}
	for _, a := range ssh.SupportedAlgorithms().HostKeys {
		if !slices.Contains(order, a) {
			order = append(order, a)
		}
	}
	return order
}

// Overridden by tests.
var knownSources = func() (openssh []string, putty map[string]string) {
	if home, err := os.UserHomeDir(); err == nil {
		openssh = []string{filepath.Join(home, ".ssh", "known_hosts"), filepath.Join(home, ".ssh", "known_hosts2")}
	}
	return openssh, puttyHostKeys()
}

func knownKeys(t Target) []knownKey {
	files, putty := knownSources()
	var found []knownKey
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			continue
		}
		for _, k := range parseKnownHosts(io.LimitReader(f, 16<<20), t) {
			found = append(found, knownKey{k, "~/.ssh/" + filepath.Base(name)})
		}
		f.Close()
	}
	for name, value := range putty {
		kind, where, ok := strings.Cut(name, "@")
		port, host, ok2 := strings.Cut(where, ":")
		if !ok || !ok2 || port != strconv.Itoa(t.Port) || !strings.EqualFold(host, t.Host) {
			continue
		}
		if k, err := puttyKey(kind, value); err == nil {
			found = append(found, knownKey{k, "PuTTY"})
		}
	}
	return found
}

// parseKnownHosts returns the keys an OpenSSH known_hosts file trusts for
// t, hashed names included. Lines it cannot read, CA lines and keys marked
// @revoked are skipped; a revoked key is never reported as trusted.
func parseKnownHosts(r io.Reader, t Target) []ssh.PublicKey {
	name := strings.ToLower(t.Host)
	if t.Port != 22 {
		name = "[" + name + "]:" + strconv.Itoa(t.Port)
	}
	var keys, revoked []ssh.PublicKey
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 64<<10), 1<<20)
	for scan.Scan() {
		fields := strings.Fields(scan.Text())
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		marker := ""
		if strings.HasPrefix(fields[0], "@") {
			marker, fields = fields[0], fields[1:]
		}
		if len(fields) < 3 || marker == "@cert-authority" || !hostMatches(fields[0], name) {
			continue
		}
		blob, err := base64.StdEncoding.DecodeString(fields[2])
		if err != nil {
			continue
		}
		key, err := ssh.ParsePublicKey(blob)
		if err != nil || key.Type() != fields[1] {
			continue
		}
		if marker == "@revoked" {
			revoked = append(revoked, key)
		} else if marker == "" {
			keys = append(keys, key)
		}
	}
	return slices.DeleteFunc(keys, func(k ssh.PublicKey) bool {
		return slices.ContainsFunc(revoked, func(r ssh.PublicKey) bool { return bytes.Equal(r.Marshal(), k.Marshal()) })
	})
}

// hostMatches applies a known_hosts host field: a hashed name, or a list
// of patterns where a matching negation rules the line out.
func hostMatches(field, name string) bool {
	if strings.HasPrefix(field, "|1|") {
		parts := strings.Split(field, "|")
		if len(parts) != 4 {
			return false
		}
		salt, err1 := base64.StdEncoding.DecodeString(parts[2])
		want, err2 := base64.StdEncoding.DecodeString(parts[3])
		if err1 != nil || err2 != nil {
			return false
		}
		mac := hmac.New(sha1.New, salt)
		mac.Write([]byte(name))
		return hmac.Equal(mac.Sum(nil), want)
	}
	matched := false
	for _, pattern := range strings.Split(strings.ToLower(field), ",") {
		negate := strings.HasPrefix(pattern, "!")
		if wildcard(strings.TrimPrefix(pattern, "!"), name) {
			if negate {
				return false
			}
			matched = true
		}
	}
	return matched
}

// wildcard matches OpenSSH patterns, where only * and ? are special:
// brackets in "[host]:port" are literal.
func wildcard(pattern, s string) bool {
	p, i, star, mark := 0, 0, -1, 0
	for i < len(s) {
		switch {
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == s[i]):
			p++
			i++
		case p < len(pattern) && pattern[p] == '*':
			star, mark = p, i
			p++
		case star >= 0:
			p, mark = star+1, mark+1
			i = mark
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

// puttyKey converts a PuTTY host key cache entry, such as
// "ssh-ed25519" "0x<x>,0x<y>", to the key it records.
func puttyKey(kind, value string) (ssh.PublicKey, error) {
	parts := strings.Split(value, ",")
	num := func(s string) (*big.Int, bool) {
		if !strings.HasPrefix(s, "0x") {
			return nil, false
		}
		return new(big.Int).SetString(s[2:], 16)
	}
	switch kind {
	case "rsa2":
		if len(parts) != 2 {
			break
		}
		e, ok1 := num(parts[0])
		n, ok2 := num(parts[1])
		if !ok1 || !ok2 || !e.IsInt64() || e.Int64() < 3 || e.Int64() > 1<<31-1 {
			break
		}
		return ssh.NewPublicKey(&rsa.PublicKey{N: n, E: int(e.Int64())})
	case "ssh-ed25519":
		if len(parts) != 2 {
			break
		}
		x, ok1 := num(parts[0])
		y, ok2 := num(parts[1])
		if !ok1 || !ok2 || y.BitLen() > 255 {
			break
		}
		// RFC 8032: y little-endian, with the low bit of x in the top bit.
		b := make([]byte, ed25519.PublicKeySize)
		y.FillBytes(b)
		slices.Reverse(b)
		if x.Bit(0) == 1 {
			b[31] |= 0x80
		}
		return ssh.NewPublicKey(ed25519.PublicKey(b))
	case "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521":
		curves := map[string]elliptic.Curve{"nistp256": elliptic.P256(), "nistp384": elliptic.P384(), "nistp521": elliptic.P521()}
		curve := curves[strings.TrimPrefix(kind, "ecdsa-sha2-")]
		if len(parts) != 3 || curves[parts[0]] != curve {
			break
		}
		x, ok1 := num(parts[1])
		y, ok2 := num(parts[2])
		size := (curve.Params().BitSize + 7) / 8
		if !ok1 || !ok2 || x.BitLen() > size*8 || y.BitLen() > size*8 {
			break
		}
		point := make([]byte, 1+2*size)
		point[0] = 4
		x.FillBytes(point[1 : 1+size])
		y.FillBytes(point[1+size:])
		key, err := ecdsa.ParseUncompressedPublicKey(curve, point)
		if err != nil {
			break
		}
		return ssh.NewPublicKey(key)
	}
	return nil, fmt.Errorf("unsupported PuTTY host key %q", kind)
}
