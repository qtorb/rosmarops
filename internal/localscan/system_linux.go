//go:build linux

package localscan

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net/netip"
	"os"
	"strings"
)

// readSystem reads the default route from /proc/net/route and the
// neighbour table from /proc/net/arp. Both are files the kernel keeps; no
// packet is sent.
func readSystem() (route, []neighbourEntry, error) {
	rf, err := os.Open("/proc/net/route")
	if err != nil {
		return route{}, nil, fmt.Errorf("%w: %v", ErrNoNetwork, err)
	}
	defer rf.Close()
	r, err := parseRoutes(rf)
	if err != nil {
		return route{}, nil, err
	}
	af, err := os.Open("/proc/net/arp")
	if err != nil {
		return route{}, nil, fmt.Errorf("%w: %v", ErrNoNetwork, err)
	}
	defer af.Close()
	return r, parseARP(af), nil
}

// parseRoutes finds the IPv4 default route with a gateway and the lowest
// metric in /proc/net/route.
func parseRoutes(rd io.Reader) (route, error) {
	sc := bufio.NewScanner(rd)
	best, bestMetric := route{}, -1
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		f := strings.Fields(sc.Text())
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		var flags, metric int
		if _, err := fmt.Sscanf(f[3], "%x", &flags); err != nil || flags&0x3 != 0x3 { // RTF_UP | RTF_GATEWAY
			continue
		}
		if _, err := fmt.Sscanf(f[6], "%d", &metric); err != nil {
			continue
		}
		raw, err := hex.DecodeString(f[2])
		if err != nil || len(raw) != 4 {
			continue
		}
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], binary.BigEndian.Uint32(raw))
		gw := netip.AddrFrom4(b)
		if bestMetric < 0 || metric < bestMetric {
			best, bestMetric = route{iface: f[0], gateway: gw}, metric
		}
	}
	if bestMetric < 0 {
		return route{}, fmt.Errorf("%w: no IPv4 default route", ErrNoNetwork)
	}
	return best, nil
}

// parseARP reads /proc/net/arp: complete entries only (flag 0x2).
func parseARP(rd io.Reader) []neighbourEntry {
	sc := bufio.NewScanner(rd)
	var out []neighbourEntry
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		f := strings.Fields(sc.Text())
		if len(f) < 6 {
			continue
		}
		var flags int
		if _, err := fmt.Sscanf(f[2], "0x%x", &flags); err != nil || flags&0x2 == 0 {
			continue
		}
		a, err := netip.ParseAddr(f[0])
		mac := parseMAC(f[3])
		if err != nil || mac == "" {
			continue
		}
		out = append(out, neighbourEntry{Neighbour: Neighbour{Addr: a, MAC: mac}, iface: f[5]})
	}
	return out
}
