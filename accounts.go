package main

import (
	_ "embed"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

//go:embed accounts.sh
var accountScript string

type Account struct {
	Name, Home, Shell, Groups, Customer, Status string
	UID, GID, Sites, Sessions                   int
}
type Directory struct {
	Accounts       []Account
	UIDMin, UIDMax int
	Self           string
	Panel          bool
}

func (d *Desktop) runReport(script string) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var result []byte
	if d.auth == nil {
		return result, errors.New("กรุณาเชื่อมต่อก่อน")
	}
	var c *transport
	if d.live != nil {
		c = d.live.conn
	} else {
		var err error
		c, _, err = handshake(d.profile, d.auth)
		if err != nil {
			return result, err
		}
		defer c.Close()
	}
	c.netConn.SetDeadline(time.Now().Add(10 * time.Second))
	defer c.netConn.SetDeadline(time.Time{})
	return runScript(c, script, 2<<20)
}

func (d *Desktop) Accounts() (Directory, error) {
	buf, err := d.runReport(accountScript)
	if err != nil {
		return Directory{}, errors.New("อ่านรายชื่อบัญชีไม่ได้ ตรวจสอบสิทธิ์อ่าน /etc/passwd และ /etc/group")
	}
	return parseAccounts(string(buf))
}
func parseAccounts(buf string) (Directory, error) {
	var empty Directory
	result := Directory{UIDMin: 1000, UIDMax: 60000, Accounts: []Account{}}
	byName := map[string]int{}
	started := false
	for _, line := range strings.Split(buf, "\n") {
		if !started {
			started = line == "BLUUSERS"
			continue
		}
		f := strings.Split(line, ":")
		switch f[0] {
		case "SELF", "UID_MIN", "UID_MAX":
			if len(f) != 2 {
				return empty, invalid
			}
			if f[0] == "SELF" {
				result.Self = f[1]
				continue
			}
			id, err := strconv.Atoi(f[1])
			if err != nil {
				return empty, invalid
			}
			if f[0] == "UID_MIN" {
				result.UIDMin = id
			} else {
				result.UIDMax = id
			}
		case "U":
			if len(f) != 7 {
				return empty, invalid
			}
			uid, e := strconv.Atoi(f[2])
			gid, g := strconv.Atoi(f[3])
			if e != nil || g != nil || uid < 0 || gid < 0 {
				return empty, invalid
			}
			byName[f[1]] = len(result.Accounts)
			result.Accounts = append(result.Accounts, Account{Name: f[1], UID: uid, GID: gid, Home: f[4], Shell: f[5], Groups: strings.Trim(f[6], ",")})
		case "W":
			if len(f) == 2 {
				if i, ok := byName[f[1]]; ok {
					result.Accounts[i].Sessions++
				}
			}
		case "PANEL":
			result.Panel = true
		case "C":
			if !result.Panel || len(f) != 5 {
				return empty, invalid
			}
			name, e := hex.DecodeString(f[1])
			system, g := hex.DecodeString(f[2])
			sites, h := strconv.Atoi(f[4])
			if e != nil || g != nil || h != nil || len(name) == 0 {
				return empty, invalid
			}
			i, ok := byName[string(system)]
			if !ok {
				i = len(result.Accounts)
				result.Accounts = append(result.Accounts, Account{Name: string(system), UID: -1, GID: -1})
			}
			a := &result.Accounts[i]
			a.Customer = string(name)
			a.Status = f[3]
			a.Sites = sites
		case "END":
			if len(result.Accounts) == 0 {
				return empty, invalid
			}
			return result, nil
		}
	}
	return empty, invalid
}
