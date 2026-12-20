//go:build !linux

package main

import "syscall"

func dropSilentPeers(network, address string, conn syscall.RawConn) error { return nil }
