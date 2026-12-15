//go:build windows

package localscan

import "syscall"

// The Winsock values of the two options (ws2ipdef.h), which the syscall
// package does not name.
const (
	winIPMulticastIF  = 9  // IP_MULTICAST_IF
	winIPMulticastTTL = 10 // IP_MULTICAST_TTL
)

// setMulticastScope sends this socket's multicast from the interface that
// holds addr (Winsock takes the interface's IPv4 address for
// IP_MULTICAST_IF), with a TTL of 1, so it never crosses a router.
func setMulticastScope(fd uintptr, addr [4]byte) error {
	h := syscall.Handle(fd)
	if err := syscall.SetsockoptInet4Addr(h, syscall.IPPROTO_IP, winIPMulticastIF, addr); err != nil {
		return err
	}
	return syscall.SetsockoptInt(h, syscall.IPPROTO_IP, winIPMulticastTTL, 1)
}
