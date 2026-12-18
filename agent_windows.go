package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// Both agents may run together, so each is asked in turn: the Windows
// OpenSSH agent service first, then Pageant 0.75 or later.
func localSockets() []func() (net.Conn, error) {
	dial := func(name func() (string, error)) func() (net.Conn, error) {
		return func() (net.Conn, error) {
			pipe, err := name()
			if err != nil {
				return nil, err
			}
			timeout := 2 * time.Second
			return winio.DialPipe(pipe, &timeout)
		}
	}
	return []func() (net.Conn, error){
		dial(func() (string, error) { return `\\.\pipe\openssh-ssh-agent`, nil }),
		dial(pageantPipe),
	}
}

var (
	getUserNameEx      = windows.NewLazySystemDLL("secur32.dll").NewProc("GetUserNameExA")
	getUserName        = windows.NewLazySystemDLL("advapi32.dll").NewProc("GetUserNameA")
	cryptProtectMemory = windows.NewLazySystemDLL("crypt32.dll").NewProc("CryptProtectMemory")
)

// pageantPipe repeats PuTTY's agent_named_pipe_name():
// \\.\pipe\pageant.<user>.<SHA-256 of CryptProtectMemory("Pageant")>.
func pageantPipe() (string, error) {
	user, err := pageantUser()
	if err != nil {
		return "", err
	}
	// "Pageant" plus its NUL, zero-padded to CRYPTPROTECTMEMORY_BLOCK_SIZE (16).
	// CROSS_PROCESS (1) gives every process of this user the same output.
	// PuTTY ignores a failure here, and so does this.
	data := make([]byte, 16)
	copy(data, "Pageant")
	if cryptProtectMemory.Find() == nil {
		cryptProtectMemory.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1)
	}
	sum := sha256.Sum256(data)
	return `\\.\pipe\pageant.` + user + "." + hex.EncodeToString(sum[:]), nil
}

// pageantUser repeats PuTTY's get_username(): the user principal name up to
// '@', else the local account name. Both use the ANSI calls, like PuTTY.
func pageantUser() (string, error) {
	if getUserNameEx.Find() == nil {
		const nameUserPrincipal = 8
		var n uint32
		getUserNameEx.Call(nameUserPrincipal, 0, uintptr(unsafe.Pointer(&n)))
		if n > 0 && n < 1024 {
			buf := make([]byte, n+1)
			n = uint32(len(buf))
			if ok, _, _ := getUserNameEx.Call(nameUserPrincipal, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); ok != 0 {
				name, _, _ := bytes.Cut(buf, []byte{0})
				name, _, _ = bytes.Cut(name, []byte("@"))
				return string(name), nil
			}
		}
	}
	buf := make([]byte, 257)
	n := uint32(len(buf))
	if ok, _, err := getUserName.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); ok == 0 {
		return "", err
	}
	name, _, _ := bytes.Cut(buf, []byte{0})
	return string(name), nil
}
