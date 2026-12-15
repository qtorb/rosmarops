//go:build linux

package localscan

import (
	"context"
	"net/netip"
	"syscall"
	"testing"
)

// TestListenMulticastSetsScope: both options are on the socket the scan
// sends from: the outgoing multicast interface is the scanned network's
// address and the TTL is 1.
func TestListenMulticastSetsScope(t *testing.T) {
	local := netip.MustParseAddr("127.0.0.1")
	c, err := listenMulticast(context.Background(), local)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	raw, err := c.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var ifAddr [4]byte
	var ttl int
	var gerr error
	if err := raw.Control(func(fd uintptr) {
		if ifAddr, gerr = syscall.GetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF); gerr != nil {
			return
		}
		ttl, gerr = syscall.GetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL)
	}); err != nil || gerr != nil {
		t.Fatal(err, gerr)
	}
	if ifAddr != local.As4() || ttl != 1 {
		t.Fatalf("multicast interface %v, TTL %d; want %v and 1", ifAddr, ttl, local.As4())
	}
	if p := c.LocalAddr().String(); p == "127.0.0.1:0" {
		t.Fatalf("bound to %s, want a port the system picks", p)
	}
}

// TestListenMulticastRefusesWithoutScope: an address the computer does not
// hold cannot be the multicast interface, and then there is no socket to send
// from.
func TestListenMulticastRefusesWithoutScope(t *testing.T) {
	if c, err := listenMulticast(context.Background(), netip.MustParseAddr("192.0.2.77")); err == nil {
		c.Close()
		t.Fatal("a socket whose multicast scope could not be set must not open")
	}
	if c, err := listenMulticast(context.Background(), netip.MustParseAddr("::1")); err == nil {
		c.Close()
		t.Fatal("IPv6 is not scanned")
	}
}
