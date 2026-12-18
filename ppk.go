package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash"
	"math/big"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/ssh"
)

// PuTTY private key files, versions 2 and 3, as written by PuTTYgen 0.52 and
// later. The format is described in the PuTTY manual, appendix C.

var errPPK = errors.New("อ่านไฟล์ PuTTY (.ppk) ไม่ได้ ไฟล์อาจเสียหายหรือไม่ใช่กุญแจ SSH-2")

type ppkFile struct {
	version    int
	algorithm  string
	encryption string
	comment    string
	public     []byte
	private    []byte // Still encrypted when encryption is aes256-cbc.
	mac        []byte
	kdf        string
	memory     uint32
	passes     uint32
	parallel   uint8
	salt       []byte
}

func isPPK(data []byte) bool { return bytes.HasPrefix(data, []byte("PuTTY-User-Key-File-")) }

func (k *ppkFile) encrypted() bool { return k.encryption != "none" }

type ppkLines struct {
	lines []string
	at    int
}

func (r *ppkLines) header(name string) (string, error) {
	if r.at >= len(r.lines) {
		return "", errPPK
	}
	value, ok := strings.CutPrefix(r.lines[r.at], name+": ")
	if !ok {
		return "", errPPK
	}
	r.at++
	return value, nil
}

func (r *ppkLines) number(name string, limit uint64) (uint64, error) {
	value, err := r.header(name)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(value, 10, 32)
	if err != nil || n == 0 || n > limit {
		return 0, errPPK
	}
	return n, nil
}

func (r *ppkLines) blob(name string) ([]byte, error) {
	n, err := r.number(name, 1024)
	if err != nil {
		return nil, err
	}
	if r.at+int(n) > len(r.lines) {
		return nil, errPPK
	}
	b, err := base64.StdEncoding.DecodeString(strings.Join(r.lines[r.at:r.at+int(n)], ""))
	r.at += int(n)
	if err != nil || len(b) == 0 {
		return nil, errPPK
	}
	return b, nil
}

func readPPK(data []byte) (*ppkFile, error) {
	lines := strings.Split(string(data), "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	k := &ppkFile{}
	if algorithm, ok := strings.CutPrefix(lines[0], "PuTTY-User-Key-File-3: "); ok {
		k.version, k.algorithm = 3, algorithm
	} else if algorithm, ok := strings.CutPrefix(lines[0], "PuTTY-User-Key-File-2: "); ok {
		k.version, k.algorithm = 2, algorithm
	} else {
		return nil, errors.New("ไฟล์ .ppk รุ่นนี้ยังไม่รองรับ แปลงด้วย PuTTYgen เป็น PPK รุ่น 2 หรือ 3 ก่อน")
	}
	switch k.algorithm {
	case ssh.KeyAlgoRSA, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoED25519:
	default:
		return nil, errors.New("กุญแจชนิด " + strconv.Quote(k.algorithm) + " ยังไม่รองรับ")
	}
	r := &ppkLines{lines: lines, at: 1}
	var err error
	if k.encryption, err = r.header("Encryption"); err != nil {
		return nil, err
	}
	if k.encryption != "none" && k.encryption != "aes256-cbc" {
		return nil, errors.New("ไฟล์ .ppk ใช้การเข้ารหัสที่ไม่รองรับ")
	}
	if k.comment, err = r.header("Comment"); err != nil {
		return nil, err
	}
	if k.public, err = r.blob("Public-Lines"); err != nil {
		return nil, err
	}
	if k.version == 3 && k.encrypted() {
		if k.kdf, err = r.header("Key-Derivation"); err != nil {
			return nil, err
		}
		// Bounds keep a crafted file from asking for gigabytes of memory or hours of work.
		memory, err := r.number("Argon2-Memory", 1<<20)
		if err != nil {
			return nil, err
		}
		passes, err := r.number("Argon2-Passes", 1<<16)
		if err != nil {
			return nil, err
		}
		parallel, err := r.number("Argon2-Parallelism", 255)
		if err != nil {
			return nil, err
		}
		salt, err := r.header("Argon2-Salt")
		if err != nil {
			return nil, err
		}
		k.memory, k.passes, k.parallel = uint32(memory), uint32(passes), uint8(parallel)
		if k.salt, err = hex.DecodeString(salt); err != nil || len(k.salt) == 0 {
			return nil, errPPK
		}
	}
	if k.private, err = r.blob("Private-Lines"); err != nil {
		return nil, err
	}
	mac, err := r.header("Private-MAC")
	if err != nil {
		return nil, err
	}
	if k.mac, err = hex.DecodeString(mac); err != nil {
		return nil, errPPK
	}
	for _, rest := range r.lines[r.at:] {
		if rest != "" {
			return nil, errPPK
		}
	}
	return k, nil
}

// unlock decrypts the private blob and checks the file's MAC, which covers
// every field. With a wrong passphrase the MAC fails, so it reports that.
func (k *ppkFile) unlock(passphrase []byte) ([]byte, error) {
	var key, iv, macKey []byte
	var digest func() hash.Hash
	switch k.version {
	case 2:
		digest = sha1.New
		h := sha1.New()
		h.Write([]byte("putty-private-key-file-mac-key"))
		if k.encrypted() {
			h.Write(passphrase)
			a := sha1.Sum(append([]byte{0, 0, 0, 0}, passphrase...))
			b := sha1.Sum(append([]byte{0, 0, 0, 1}, passphrase...))
			key, iv = append(a[:], b[:12]...), make([]byte, aes.BlockSize)
		}
		macKey = h.Sum(nil)
	case 3:
		digest = sha256.New
		if k.encrypted() {
			var out []byte
			switch k.kdf {
			case "Argon2id":
				out = argon2.IDKey(passphrase, k.salt, k.passes, k.memory, k.parallel, 80)
			case "Argon2i":
				out = argon2.Key(passphrase, k.salt, k.passes, k.memory, k.parallel, 80)
			case "Argon2d":
				return nil, errors.New("กุญแจนี้ใช้ Argon2d ซึ่งยังไม่รองรับ เปิดใน PuTTYgen แล้วบันทึกใหม่เป็น Argon2id ก่อน")
			default:
				return nil, errPPK
			}
			key, iv, macKey = out[:32], out[32:48], out[48:]
		}
	}
	private := bytes.Clone(k.private)
	if k.encrypted() {
		if len(private)%aes.BlockSize != 0 {
			return nil, errPPK
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, errPPK
		}
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(private, private)
	}
	m := hmac.New(digest, macKey)
	for _, field := range [][]byte{[]byte(k.algorithm), []byte(k.encryption), []byte(k.comment), k.public, private} {
		binary.Write(m, binary.BigEndian, uint32(len(field)))
		m.Write(field)
	}
	if !hmac.Equal(m.Sum(nil), k.mac) {
		clear(private)
		if k.encrypted() {
			return nil, wrongPassphrase
		}
		return nil, errPPK
	}
	return private, nil
}

type sshWire []byte

func (w *sshWire) bytes() ([]byte, bool) {
	if len(*w) < 4 {
		return nil, false
	}
	n := binary.BigEndian.Uint32(*w)
	if uint64(n) > uint64(len(*w)-4) {
		return nil, false
	}
	b := (*w)[4 : 4+n]
	*w = (*w)[4+n:]
	return b, true
}

func (w *sshWire) mpint() (*big.Int, bool) {
	b, ok := w.bytes()
	if !ok || len(b) == 0 || b[0]&0x80 != 0 {
		return nil, false
	}
	return new(big.Int).SetBytes(b), true
}

// signer rebuilds the private key from the decrypted blob and accepts it
// only when it matches the public half stored in the same file.
func (k *ppkFile) signer(private []byte) (ssh.Signer, error) {
	key, err := k.key(private)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil || !bytes.Equal(signer.PublicKey().Marshal(), k.public) {
		return nil, errPPK
	}
	return signer, nil
}

func (k *ppkFile) key(private []byte) (any, error) {
	pub, err := ssh.ParsePublicKey(k.public)
	if err != nil || pub.Type() != k.algorithm {
		return nil, errPPK
	}
	crypto, ok := pub.(ssh.CryptoPublicKey)
	if !ok {
		return nil, errPPK
	}
	w := sshWire(private)
	var key any
	switch public := crypto.CryptoPublicKey().(type) {
	case *rsa.PublicKey:
		d, ok1 := w.mpint()
		p, ok2 := w.mpint()
		q, ok3 := w.mpint()
		if !ok1 || !ok2 || !ok3 {
			return nil, errPPK
		}
		r := &rsa.PrivateKey{PublicKey: *public, D: d, Primes: []*big.Int{p, q}}
		r.Precompute()
		if r.Validate() != nil {
			return nil, errPPK
		}
		key = r
	case *ecdsa.PublicKey:
		d, ok := w.mpint()
		size := (public.Curve.Params().BitSize + 7) / 8
		if !ok || d.BitLen() > size*8 {
			return nil, errPPK
		}
		e, err := ecdsa.ParseRawPrivateKey(public.Curve, d.FillBytes(make([]byte, size)))
		if err != nil {
			return nil, errPPK
		}
		key = e
	case ed25519.PublicKey:
		seed, ok := w.bytes()
		if !ok || len(seed) != ed25519.SeedSize {
			return nil, errPPK
		}
		key = ed25519.NewKeyFromSeed(seed)
	default:
		return nil, errPPK
	}
	return key, nil
}
