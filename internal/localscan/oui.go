package localscan

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"strings"
	"sync"
)

// oui.txt.gz is the IEEE MA-L listing reduced to "AABBCC\tOrganization"
// lines by tools/ouitable. The IEEE does not restrict its distribution.
//
//go:embed oui.txt.gz
var ouiGz []byte

var (
	ouiOnce  sync.Once
	ouiTable map[string]string
)

// Manufacturer names the organisation the first three bytes of a hardware
// address are assigned to, or "" when the address is unknown or locally
// administered (phones and computers that hide their address use those).
func Manufacturer(mac string) string {
	mac = parseMAC(mac)
	if mac == "" || Randomized(mac) {
		return ""
	}
	ouiOnce.Do(loadOUI)
	key := strings.ToUpper(strings.ReplaceAll(mac[:8], ":", ""))
	return ouiTable[key]
}

// Randomized reports whether a hardware address is locally administered,
// which is how phones and laptops hide their real one on each network.
func Randomized(mac string) bool {
	mac = parseMAC(mac)
	if mac == "" {
		return false
	}
	var first byte
	fmt.Sscanf(mac[:2], "%02x", &first)
	return first&0x02 != 0
}

func loadOUI() {
	ouiTable = map[string]string{}
	zr, err := gzip.NewReader(bytes.NewReader(ouiGz))
	if err != nil {
		return
	}
	sc := bufio.NewScanner(zr)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "\t"); ok {
			ouiTable[k] = v
		}
	}
}
