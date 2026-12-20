package main

import (
	"syscall"
	"time"
)

const (
	tcpUserTimeout    = 0x12
	silentPeerTimeout = 30 * time.Second
)

func dropSilentPeers(network, address string, conn syscall.RawConn) error {
	var setErr error
	err := conn.Control(func(fd uintptr) {
		setErr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpUserTimeout, int(silentPeerTimeout.Milliseconds()))
	})
	if err != nil {
		return err
	}
	return setErr
}
