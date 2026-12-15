package localscan

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"syscall"
)

// listenMulticast opens the socket for one multicast question: bound to this
// computer's address on the scanned network with a port the system picks,
// and with the outgoing multicast interface set to that same address and the
// multicast TTL to 1. Binding an address is not enough on its own: on
// Windows the routing table, not the bound address, picks the interface a
// multicast packet leaves on, so with a VPN or a second adapter the question
// could reach a network the person never confirmed. If either option cannot
// be set the socket is closed and nothing is sent.
func listenMulticast(ctx context.Context, local netip.Addr) (*net.UDPConn, error) {
	if !local.Is4() {
		return nil, fmt.Errorf("localscan: %s is not an IPv4 address", local)
	}
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var optErr error
		if err := c.Control(func(fd uintptr) { optErr = setMulticastScope(fd, local.As4()) }); err != nil {
			return fmt.Errorf("localscan: reach the socket: %w", err)
		}
		if optErr != nil {
			return fmt.Errorf("localscan: keep multicast on this network: %w", optErr)
		}
		return nil
	}}
	pc, err := lc.ListenPacket(ctx, "udp4", netip.AddrPortFrom(local, 0).String())
	if err != nil {
		return nil, err
	}
	conn, ok := pc.(*net.UDPConn)
	if !ok {
		_ = pc.Close()
		return nil, fmt.Errorf("localscan: unexpected socket type %T", pc)
	}
	return conn, nil
}
