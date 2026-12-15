//go:build linux

package localscan

import "syscall"

// setMulticastScope sends this socket's multicast from the interface that
// holds addr, with a TTL of 1, so it never crosses a router.
func setMulticastScope(fd uintptr, addr [4]byte) error {
	if err := syscall.SetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, addr); err != nil {
		return err
	}
	return syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, 1)
}
