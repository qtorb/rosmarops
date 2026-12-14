package localscan

import (
	"encoding/binary"
	"fmt"
	"net/netip"
)

// The tables Windows' IP Helper API returns, read without any Windows call
// so the reading can be tested on every system.

func addr4(b []byte) netip.Addr {
	var a [4]byte
	copy(a[:], b)
	return netip.AddrFrom4(a)
}

// parseForwardTable finds the IPv4 default route with the lowest metric in
// a MIB_IPFORWARDTABLE: a count, then rows of 14 four-byte fields
// (destination, mask, policy, next hop, interface index, type, protocol,
// age, next-hop AS, five metrics). Addresses are in network order.
func parseForwardTable(b []byte) (route, error) {
	const rowLen = 14 * 4
	if len(b) < 4 {
		return route{}, fmt.Errorf("%w: no IPv4 default route", ErrNoNetwork)
	}
	n := int(binary.LittleEndian.Uint32(b))
	best, bestMetric := route{}, int64(-1)
	for i := 0; i < n && 4+(i+1)*rowLen <= len(b); i++ {
		row := b[4+i*rowLen : 4+(i+1)*rowLen]
		dest, mask, hop := addr4(row[0:4]), addr4(row[4:8]), addr4(row[12:16])
		if !dest.IsUnspecified() || !mask.IsUnspecified() || hop.IsUnspecified() {
			continue
		}
		metric := int64(binary.LittleEndian.Uint32(row[36:40]))
		if bestMetric < 0 || metric < bestMetric {
			best, bestMetric = route{index: int(binary.LittleEndian.Uint32(row[16:20])), gateway: hop}, metric
		}
	}
	if bestMetric < 0 {
		return route{}, fmt.Errorf("%w: no IPv4 default route", ErrNoNetwork)
	}
	return best, nil
}

// parseNetTable reads a MIB_IPNETTABLE: a count, then rows of interface
// index, address length, 8 address bytes, IPv4 address and type. Only
// dynamic (3) and static (4) entries are kept.
func parseNetTable(b []byte) []neighbourEntry {
	const rowLen = 24
	if len(b) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(b))
	var out []neighbourEntry
	for i := 0; i < n && 4+(i+1)*rowLen <= len(b); i++ {
		row := b[4+i*rowLen : 4+(i+1)*rowLen]
		typ := binary.LittleEndian.Uint32(row[20:24])
		if typ != 3 && typ != 4 {
			continue
		}
		l := int(binary.LittleEndian.Uint32(row[4:8]))
		if l != 6 {
			continue
		}
		mac := normMAC(row[8:14])
		if mac == "" {
			continue
		}
		out = append(out, neighbourEntry{
			Neighbour: Neighbour{Addr: addr4(row[16:20]), MAC: mac},
			index:     int(binary.LittleEndian.Uint32(row[0:4])),
		})
	}
	return out
}
