//go:build windows

package main

import (
	"strconv"

	"golang.org/x/sys/windows/registry"
)

const puttyRegistry = `Software\SimonTatham\PuTTY`

// puttyHostKeys reads the SshHostKeys values: "type@port:host" = key.
func puttyHostKeys() map[string]string {
	k, err := registry.OpenKey(registry.CURRENT_USER, puttyRegistry+`\SshHostKeys`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadValueNames(20000)
	keys := map[string]string{}
	for _, name := range names {
		if value, _, err := k.GetStringValue(name); err == nil {
			keys[name] = value
		}
	}
	return keys
}

// puttySessions reads Sessions\<escaped name>; ports are DWORD values.
func puttySessions() []puttySession {
	k, err := registry.OpenKey(registry.CURRENT_USER, puttyRegistry+`\Sessions`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(sessionLimit)
	var list []puttySession
	for _, name := range names {
		s, err := registry.OpenKey(k, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		values := map[string]string{}
		for key := range puttyWanted {
			if v, _, err := s.GetStringValue(key); err == nil {
				values[key] = v
			} else if n, _, err := s.GetIntegerValue(key); err == nil {
				values[key] = strconv.FormatUint(n, 10)
			}
		}
		s.Close()
		list = append(list, puttySession{unescapePutty(name), values})
	}
	return list
}
