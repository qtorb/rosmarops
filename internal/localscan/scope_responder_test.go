package localscan

import (
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestScopeResponder is not a test of its own: tests/trust/localscan_scope_test.go
// runs it inside a network namespace as the devices of a pretend home
// network, while it traces the real binary. The trust test package cannot
// import the network packages, so the devices live here.
//
// Devices: 10.77.0.3 answers mDNS and SSDP and serves its UPnP description;
// 10.77.0.10 to 10.77.0.19 answer SSDP with their own description, so the
// scan has more than five descriptions to read and must pace them; and
// 203.0.113.5, a public address reachable from the namespace, appears as a
// description address in an answer and as the sender of another. Every
// request the description server gets is appended to the hits file.
func TestScopeResponder(t *testing.T) {
	if os.Getenv("LOCALSCAN_SCOPE_RESPONDER") != "1" {
		t.Skip("run by tests/trust/localscan_scope_test.go only")
	}
	dir := os.Getenv("LOCALSCAN_SCOPE_DIR")
	hits, err := os.OpenFile(dir+"/hits", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer hits.Close()

	ln, err := net.Listen("tcp4", "0.0.0.0:8080")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			local := r.Context().Value(http.LocalAddrContextKey).(net.Addr).String()
			fmt.Fprintf(hits, "%s %s\n", local, r.URL.Path)
			host, _, _ := strings.Cut(local, ":")
			fmt.Fprintf(w, `<?xml version="1.0"?><root><device><friendlyName>Scope device %s</friendlyName><modelName>Scope model</modelName></device></root>`, host)
		}))
	}()

	ifi, err := net.InterfaceByName("v1")
	if err != nil {
		t.Fatal(err)
	}
	mdns, err := net.ListenMulticastUDP("udp4", ifi, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
	if err != nil {
		t.Fatal(err)
	}
	ssdp, err := net.ListenMulticastUDP("udp4", ifi, &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900})
	if err != nil {
		t.Fatal(err)
	}
	from := func(ip string) *net.UDPConn {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(ip)})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	device, public := from("10.77.0.3"), from("203.0.113.5")
	others := make([]*net.UDPConn, 0, 10)
	for i := 10; i < 20; i++ {
		others = append(others, from(fmt.Sprintf("10.77.0.%d", i)))
	}

	go func() {
		buf := make([]byte, 9000)
		for {
			n, to, err := mdns.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n < 12 || buf[2]&0x80 != 0 || to.IP.Equal(net.IPv4(10, 77, 0, 3)) {
				continue
			}
			_, _ = device.WriteToUDP(scopeMDNSAnswer(binary.BigEndian.Uint16(buf)), to)
		}
	}()
	go func() {
		buf := make([]byte, 9000)
		for {
			n, to, err := ssdp.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if !strings.HasPrefix(string(buf[:n]), "M-SEARCH") {
				continue
			}
			answer := func(c *net.UDPConn, location string) {
				_, _ = c.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nLOCATION: "+location+"\r\nST: urn:schemas-upnp-org:device:MediaRenderer:1\r\nUSN: uuid:scope\r\n\r\n"), to)
			}
			answer(device, "http://10.77.0.3:8080/desc.xml")
			// An answer pointing outside the network: never fetched.
			answer(device, "http://203.0.113.5:8080/outside.xml")
			// An answer from outside the network: never trusted.
			answer(public, "http://10.77.0.3:8080/from-outside.xml")
			for i, c := range others {
				answer(c, fmt.Sprintf("http://10.77.0.%d:8080/desc.xml", 10+i))
			}
		}
	}()

	if err := os.WriteFile(dir+"/ready", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(150 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(dir + "/done"); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// scopeMDNSAnswer is a legacy unicast answer: the query's id, a PTR for
// _http._tcp.local and the device's A record.
func scopeMDNSAnswer(id uint16) []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint16(b, id)
	b[2] = 0x84
	binary.BigEndian.PutUint16(b[6:], 2)
	name := func(b []byte, n string) []byte {
		for _, l := range strings.Split(n, ".") {
			b = append(b, byte(len(l)))
			b = append(b, l...)
		}
		return append(b, 0)
	}
	rr := func(b []byte, owner string, typ uint16, rdata []byte) []byte {
		b = name(b, owner)
		b = binary.BigEndian.AppendUint16(b, typ)
		b = binary.BigEndian.AppendUint16(b, 1)
		b = binary.BigEndian.AppendUint32(b, 10)
		b = binary.BigEndian.AppendUint16(b, uint16(len(rdata)))
		return append(b, rdata...)
	}
	b = rr(b, "_http._tcp.local", dnsTypePTR, name(nil, "Scope printer._http._tcp.local"))
	b = rr(b, "scope-printer.local", dnsTypeA, []byte{10, 77, 0, 3})
	return b
}
