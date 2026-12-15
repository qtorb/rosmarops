//go:build !linux && !windows

package localscan

// setMulticastScope: the scan does not run on this system yet, so no socket
// may send multicast.
func setMulticastScope(uintptr, [4]byte) error { return ErrUnsupported }
