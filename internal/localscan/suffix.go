//go:build windows || linux

package localscan

import "strings"

// homeSuffixes are the DNS suffixes home routers hand out. Any other suffix,
// even one ending in a home suffix (company directories often end in
// ".local"), makes the computer look like an organisation's: asking one more
// question on a home network costs less than scanning an office without
// permission.
var homeSuffixes = []string{
	"local", "lan", "home", "home.arpa", "localdomain", "internal", "domain",
	"fritz.box", "speedport.ip", "box", "router", "gateway", "station",
	"modem", "dlink", "lan.local",
}

// corporateSuffix reports a DNS suffix that is not a home router's.
func corporateSuffix(s string) bool {
	s = strings.ToLower(strings.Trim(strings.TrimSpace(s), "."))
	if s == "" {
		return false
	}
	for _, h := range homeSuffixes {
		if s == h {
			return false
		}
	}
	return true
}
