package localscan

import (
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func homeNet() Network {
	return Network{
		Interface: "eth0", Address: netip.MustParseAddr("192.168.1.10"),
		Prefix: netip.MustParsePrefix("192.168.1.10/24"), Gateway: netip.MustParseAddr("192.168.1.1"),
		GatewayMAC: "aa:bb:cc:00:00:01",
	}
}

func TestContains(t *testing.T) {
	n := homeNet()
	for a, want := range map[string]bool{
		"192.168.1.1": true, "192.168.1.254": true,
		"192.168.1.0": false, "192.168.1.255": false, "192.168.2.1": false,
		"203.0.113.5": false, "8.8.8.8": false, "224.0.0.251": false,
	} {
		if got := n.Contains(netip.MustParseAddr(a)); got != want {
			t.Errorf("Contains(%s) = %v", a, got)
		}
	}
	pub := Network{Prefix: netip.MustParsePrefix("203.0.113.0/24")}
	if pub.Contains(netip.MustParseAddr("203.0.113.5")) {
		t.Error("a public subnet's addresses are never inside the network")
	}
}

func TestPacerAllowsFivePerSecond(t *testing.T) {
	clock := time.Unix(0, 0)
	p := &pacer{
		now: func() time.Time { return clock },
		sleep: func(_ context.Context, d time.Duration) error {
			clock = clock.Add(d)
			return nil
		},
	}
	var at []time.Time
	for i := 0; i < 23; i++ {
		// Every fourth send takes 300 ms to leave, as on a busy computer: the
		// next sends still count from when it left.
		err := p.send(context.Background(), func() error {
			if i%4 == 0 {
				clock = clock.Add(300 * time.Millisecond)
			}
			at = append(at, clock)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		clock = clock.Add(time.Millisecond)
	}
	for i := MaxSendsPerSecond; i < len(at); i++ {
		if at[i].Sub(at[i-MaxSendsPerSecond]) < time.Second {
			t.Fatalf("send %d is within a second of send %d", i, i-MaxSendsPerSecond)
		}
	}
	if p.sends() != 23 {
		t.Fatalf("sends = %d", p.sends())
	}
}

func TestPacerStopsWithContext(t *testing.T) {
	p := newPacer()
	ctx, cancel := context.WithCancel(context.Background())
	for i := 0; i < MaxSendsPerSecond; i++ {
		if err := p.send(ctx, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	cancel()
	sent := false
	if err := p.send(ctx, func() error { sent = true; return nil }); err == nil || sent {
		t.Fatal("a cancelled scan must not send")
	}
	if p.sends() != MaxSendsPerSecond {
		t.Fatalf("sends = %d", p.sends())
	}
}

func TestMDNSQuery(t *testing.T) {
	q := mdnsQuery(7)
	if binary.BigEndian.Uint16(q[4:]) != uint16(len(mdnsServices)) {
		t.Fatal("question count")
	}
	if !strings.Contains(string(q), "_dns-sd") || len(q) > 512 {
		t.Fatalf("query of %d bytes", len(q))
	}
}

// dnsName appends a name in DNS wire form.
func dnsName(b []byte, name string) []byte {
	for _, l := range strings.Split(name, ".") {
		b = append(b, byte(len(l)))
		b = append(b, l...)
	}
	return append(b, 0)
}

func rr(b []byte, name []byte, typ uint16, rdata []byte) []byte {
	b = append(b, name...)
	b = binary.BigEndian.AppendUint16(b, typ)
	b = binary.BigEndian.AppendUint16(b, 1)
	b = binary.BigEndian.AppendUint32(b, 120)
	b = binary.BigEndian.AppendUint16(b, uint16(len(rdata)))
	return append(b, rdata...)
}

func TestParseMDNS(t *testing.T) {
	msg := make([]byte, 12)
	msg[2] = 0x84
	binary.BigEndian.PutUint16(msg[6:], 4)
	// PTR _googlecast._tcp.local → Living Room._googlecast._tcp.local, the
	// target compressed against the owner name at offset 12.
	owner := dnsName(nil, "_googlecast._tcp.local")
	ptr := append([]byte{11}, "Living Room"...)
	ptr = append(ptr, 0xC0, 12)
	msg = rr(msg, owner, dnsTypePTR, ptr)
	srv := []byte{0, 0, 0, 0, 0x1f, 0x49}
	srv = dnsName(srv, "Chromecast-abc.local")
	msg = rr(msg, dnsName(nil, "Living Room._googlecast._tcp.local"), dnsTypeSRV, srv)
	msg = rr(msg, dnsName(nil, "Chromecast-abc.local"), dnsTypeA, []byte{192, 168, 1, 40})
	txt := append([]byte{8}, "md=Cast3"...)
	msg = rr(msg, dnsName(nil, "Living Room._googlecast._tcp.local"), dnsTypeTXT, txt)

	a, err := parseMDNS(msg)
	if err != nil {
		t.Fatal(err)
	}
	if a.model != "Cast3" {
		t.Errorf("model = %q", a.model)
	}
	joined := strings.Join(a.names, ",")
	if !strings.Contains(joined, "Living Room") || !strings.Contains(joined, "Chromecast-abc") {
		t.Errorf("names = %v", a.names)
	}
	if a.services[0] != "_googlecast._tcp" {
		t.Errorf("services = %v", a.services)
	}
}

func TestParseMDNSRejectsLoopsAndTruncation(t *testing.T) {
	loop := make([]byte, 12)
	loop[2] = 0x84
	binary.BigEndian.PutUint16(loop[6:], 1)
	loop = append(loop, 0xC0, 12) // a name that points at itself
	if _, err := parseMDNS(loop); err == nil {
		t.Error("a pointer loop must be refused")
	}
	if _, err := parseMDNS([]byte{0, 0, 0x84}); err == nil {
		t.Error("a short message must be refused")
	}
	q := mdnsQuery(1) // a query, not an answer
	if _, err := parseMDNS(q); err == nil {
		t.Error("a query must be refused")
	}
}

func TestParseSSDP(t *testing.T) {
	msg := "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nLOCATION: http://192.168.1.50:49152/desc.xml\r\n" +
		"SERVER: Linux/3.x UPnP/1.0 Sonos/70\r\nST: urn:schemas-upnp-org:device:ZonePlayer:1\r\nUSN: uuid:x\r\n\r\n"
	a, ok := parseSSDP([]byte(msg))
	if !ok || a.location != "http://192.168.1.50:49152/desc.xml" || a.service != "ZonePlayer" {
		t.Fatalf("answer = %+v %v", a, ok)
	}
	if _, ok := parseSSDP([]byte("M-SEARCH * HTTP/1.1\r\n\r\n")); ok {
		t.Fatal("a search is not an answer")
	}
}

func TestUPnPTargetOnlyPlainHTTPInsideTheNetwork(t *testing.T) {
	n := homeNet()
	for loc, want := range map[string]error{
		"http://192.168.1.50:49152/desc.xml": nil,
		"http://192.168.1.50/desc.xml":       nil,
		"http://203.0.113.5:80/desc.xml":     errUPnPOutside,
		"http://192.168.2.50/desc.xml":       errUPnPOutside,
		"http://10.0.0.5/desc.xml":           errUPnPOutside,
		"http://192.168.1.255/desc.xml":      errUPnPOutside,
		"https://192.168.1.50/desc.xml":      errUPnPURL,
		"http://user:pw@192.168.1.50/d.xml":  errUPnPURL,
		"http://printer.local/desc.xml":      errUPnPURL,
		"http://example.com/desc.xml":        errUPnPURL,
		"file:///etc/passwd":                 errUPnPURL,
		"http://[fe80::1]/desc.xml":          errUPnPOutside,
		"http://[::ffff:203.0.113.5]/d.xml":  errUPnPOutside,
		"http://[::ffff:192.168.1.50]/d.xml": nil,
	} {
		_, err := upnpTarget(n, loc)
		if !errors.Is(err, want) && !(err == nil && want == nil) {
			t.Errorf("%s: err = %v, want %v", loc, err, want)
		}
	}
}

// loopbackNetwork points the network checks at 127.0.0.1, where the test
// serves descriptions.
func loopbackNetwork(t *testing.T) Network {
	t.Helper()
	old := inNetwork
	inNetwork = func(_ Network, a netip.Addr) bool { return a == netip.MustParseAddr("127.0.0.1") }
	t.Cleanup(func() { inNetwork = old })
	return Network{Address: netip.MustParseAddr("127.0.0.1"), Prefix: netip.MustParsePrefix("127.0.0.0/8")}
}

const description = `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>
<friendlyName>Living room TV</friendlyName><manufacturer>Example</manufacturer>
<modelName>TV 55</modelName><modelNumber>X1</modelNumber></device></root>`

func TestReadUPnP(t *testing.T) {
	n := loopbackNetwork(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("the request must carry no credentials")
		}
		_, _ = w.Write([]byte(description))
	}))
	defer srv.Close()
	p := newPacer()
	d, err := readUPnP(context.Background(), upnpClient(n, p), n, srv.URL+"/desc.xml")
	if err != nil {
		t.Fatal(err)
	}
	if d.FriendlyName != "Living room TV" || d.ModelName != "TV 55" {
		t.Fatalf("device = %+v", d)
	}
	if p.sends() != 1 {
		t.Fatalf("one connection is one send, got %d", p.sends())
	}
}

func TestReadUPnPRefusesRedirects(t *testing.T) {
	n := loopbackNetwork(t)
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other.xml" {
			hit = true
		}
		http.Redirect(w, r, "/other.xml", http.StatusFound)
	}))
	defer srv.Close()
	_, err := readUPnP(context.Background(), upnpClient(n, newPacer()), n, srv.URL+"/desc.xml")
	if !errors.Is(err, errUPnPRedirect) || hit {
		t.Fatalf("err = %v, followed = %v", err, hit)
	}
}

func TestReadUPnPStopsAtThreeSeconds(t *testing.T) {
	n := loopbackNetwork(t)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	start := time.Now()
	_, err := readUPnP(context.Background(), upnpClient(n, newPacer()), n, srv.URL+"/desc.xml")
	if err == nil {
		t.Fatal("a description that never comes must fail")
	}
	if took := time.Since(start); took > UPnPTimeout+time.Second {
		t.Fatalf("took %v", took)
	}
}

func TestReadUPnPRefusesMoreThan64KB(t *testing.T) {
	n := loopbackNetwork(t)
	big := description + strings.Repeat(" ", UPnPMaxBytes)
	for _, chunked := range []bool{false, true} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if chunked {
				w.(http.Flusher).Flush() // no Content-Length: the limit is the reader's
			}
			_, _ = w.Write([]byte(big))
		}))
		_, err := readUPnP(context.Background(), upnpClient(n, newPacer()), n, srv.URL+"/desc.xml")
		srv.Close()
		if !errors.Is(err, errUPnPTooLarge) {
			t.Fatalf("chunked=%v: err = %v", chunked, err)
		}
	}
	exact := strings.Repeat(" ", UPnPMaxBytes-len(description)) + description
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(exact))
	}))
	defer srv.Close()
	if _, err := readUPnP(context.Background(), upnpClient(n, newPacer()), n, srv.URL+"/desc.xml"); err != nil {
		t.Fatalf("exactly 64 KB must be read: %v", err)
	}
}

func TestUPnPClientRefusesAddressesOutsideAtDialTime(t *testing.T) {
	n := homeNet()
	p := newPacer()
	c := upnpClient(n, p)
	for _, u := range []string{"http://203.0.113.5/desc.xml", "http://127.0.0.1:1/desc.xml"} {
		_, err := c.Get(u)
		if !errors.Is(err, errUPnPOutside) {
			t.Errorf("%s: err = %v", u, err)
		}
	}
	if p.sends() != 0 {
		t.Fatalf("a refused address is not a send, got %d", p.sends())
	}
}

func TestManufacturer(t *testing.T) {
	if got := Manufacturer("00:d0:ef:12:34:56"); got != "IGT" {
		t.Errorf("Manufacturer = %q", got)
	}
	if got := Manufacturer("02:d0:ef:12:34:56"); got != "" || !Randomized("02:d0:ef:12:34:56") {
		t.Errorf("a locally administered address has no manufacturer: %q", got)
	}
	if Manufacturer("nonsense") != "" {
		t.Error("nonsense has no manufacturer")
	}
}

func TestCleanKeepsAnnouncedTextPrintable(t *testing.T) {
	if got := clean("TV\x1b[31m\u0085 " + strings.Repeat("x", 200)); strings.ContainsAny(got, "\x1b\u0085") || len([]rune(got)) > 80 {
		t.Fatalf("clean = %q", got)
	}
}

func TestScanRefusesAnUnidentifiedNetwork(t *testing.T) {
	n := homeNet()
	n.GatewayMAC = ""
	if _, err := Scan(context.Background(), n, nil); !errors.Is(err, ErrNoNetwork) {
		t.Fatalf("err = %v", err)
	}
}

// A send that fails still counts, and its error is the caller's.
func TestPacerCountsFailedSends(t *testing.T) {
	p := newPacer()
	boom := errors.New("refused")
	if err := p.send(context.Background(), func() error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if p.sends() != 1 {
		t.Fatalf("sends = %d", p.sends())
	}
}
