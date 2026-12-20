package main

import (
	"net"
	"syscall"
	"testing"
)

func TestAcceptedConnectionsGiveUpOnSilentPhones(t *testing.T) {
	ln, err := listen(t.Context(), "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	raw, err := server.(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var millis int
	var getErr error
	if err := raw.Control(func(fd uintptr) {
		millis, getErr = syscall.GetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpUserTimeout)
	}); err != nil || getErr != nil {
		t.Fatal(err, getErr)
	}
	if millis != int(silentPeerTimeout.Milliseconds()) {
		t.Errorf("TCP_USER_TIMEOUT = %dms, want %v", millis, silentPeerTimeout)
	}
}
