package main

import (
	"net"
	"strings"
)

// switchListenAddress defaults the HTTP listener to loopback. Deployments
// intentionally exposing Switch on a private interface must set SWITCH_BIND.
func switchListenAddress(bindHost, port string) string {
	bindHost = strings.TrimSpace(bindHost)
	if bindHost == "" {
		bindHost = "127.0.0.1"
	}
	return net.JoinHostPort(bindHost, strings.TrimSpace(port))
}
