package main

import (
	"net"
	"syscall"
	"testing"
	"time"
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
	option := func(name int) int {
		var value int
		var getErr error
		if err := raw.Control(func(fd uintptr) {
			value, getErr = syscall.GetsockoptInt(int(fd), syscall.IPPROTO_TCP, name)
		}); err != nil || getErr != nil {
			t.Fatal(err, getErr)
		}
		return value
	}
	if got := option(tcpUserTimeout); got != int(silentPeerTimeout.Milliseconds()) {
		t.Errorf("TCP_USER_TIMEOUT = %dms, want %v", got, silentPeerTimeout)
	}
	idle, interval, probes := option(syscall.TCP_KEEPIDLE), option(syscall.TCP_KEEPINTVL), option(syscall.TCP_KEEPCNT)
	firstUnansweredCheck := time.Duration(idle+interval) * time.Second
	if firstUnansweredCheck >= silentPeerTimeout || probes < 2 {
		t.Errorf("keepalive idle %ds, interval %ds, %d probes: one lost probe would drop a player who is still there", idle, interval, probes)
	}
}
