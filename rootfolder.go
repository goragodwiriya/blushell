package main

import (
	"errors"
	"os"
	"path"
	"slices"
	"strconv"

	"github.com/pkg/sftp"
)

// Changes made with sudo work on the open folder where other accounts use
// it too: the server's own /proc/self/fd/N leads to it whatever happens to
// its path meanwhile.

var errUnpinned = errors.New("โฟลเดอร์นี้บัญชีอื่นเขียนได้ และยืนยันตำแหน่งจริงของโฟลเดอร์บนเครื่องนี้ไม่ได้ จึงไม่ทำด้วยสิทธิ์ root")

// privateOwner is the account that counts as root here. Tests set their own.
var privateOwner uint32 = 0

// privateFolder checks that dir, and every folder above it, is a real
// folder that belongs to root and that no one else can change. A folder
// above may be shared if it is sticky (like /tmp).
func privateFolder(c *sftp.Client, dir string) error {
	unsafe := errors.New("โฟลเดอร์นี้ต้องเป็นของ root และคนอื่นเขียนไม่ได้ทุกชั้น")
	if !path.IsAbs(dir) || path.Clean(dir) != dir {
		return unsafe
	}
	for p := dir; ; p = path.Dir(p) {
		info, err := c.Lstat(p)
		if err != nil {
			return err
		}
		st, ok := info.Sys().(*sftp.FileStat)
		if !info.IsDir() || !ok || st.UID != 0 && st.UID != privateOwner {
			return unsafe
		}
		if open := info.Mode().Perm()&0o022 != 0; open && (p == dir || info.Mode()&os.ModeSticky == 0) {
			return unsafe
		}
		if p == "/" {
			return nil
		}
	}
}

// rootFolder returns the path to use for dir in a root session: dir itself
// when only root can change it and every folder above it, or else the open
// folder. release ends the use of it.
func rootFolder(c *sftp.Client, dir string) (at string, release func(), err error) {
	if privateFolder(c, dir) == nil {
		return dir, func() {}, nil
	}
	f, at, err := openFolder(c, dir, dir)
	if err != nil {
		return "", nil, err
	}
	return at, func() { f.Close() }, nil
}

// openFolder opens the folder at name and returns the path that leads to
// the open folder. want is the real path it must have.
func openFolder(c *sftp.Client, name, want string) (*sftp.File, string, error) {
	// "/." opens only a folder: anything else, such as a pipe, is refused
	// by the server before it could block.
	f, err := c.Open(name + "/.")
	if err != nil {
		return nil, "", err
	}
	at, err := handlePath(c, want)
	if err != nil {
		f.Close()
		return nil, "", err
	}
	return f, at, nil
}

// handlePath finds the server's open handle whose file is, at this moment,
// really at want.
func handlePath(c *sftp.Client, want string) (string, error) {
	const fds = "/proc/self/fd"
	list, err := c.ReadDir(fds)
	if err != nil {
		return "", errUnpinned
	}
	var numbers []int
	for _, e := range list {
		if n, err := strconv.Atoi(e.Name()); err == nil {
			numbers = append(numbers, n)
		}
	}
	if len(numbers) == 0 {
		return "", errUnpinned
	}
	// The newest handle usually has the highest number.
	slices.Sort(numbers)
	slices.Reverse(numbers)
	for _, n := range numbers {
		at := path.Join(fds, strconv.Itoa(n))
		if real, err := c.ReadLink(at); err == nil && real == want {
			return at, nil
		}
	}
	return "", errSwapped
}

// privateStage makes a new folder only this session's account can use,
// inside parent, whose real path is dir. With pinned it is used through
// its handle, like parent. done removes it.
func privateStage(c *sftp.Client, parent, dir, base string) (at string, done func(), err error) {
	name := path.Join(parent, base)
	if err := c.Mkdir(name); err != nil {
		return "", nil, err
	}
	if parent == dir {
		if err := c.Chmod(name, 0o700); err != nil {
			c.RemoveDirectory(name)
			return "", nil, err
		}
		return name, func() { c.RemoveDirectory(name) }, nil
	}
	f, at, err := openFolder(c, name, path.Join(dir, base))
	if err != nil {
		c.RemoveDirectory(name)
		return "", nil, err
	}
	drop := func() {
		f.Close()
		c.RemoveDirectory(name)
	}
	info, err := f.Stat()
	if err != nil {
		drop()
		return "", nil, err
	}
	if st, ok := info.Sys().(*sftp.FileStat); !ok || !info.IsDir() || st.UID != 0 && st.UID != privateOwner {
		drop()
		return "", nil, errSwapped
	}
	if err := f.Chmod(os.FileMode(0o700)); err != nil {
		drop()
		return "", nil, err
	}
	return at, drop, nil
}
