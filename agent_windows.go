package main

import (
	"github.com/Microsoft/go-winio"
	"net"
	"time"
)

func localSocket() (net.Conn, error) {
	timeout := 2 * time.Second
	return winio.DialPipe(`\\.\pipe\openssh-ssh-agent`, &timeout)
}
