package main

import (
	"net"
	"os"
	"time"
)

func localSockets() []func() (net.Conn, error) {
	return []func() (net.Conn, error){func() (net.Conn, error) {
		return net.DialTimeout("unix", os.Getenv("SSH_AUTH_SOCK"), 2*time.Second)
	}}
}
