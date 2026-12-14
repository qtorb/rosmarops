package localscan

import (
	"encoding/binary"
	"errors"
	"strings"
)

// mdnsGroup is mDNS's IPv4 group and port.
const mdnsGroup = "224.0.0.251:5353"

// mdnsServices are the service types asked for in the one mDNS query: the
// DNS-SD list of every service type, and the ones home devices announce
// most (printers, speakers, TVs, cast devices, HomeKit, Matter, file
// shares, Home Assistant). One packet carries them all.
var mdnsServices = []string{
	"_services._dns-sd._udp.local",
	"_device-info._tcp.local",
	"_workstation._tcp.local",
	"_http._tcp.local",
	"_ipp._tcp.local",
	"_printer._tcp.local",
	"_pdl-datastream._tcp.local",
	"_airplay._tcp.local",
	"_raop._tcp.local",
	"_googlecast._tcp.local",
	"_spotify-connect._tcp.local",
	"_hap._tcp.local",
	"_companion-link._tcp.local",
	"_smb._tcp.local",
	"_sonos._tcp.local",
	"_matter._tcp.local",
	"_esphomelib._tcp.local",
	"_home-assistant._tcp.local",
}

const (
	dnsTypeA   = 1
	dnsTypePTR = 12
	dnsTypeTXT = 16
	dnsTypeSRV = 33
	dnsClassIN = 1
	// dnsQU asks for a unicast answer (RFC 6762 §5.4). The query also
	// comes from a port other than 5353, so responders answer it as a
	// legacy unicast query, to the socket that asked.
	dnsQU = 0x8000
)

// mdnsQuery is the one mDNS query: every service type of mdnsServices, as
// PTR questions in a single message.
func mdnsQuery(id uint16) []byte {
	b := make([]byte, 12, 512)
	binary.BigEndian.PutUint16(b[0:], id)
	binary.BigEndian.PutUint16(b[4:], uint16(len(mdnsServices)))
	for _, name := range mdnsServices {
		for _, label := range strings.Split(name, ".") {
			b = append(b, byte(len(label)))
			b = append(b, label...)
		}
		b = append(b, 0)
		b = binary.BigEndian.AppendUint16(b, dnsTypePTR)
		b = binary.BigEndian.AppendUint16(b, dnsClassIN|dnsQU)
	}
	return b
}

// mdnsAnswer is what one mDNS response says about the device that sent it.
type mdnsAnswer struct {
	names    []string
	services []string
	model    string
}

var errDNS = errors.New("malformed DNS message")

// parseMDNS reads one mDNS response: instance names from PTR records, the
// host names of A and SRV records, the service types, and a model from a
// TXT record's md=, model= or ty= key. Everything else is ignored.
func parseMDNS(msg []byte) (mdnsAnswer, error) {
	var out mdnsAnswer
	if len(msg) < 12 {
		return out, errDNS
	}
	if msg[2]&0x80 == 0 { // not a response
		return out, errDNS
	}
	qd := int(binary.BigEndian.Uint16(msg[4:]))
	rr := int(binary.BigEndian.Uint16(msg[6:])) + int(binary.BigEndian.Uint16(msg[8:])) + int(binary.BigEndian.Uint16(msg[10:]))
	off := 12
	for i := 0; i < qd; i++ {
		_, n, err := readName(msg, off)
		if err != nil || n+4 > len(msg) {
			return out, errDNS
		}
		off = n + 4
	}
	for i := 0; i < rr && i < 200; i++ {
		owner, n, err := readName(msg, off)
		if err != nil || n+10 > len(msg) {
			return out, errDNS
		}
		typ := binary.BigEndian.Uint16(msg[n:])
		rdlen := int(binary.BigEndian.Uint16(msg[n+8:]))
		start := n + 10
		if start+rdlen > len(msg) {
			return out, errDNS
		}
		switch typ {
		case dnsTypePTR:
			target, _, err := readName(msg, start)
			if err != nil {
				break
			}
			if owner == "_services._dns-sd._udp.local" {
				out.services = append(out.services, serviceOf(target+".x"))
			} else {
				out.services = append(out.services, serviceOf("x."+owner))
				out.names = append(out.names, instanceOf(target))
			}
		case dnsTypeSRV:
			if rdlen > 6 {
				if target, _, err := readName(msg, start+6); err == nil {
					out.names = append(out.names, hostOf(target))
				}
			}
			out.services = append(out.services, serviceOf(owner))
		case dnsTypeA:
			out.names = append(out.names, hostOf(owner))
		case dnsTypeTXT:
			if m := txtModel(msg[start : start+rdlen]); m != "" && out.model == "" {
				out.model = m
			}
		}
		off = start + rdlen
	}
	return out, nil
}

// readName reads a possibly compressed DNS name at off; it returns the name
// and the offset after it in the message (not after a pointer's target).
func readName(msg []byte, off int) (string, int, error) {
	var labels []string
	end, jumps := -1, 0
	for {
		if off >= len(msg) {
			return "", 0, errDNS
		}
		l := int(msg[off])
		switch {
		case l == 0:
			if end < 0 {
				end = off + 1
			}
			return strings.Join(labels, "."), end, nil
		case l&0xC0 == 0xC0:
			if off+1 >= len(msg) || jumps > 20 {
				return "", 0, errDNS
			}
			if end < 0 {
				end = off + 2
			}
			off = int(binary.BigEndian.Uint16(msg[off:]) & 0x3FFF)
			jumps++
		case l&0xC0 != 0:
			return "", 0, errDNS
		default:
			if off+1+l > len(msg) || len(labels) > 40 {
				return "", 0, errDNS
			}
			labels = append(labels, string(msg[off+1:off+1+l]))
			off += 1 + l
		}
	}
}

// serviceOf is the service type of an instance or service name:
// "Living Room._googlecast._tcp.local" → "_googlecast._tcp".
func serviceOf(name string) string {
	parts := strings.Split(strings.TrimSuffix(name, ".local"), ".")
	for i := 0; i+1 < len(parts); i++ {
		if strings.HasPrefix(parts[i], "_") && (parts[i+1] == "_tcp" || parts[i+1] == "_udp") {
			return parts[i] + "." + parts[i+1]
		}
	}
	return ""
}

// instanceOf is an instance name without its service type and domain.
func instanceOf(name string) string {
	if s := serviceOf(name); s != "" {
		if i := strings.Index(name, "."+s); i > 0 {
			return name[:i]
		}
	}
	return ""
}

// hostOf is a host name without ".local".
func hostOf(name string) string {
	name = strings.TrimSuffix(strings.TrimSuffix(name, "."), ".local")
	if strings.HasPrefix(name, "_") {
		return ""
	}
	return name
}

// txtModel is the value of a md=, model= or ty= key in a TXT record.
func txtModel(rd []byte) string {
	for i := 0; i < len(rd); {
		l := int(rd[i])
		if i+1+l > len(rd) {
			return ""
		}
		kv := string(rd[i+1 : i+1+l])
		i += 1 + l
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch strings.ToLower(k) {
		case "md", "model", "ty":
			return v
		}
	}
	return ""
}
