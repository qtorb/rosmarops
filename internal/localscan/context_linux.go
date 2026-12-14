//go:build linux

package localscan

import (
	"bufio"
	"os"
	"strings"
)

// look on Linux: there is no network profile; the computer looks like an
// organisation's when it is joined to a directory (SSSD, a Kerberos host
// key) or its DNS search suffix is not a home one.
func look(Network) Context {
	var c Context
	for _, p := range []string{"/etc/sssd/sssd.conf", "/etc/krb5.keytab"} {
		if _, err := os.Stat(p); err == nil {
			c.Organisation = append(c.Organisation, "directory")
			break
		}
	}
	if f, err := os.Open("/etc/resolv.conf"); err == nil {
		defer f.Close()
		if searchIsCorporate(f) {
			c.Organisation = append(c.Organisation, "dns_suffix")
		}
	}
	return c
}

func searchIsCorporate(f *os.File) bool {
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 || (fields[0] != "search" && fields[0] != "domain") {
			continue
		}
		for _, d := range fields[1:] {
			if corporateSuffix(d) {
				return true
			}
		}
	}
	return false
}
