package main

import "testing"

func TestSwitchListenAddressDefaultsToLoopback(t *testing.T) {
	if got := switchListenAddress("", "18080"); got != "127.0.0.1:18080" {
		t.Fatalf("default listener must be loopback, got %q", got)
	}
}

func TestSwitchListenAddressHonorsExplicitBind(t *testing.T) {
	if got := switchListenAddress(" 192.0.2.10 ", "18080"); got != "192.0.2.10:18080" {
		t.Fatalf("explicit bind mismatch, got %q", got)
	}
}

func TestSwitchListenAddressSupportsIPv6(t *testing.T) {
	if got := switchListenAddress("::1", "18080"); got != "[::1]:18080" {
		t.Fatalf("IPv6 listener mismatch, got %q", got)
	}
}
