//go:build linux

package localscan

import (
	"net/netip"
	"strings"
	"testing"
)

const procRoute = `Iface	Destination	Gateway 	Flags	RefCnt	Use	Metric	Mask		MTU	Window	IRTT
wlan0	00000000	0101A8C0	0003	0	0	600	00000000	0	0	0
eth0	00000000	0102A8C0	0003	0	0	100	00000000	0	0	0
eth0	0002A8C0	00000000	0001	0	0	100	00FFFFFF	0	0	0
tun0	00000000	00000000	0001	0	0	50	00000000	0	0	0
`

func TestParseRoutesPicksLowestMetricGatewayRoute(t *testing.T) {
	r, err := parseRoutes(strings.NewReader(procRoute))
	if err != nil {
		t.Fatal(err)
	}
	if r.iface != "eth0" || r.gateway != netip.MustParseAddr("192.168.2.1") {
		t.Fatalf("route = %+v", r)
	}
}

func TestParseRoutesWithoutDefault(t *testing.T) {
	if _, err := parseRoutes(strings.NewReader(strings.SplitN(procRoute, "\n", 2)[0] + "\n")); err == nil {
		t.Fatal("no default route must be an error")
	}
}

func TestParseARPKeepsCompleteEntries(t *testing.T) {
	const arp = `IP address       HW type     Flags       HW address            Mask     Device
192.168.2.1      0x1         0x2         aa:bb:cc:00:00:01     *        eth0
192.168.2.20     0x1         0x0         00:00:00:00:00:00     *        eth0
192.168.2.30     0x1         0x6         00:D0:EF:12:34:56     *        eth0
`
	got := parseARP(strings.NewReader(arp))
	if len(got) != 2 {
		t.Fatalf("entries = %+v", got)
	}
	if got[1].MAC != "00:d0:ef:12:34:56" || got[1].iface != "eth0" {
		t.Fatalf("entry = %+v", got[1])
	}
}
