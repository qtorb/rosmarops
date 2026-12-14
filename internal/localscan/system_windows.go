//go:build windows

package localscan

import (
	"fmt"
	"syscall"
	"unsafe"
)

// The IP Helper functions that read the routing table and the neighbour
// (ARP) table the system already keeps. Neither sends a packet.
var (
	iphlpapi              = syscall.NewLazyDLL("iphlpapi.dll")
	procGetIPForwardTable = iphlpapi.NewProc("GetIpForwardTable")
	procGetIPNetTable     = iphlpapi.NewProc("GetIpNetTable")
)

const errInsufficientBuffer = 122

// readSystem reads the default route and the neighbour table with
// GetIpForwardTable and GetIpNetTable.
func readSystem() (route, []neighbourEntry, error) {
	fwd, err := ipHelperTable(procGetIPForwardTable)
	if err != nil {
		return route{}, nil, fmt.Errorf("%w: routing table: %v", ErrNoNetwork, err)
	}
	r, err := parseForwardTable(fwd)
	if err != nil {
		return route{}, nil, err
	}
	nt, err := ipHelperTable(procGetIPNetTable)
	if err != nil {
		return route{}, nil, fmt.Errorf("%w: neighbour table: %v", ErrNoNetwork, err)
	}
	return r, parseNetTable(nt), nil
}

// ipHelperTable calls a Get…Table function of the IP Helper API twice: once
// for the size, once for the table.
func ipHelperTable(proc *syscall.LazyProc) ([]byte, error) {
	if err := proc.Find(); err != nil {
		return nil, err
	}
	var size uint32
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if r != errInsufficientBuffer && r != 0 {
		return nil, syscall.Errno(r)
	}
	for tries := 0; tries < 3; tries++ {
		if size == 0 {
			return nil, nil
		}
		buf := make([]byte, size)
		r, _, _ = proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
		if r == 0 {
			return buf, nil
		}
		if r != errInsufficientBuffer {
			return nil, syscall.Errno(r)
		}
	}
	return nil, syscall.Errno(errInsufficientBuffer)
}
