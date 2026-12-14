package localscan

import (
	"bufio"
	"bytes"
	"net/http"
	"strings"
)

// ssdpGroup is SSDP's IPv4 group and port.
const ssdpGroup = "239.255.255.250:1900"

// ssdpSearch is the one SSDP search: every device and service, answers
// within 2 seconds.
var ssdpSearch = []byte("M-SEARCH * HTTP/1.1\r\n" +
	"HOST: 239.255.255.250:1900\r\n" +
	"MAN: \"ssdp:discover\"\r\n" +
	"MX: 2\r\n" +
	"ST: ssdp:all\r\n\r\n")

// ssdpAnswer is what one SSDP response says: where its description is, and
// the device or service type it answered for.
type ssdpAnswer struct {
	location string
	service  string
	server   string
}

// parseSSDP reads one SSDP response (an HTTP response over UDP).
func parseSSDP(msg []byte) (ssdpAnswer, bool) {
	resp, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(msg)), nil)
	if err != nil {
		return ssdpAnswer{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ssdpAnswer{}, false
	}
	return ssdpAnswer{
		location: strings.TrimSpace(resp.Header.Get("Location")),
		service:  ssdpType(resp.Header.Get("St")),
		server:   strings.TrimSpace(resp.Header.Get("Server")),
	}, true
}

// ssdpType shortens a search target: "urn:schemas-upnp-org:device:MediaRenderer:1"
// → "MediaRenderer"; upnp:rootdevice and uuid: targets say nothing.
func ssdpType(st string) string {
	st = strings.TrimSpace(st)
	if !strings.HasPrefix(st, "urn:") {
		return ""
	}
	p := strings.Split(st, ":")
	if len(p) >= 5 && (p[2] == "device" || p[2] == "service") {
		return p[3]
	}
	return ""
}
