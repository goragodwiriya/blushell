package main

import (
	"net"
	"os"
	"time"
)

func localSocket() (net.Conn, error) {
	return net.DialTimeout("unix", os.Getenv("SSH_AUTH_SOCK"), 2*time.Second)
}
