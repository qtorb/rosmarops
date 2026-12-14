//go:build windows

package localscan

import (
	"strings"
	"syscall"
	"unsafe"
)

const keyWow64_64 = 0x0100

var (
	netapi32              = syscall.NewLazyDLL("netapi32.dll")
	procNetGetJoinInfo    = netapi32.NewProc("NetGetJoinInformation")
	procNetAPIBufferFree  = netapi32.NewProc("NetApiBufferFree")
	netSetupDomainName    = uint32(3)
	networkListSignatures = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\NetworkList\Signatures\Unmanaged`
	networkListProfiles   = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\NetworkList\Profiles\`
	enrollmentsKey        = `SOFTWARE\Microsoft\Enrollments`
	tcpipParameters       = `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters`
)

func look(n Network) Context {
	c := Context{ProfileKnown: true, Public: true}
	if cat, ok := profileCategory(n.GatewayMAC); ok {
		// 0 public, 1 private, 2 domain.
		c.Public = cat == 0
		if cat == 2 {
			c.Organisation = append(c.Organisation, "domain")
		}
	}
	if joinedToDomain() && !has(c.Organisation, "domain") {
		c.Organisation = append(c.Organisation, "domain")
	}
	if mdmEnrolled() {
		c.Organisation = append(c.Organisation, "mdm")
	}
	for _, v := range []string{"Domain", "NV Domain"} {
		if s, ok := regString(syscall.HKEY_LOCAL_MACHINE, tcpipParameters, v); ok && corporateSuffix(s) {
			c.Organisation = append(c.Organisation, "dns_suffix")
			break
		}
	}
	return c
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// profileCategory finds the profile Windows keeps for the network whose
// gateway has this hardware address, and its category.
func profileCategory(gatewayMAC string) (uint32, bool) {
	want := strings.ReplaceAll(gatewayMAC, ":", "")
	for _, sig := range regSubkeys(syscall.HKEY_LOCAL_MACHINE, networkListSignatures) {
		path := networkListSignatures + `\` + sig
		mac, ok := regBinary(syscall.HKEY_LOCAL_MACHINE, path, "DefaultGatewayMac")
		if !ok || len(mac) != 6 || strings.ReplaceAll(normMAC(mac), ":", "") != want {
			continue
		}
		guid, ok := regString(syscall.HKEY_LOCAL_MACHINE, path, "ProfileGuid")
		if !ok {
			continue
		}
		if cat, ok := regDword(syscall.HKEY_LOCAL_MACHINE, networkListProfiles+guid, "Category"); ok {
			return cat, true
		}
	}
	return 0, false
}

func joinedToDomain() bool {
	if procNetGetJoinInfo.Find() != nil {
		return false
	}
	var name *uint16
	var status uint32
	r, _, _ := procNetGetJoinInfo.Call(0, uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&status)))
	if name != nil {
		_, _, _ = procNetAPIBufferFree.Call(uintptr(unsafe.Pointer(name)))
	}
	return r == 0 && status == netSetupDomainName
}

// mdmEnrolled: an enrollment with a management provider, the way Intune and
// other device management register a computer.
func mdmEnrolled() bool {
	for _, sub := range regSubkeys(syscall.HKEY_LOCAL_MACHINE, enrollmentsKey) {
		if p, ok := regString(syscall.HKEY_LOCAL_MACHINE, enrollmentsKey+`\`+sub, "ProviderID"); ok && p != "" {
			return true
		}
	}
	return false
}

func regOpen(root syscall.Handle, path string) (syscall.Handle, bool) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, false
	}
	var h syscall.Handle
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ|keyWow64_64, &h) != nil {
		return 0, false
	}
	return h, true
}

func regValue(root syscall.Handle, path, name string) (uint32, []byte, bool) {
	h, ok := regOpen(root, path)
	if !ok {
		return 0, nil, false
	}
	defer syscall.RegCloseKey(h)
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, nil, false
	}
	var typ, size uint32
	if syscall.RegQueryValueEx(h, n, nil, &typ, nil, &size) != nil || size == 0 || size > 4096 {
		return 0, nil, false
	}
	buf := make([]byte, size)
	if syscall.RegQueryValueEx(h, n, nil, &typ, &buf[0], &size) != nil {
		return 0, nil, false
	}
	return typ, buf[:size], true
}

func regString(root syscall.Handle, path, name string) (string, bool) {
	typ, b, ok := regValue(root, path, name)
	if !ok || (typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ) || len(b) < 2 {
		return "", false
	}
	u := unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)
	return strings.TrimRight(syscall.UTF16ToString(u), "\x00"), true
}

func regBinary(root syscall.Handle, path, name string) ([]byte, bool) {
	typ, b, ok := regValue(root, path, name)
	return b, ok && typ == syscall.REG_BINARY
}

func regDword(root syscall.Handle, path, name string) (uint32, bool) {
	typ, b, ok := regValue(root, path, name)
	if !ok || typ != syscall.REG_DWORD || len(b) != 4 {
		return 0, false
	}
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24, true
}

func regSubkeys(root syscall.Handle, path string) []string {
	h, ok := regOpen(root, path)
	if !ok {
		return nil
	}
	defer syscall.RegCloseKey(h)
	var out []string
	for i := uint32(0); i < 1024; i++ {
		buf := make([]uint16, 256)
		n := uint32(len(buf))
		if syscall.RegEnumKeyEx(h, i, &buf[0], &n, nil, nil, nil, nil) != nil {
			break
		}
		out = append(out, syscall.UTF16ToString(buf[:n]))
	}
	return out
}
