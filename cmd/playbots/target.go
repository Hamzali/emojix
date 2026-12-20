package main

import (
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
)

// livePorts are where real people play on the machines these bots run on.
var livePorts = []int{80, 443, 9000}

// checkTarget refuses everything but http on a loopback address with a port
// that was typed out and is not one of livePorts.
func checkTarget(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("-url must look like http://127.0.0.1:PORT, got %q", raw)
	}
	// No names: one could lead to another machine, or do so a moment later.
	ip := net.ParseIP(u.Hostname())
	if ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("refusing %q: only a loopback address like 127.0.0.1 is allowed", u.Hostname())
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("refusing %q: give the port of your own server", raw)
	}
	if slices.Contains(livePorts, port) {
		return nil, fmt.Errorf("refusing port %d: a live game could run there", port)
	}
	return &url.URL{Scheme: "http", Host: net.JoinHostPort(ip.String(), strconv.Itoa(port))}, nil
}
