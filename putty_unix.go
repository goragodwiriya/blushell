//go:build !windows

package main

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// puttyDir is where Unix PuTTY keeps sessions and host keys: the XDG
// folder when it exists, else ~/.putty.
func puttyDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	for _, dir := range []string{filepath.Join(config, "putty"), filepath.Join(home, ".putty")} {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

// puttyHostKeys reads sshhostkeys: one "type@port:host value" per line.
func puttyHostKeys() map[string]string {
	dir := puttyDir()
	if dir == "" {
		return nil
	}
	f, err := os.Open(filepath.Join(dir, "sshhostkeys"))
	if err != nil {
		return nil
	}
	defer f.Close()
	keys := map[string]string{}
	scan := bufio.NewScanner(io.LimitReader(f, 4<<20))
	scan.Buffer(make([]byte, 64<<10), 64<<10)
	for scan.Scan() && len(keys) < 20000 {
		if name, value, ok := strings.Cut(scan.Text(), " "); ok {
			keys[name] = value
		}
	}
	return keys
}

// puttySessions reads sessions/<escaped name>, "key=value" lines.
func puttySessions() []puttySession {
	dir := puttyDir()
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(dir, "sessions"))
	if err != nil {
		return nil
	}
	var list []puttySession
	for _, e := range entries {
		if !e.Type().IsRegular() || len(list) >= sessionLimit {
			continue
		}
		f, err := os.Open(filepath.Join(dir, "sessions", e.Name()))
		if err != nil {
			continue
		}
		values := map[string]string{}
		scan := bufio.NewScanner(io.LimitReader(f, 1<<20))
		scan.Buffer(make([]byte, 64<<10), 64<<10)
		for scan.Scan() {
			if key, value, ok := strings.Cut(scan.Text(), "="); ok && puttyWanted[key] {
				values[key] = value
			}
		}
		f.Close()
		list = append(list, puttySession{unescapePutty(e.Name()), values})
	}
	return list
}
