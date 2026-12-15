package report

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/homestore"
)

// Marks no other part of a report could hold by chance.
const (
	homeMarkName  = "Marker-Den-TV-7731"
	homeMarkModel = "MarkerModel-5519"
	homeMarkMAC   = "3c:22:fb:77:31:55"
	homeMarkRoom  = "Marker-Attic-4410"
)

// sampleHome is a confirmed network with two scans: a router, a TV the
// person named, a printer, and a device that appeared in the last scan and
// says nothing about itself.
func sampleHome() (homestore.Networks, homestore.Devices, homestore.Names) {
	net := homestore.Network{Gateway: "192.168.1.1", GatewayMAC: "aa:bb:cc:00:00:01", ConfirmedAt: "2026-12-13T10:00:00Z"}
	prev, last := "2026-12-13T10:00:00Z", "2026-12-14T10:00:00Z"
	tv := homestore.Device{Address: "192.168.1.31", MAC: homeMarkMAC, Manufacturer: "Google, Inc.", Names: []string{homeMarkName}, Services: []string{"_googlecast._tcp"}, Model: homeMarkModel, FirstSeen: prev, LastSeen: last}
	ds := homestore.Devices{Version: 1, Inventory: []homestore.Inventory{{
		Network: net.ID(), LastScan: last, PreviousScan: prev,
		Devices: []homestore.Device{
			{Address: "192.168.1.1", MAC: "aa:bb:cc:00:00:01", Manufacturer: "Sagemcom", FirstSeen: prev, LastSeen: last},
			tv,
			{Address: "192.168.1.40", MAC: "00:80:77:aa:bb:cc", Manufacturer: "Brother", Names: []string{"Brother HL-L2350DW"}, Services: []string{"_ipp._tcp"}, FirstSeen: prev, LastSeen: last},
			{Address: "192.168.1.77", FirstSeen: last, LastSeen: last},
		},
	}}}
	var names homestore.Names
	names.Put(net.ID(), tv, "Den TV", homeMarkRoom, time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC))
	return homestore.Networks{Version: 1, Networks: []homestore.Network{net}}, ds, names
}

func TestNewHome(t *testing.T) {
	ns, ds, names := sampleHome()
	h := NewHome(ns, ds, names)
	if h == nil || len(h.Devices) != 4 {
		t.Fatalf("home: %+v", h)
	}
	by := map[string]HomeDevice{}
	for _, d := range h.Devices {
		by[d.Address] = d
	}
	if !by["192.168.1.1"].Router || by["192.168.1.31"].Router {
		t.Error("the router is the gateway, and only it")
	}
	if !by["192.168.1.77"].New || by["192.168.1.31"].New {
		t.Error("new is first seen after the previous scan")
	}
	if d := by["192.168.1.31"]; d.Name != "Den TV" || d.Room != homeMarkRoom || homeLabel(d) != "Den TV" {
		t.Errorf("the person's name and room come first: %+v", d)
	}
	if !homeUnidentified(by["192.168.1.77"]) || homeUnidentified(by["192.168.1.40"]) || homeUnidentified(by["192.168.1.1"]) {
		t.Error("unidentified: nothing announced, no maker, no name")
	}
	// An unconfirmed network is no home.
	if NewHome(homestore.Networks{}, ds, names) != nil {
		t.Error("a network the person did not confirm must not show")
	}
}

func TestHomeType(t *testing.T) {
	cases := []struct {
		d    HomeDevice
		want string
	}{
		{HomeDevice{Router: true}, homeRouter},
		{HomeDevice{Device: homestore.Device{Services: []string{"_ipp._tcp"}}}, homePrinter},
		{HomeDevice{Device: homestore.Device{Services: []string{"_googlecast._tcp"}}}, homeTV},
		{HomeDevice{Device: homestore.Device{Services: []string{"_sonos._tcp", "_raop._tcp"}}}, homeSpeaker},
		{HomeDevice{Device: homestore.Device{Services: []string{"_hap._tcp"}}}, homeSmart},
		{HomeDevice{Device: homestore.Device{Services: []string{"_companion-link._tcp"}}}, homeComputer},
		// A Mac receives AirPlay, but calls itself a MacBook.
		{HomeDevice{Device: homestore.Device{Names: []string{"Albert's MacBook Pro"}, Services: []string{"_airplay._tcp"}}}, homeComputer},
		{HomeDevice{Device: homestore.Device{Names: []string{"Apple TV"}, Services: []string{"_companion-link._tcp"}}}, homeTV},
		{HomeDevice{Device: homestore.Device{Services: []string{"urn:schemas-upnp-org:device:MediaRenderer:1"}}}, homeTV},
		{HomeDevice{Device: homestore.Device{Address: "192.168.1.9"}}, homeOther},
	}
	for _, c := range cases {
		if got, _ := homeType(c.d); got != c.want {
			t.Errorf("%+v: %s, want %s", c.d, got, c.want)
		}
	}
	if !privateMAC("da:11:22:33:44:55") || privateMAC("3c:22:fb:00:00:01") || privateMAC("") {
		t.Error("private: the locally administered bit")
	}
}

// homeV2 is a report with the sample home.
func homeV2() V2 {
	ns, ds, names := sampleHome()
	return V2{GeneratedAt: "2026-12-14T12:00:00Z", Home: NewHome(ns, ds, names)}
}

// TestHomeOnlyInHTML: the home shows in the HTML page's map and list, and
// in no output that is written as data or can leave the computer: the
// report's JSON and the AI export carry none of its devices.
func TestHomeOnlyInHTML(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	v := homeV2()
	var sb strings.Builder
	c := htmlCtx{v: v, cat: cat, sb: &sb, local: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)}
	c.renderHomeList()
	m := c.buildHome()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, mark := range []string{homeMarkModel, homeMarkMAC, homeMarkRoom} {
		if !strings.Contains(string(data), mark) {
			t.Errorf("the map's home lacks %s: the test would be vacuous", mark)
		}
	}
	if !strings.Contains(sb.String(), "Den TV") || !strings.Contains(sb.String(), homeMarkRoom) {
		t.Errorf("the list lacks the named TV: %s", sb.String())
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	ai := RenderAIExport(v, cat, "/h")
	for _, mark := range []string{homeMarkName, homeMarkModel, homeMarkMAC, homeMarkRoom, "192.168.1.77"} {
		if strings.Contains(string(raw), mark) {
			t.Errorf("the report's JSON holds %s", mark)
		}
		if strings.Contains(ai, mark) {
			t.Errorf("the AI export holds %s", mark)
		}
	}
}

// TestHomeWarnings: «new» and «unidentified» are to review, with the proof,
// what we don't know and the command that names the device; no button
// blocks anything.
func TestHomeWarnings(t *testing.T) {
	cat, _ := catalog.Load("en")
	var sb strings.Builder
	c := htmlCtx{v: homeV2(), cat: cat, sb: &sb, local: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)}
	m := c.buildHome()
	if !m.On || m.Count != 4 {
		t.Fatalf("home: %+v", m)
	}
	var codes []string
	for id, f := range m.Findings {
		if f.Sev != mapAmb || f.Where == "" || f.Unknown == "" || !strings.Contains(f.Fix, "rosmarops network name 192.168.1.77") {
			t.Errorf("%s: %+v", id, f)
		}
		codes = append(codes, id[strings.LastIndex(id, "-")+1:])
	}
	sort.Strings(codes)
	if strings.Join(codes, ",") != "new,unidentified" {
		t.Errorf("warnings: %v", codes)
	}
	if regexp.MustCompile(`(?i)block`).MatchString(string(mustJSON(t, m))) {
		t.Error("the home view offers no block: that needs the home's DNS")
	}
	// The router comes first, and its card says why it is the router.
	if m.Types[0].ID != homeRouter || m.Types[0].Items[0].Home.Because != cat.Text("home.because.router", nil) {
		t.Errorf("types: %+v", m.Types[0])
	}
}

// TestHomeOff: without a scan, the view and the list say what the home is
// and how to turn it on.
func TestHomeOff(t *testing.T) {
	cat, _ := catalog.Load("en")
	var sb strings.Builder
	c := htmlCtx{v: V2{}, cat: cat, sb: &sb}
	if c.buildHome().On {
		t.Fatal("no home: off")
	}
	c.renderHomeList()
	if !strings.Contains(sb.String(), "rosmarops network scan") || !strings.Contains(sb.String(), c.t("home.off.title", nil)) {
		t.Errorf("off: %s", sb.String())
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestHomeNotRead: a method the last scan could not keep on the network
// shows in the view and the list as not read, by its protocol's name.
func TestHomeNotRead(t *testing.T) {
	cat, _ := catalog.Load("en")
	ns, ds, names := sampleHome()
	ds.Inventory[0].NotRead = []string{"ssdp", "unknown"}
	var sb strings.Builder
	c := htmlCtx{v: V2{Home: NewHome(ns, ds, names)}, cat: cat, sb: &sb, local: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)}
	if m := c.buildHome(); strings.Join(m.NotRead, ",") != "SSDP" {
		t.Errorf("view not read: %v", m.NotRead)
	}
	c.renderHomeList()
	if want := c.t("home.not_read", map[string]string{"method": "SSDP"}); !strings.Contains(sb.String(), want) {
		t.Errorf("the list lacks %q: %s", want, sb.String())
	}
	if strings.Contains(sb.String(), "mDNS") {
		t.Error("mDNS ran: it must not show as not read")
	}
	if _, ok := c.homeTexts()["home.not_read"]; !ok {
		t.Error("the view's script needs home.not_read")
	}
}
