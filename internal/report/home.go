package report

import (
	"sort"
	"strings"

	"github.com/qtorb/rosmarops/internal/homestore"
)

// The home: what the last scan of the person's own network found, read
// from ~/.rosmarops/home/, for the «My home» view of the map and its list.
// It is only ever drawn in the HTML pages, which stay on this computer: it
// is not part of the report's JSON, the AI export, the results package, the
// usage statistics or a problem report. The report never scans the network:
// it shows what `rosmarops network scan` saved, as it was then.

// Home is the latest scan of the network the person confirmed as theirs.
type Home struct {
	Gateway      string
	LastScan     string
	PreviousScan string
	Devices      []HomeDevice
	// NotRead are the methods the last scan could not use on this network.
	NotRead []string
	// Unfinished is why the last scan ended before it finished
	// (homestore.UnfinishedStopped or UnfinishedLimit); empty when it
	// finished.
	Unfinished string
}

// HomeDevice is one device as the map shows it.
type HomeDevice struct {
	homestore.Device
	// ID is how the person names it with `rosmarops network name`.
	ID     string
	Router bool
	// New: it appeared since the scan before (never on the first scan).
	New bool
	// Name and Room are what the person gave it; empty when they did not.
	Name string
	Room string
}

// NewHome is the home of the confirmed network scanned last, with the names
// the person gave; nil when no confirmed network has a scan.
func NewHome(ns homestore.Networks, ds homestore.Devices, names homestore.Names) *Home {
	inv, net, ok := homestore.Latest(ns, ds)
	if !ok {
		return nil
	}
	h := &Home{Gateway: net.Gateway, LastScan: inv.LastScan, PreviousScan: inv.PreviousScan, NotRead: inv.NotRead, Unfinished: inv.Unfinished}
	for _, d := range inv.Devices {
		hd := HomeDevice{Device: d, ID: homestore.DeviceID(d), Router: d.Address == net.Gateway, New: inv.NewSincePrevious(d)}
		if n, ok := names.Find(inv.Network, d); ok {
			hd.Name, hd.Room = n.Name, n.Room
		}
		h.Devices = append(h.Devices, hd)
	}
	return h
}

// Device types, in the order the map draws them.
const (
	homeRouter   = "router"
	homeComputer = "computer" // computers, phones and tablets
	homeTV       = "tv"       // TVs and what plays video on them
	homeSpeaker  = "speaker"
	homePrinter  = "printer" // printers and scanners
	homeSmart    = "smart"   // lights, plugs, hubs: the home's automation
	homeOther    = "other"
)

var homeTypeOrder = []string{homeRouter, homeComputer, homeTV, homeSpeaker, homePrinter, homeSmart, homeOther}

// homeSigns are what makes a device probably one type: words in the names
// it announces or its model, then the services it announces. Words come
// first because a computer can announce a TV's services (a Mac receives
// AirPlay) but rarely calls itself a TV.
var homeSigns = []struct {
	kind     string
	words    []string
	services []string
}{
	{homePrinter, []string{"printer", "laserjet", "officejet", "deskjet", "pixma", "ecotank", "brother", "epson", "scanner"}, []string{"_ipp.", "_ipps.", "_printer.", "_pdl-datastream.", "_uscan.", "_scanner.", ":printer:", ":scanner:"}},
	{homeTV, []string{"tv", "bravia", "chromecast", "firetv", "roku", "appletv", "shield"}, []string{"_googlecast.", "_airplay.", "_androidtvremote", "_amzn-wplay.", ":mediarenderer:", "dial-multiscreen"}},
	{homeSpeaker, []string{"sonos", "speaker", "homepod", "echo", "soundbar", "nest-audio", "nest-mini"}, []string{"_sonos.", "_raop.", "_spotify-connect."}},
	{homeSmart, []string{"hue", "bridge", "plug", "bulb", "thermostat", "camera", "doorbell", "shelly", "tasmota", "esphome", "homeassistant", "home-assistant"}, []string{"_hap.", "_homekit.", "_matter.", "_matterc.", "_hue.", "_home-assistant.", "_esphomelib."}},
	{homeComputer, []string{"iphone", "ipad", "macbook", "imac", "mac", "android", "pixel", "galaxy", "laptop", "desktop", "pc", "windows", "ubuntu"}, []string{"_companion-link.", "_smb.", "_device-info.", "_ssh.", "_sftp-ssh.", "_rdlink.", "_workstation.", "_apple-mobdev2.", "_afpovertcp."}},
}

// homeWords are the words of a device's names and model, in lower case.
func homeWords(d HomeDevice) map[string]bool {
	out := map[string]bool{}
	add := func(s string) {
		s = strings.ToLower(s)
		for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }) {
			out[w] = true
		}
		// Joined pairs too, so «Apple TV» and «Fire-TV» read as appletv
		// and firetv, and «nest audio» as nest-audio.
		f := strings.FieldsFunc(s, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') })
		for i := 0; i+1 < len(f); i++ {
			out[f[i]+f[i+1]] = true
			out[f[i]+"-"+f[i+1]] = true
		}
	}
	for _, n := range d.Names {
		add(n)
	}
	add(d.Model)
	return out
}

// homeType is what a device probably is, and the sign that says so: a word
// it calls itself by or a service it announces. The router is the gateway.
func homeType(d HomeDevice) (kind, sign string) {
	if d.Router {
		return homeRouter, ""
	}
	words := homeWords(d)
	for _, s := range homeSigns {
		for _, w := range s.words {
			if words[w] {
				return s.kind, w
			}
		}
	}
	for _, s := range homeSigns {
		for _, svc := range d.Services {
			l := strings.ToLower(svc) + "."
			for _, p := range s.services {
				if strings.HasPrefix(l, p) || strings.Contains(l, p) {
					return s.kind, svc
				}
			}
		}
	}
	return homeOther, ""
}

// homeLabel is the name the map shows: the person's, else what the device
// calls itself, its model, its maker, its address.
func homeLabel(d HomeDevice) string {
	switch {
	case d.Name != "":
		return d.Name
	case len(d.Names) > 0:
		return d.Names[0]
	case d.Model != "":
		return d.Model
	case d.Manufacturer != "":
		return d.Manufacturer
	}
	return d.Address
}

// homeUnidentified: nothing says what the device is. It announced no name,
// service or model, its maker is unknown, and the person has not named it.
func homeUnidentified(d HomeDevice) bool {
	return !d.Router && d.Name == "" && len(d.Names) == 0 && len(d.Services) == 0 && d.Model == "" && d.Manufacturer == ""
}

// privateMAC: the hardware address is one the device made up (the locally
// administered bit), as phones do on each network, so its maker is not
// in it.
func privateMAC(mac string) bool {
	if len(mac) < 2 {
		return false
	}
	switch strings.ToLower(mac[1:2]) {
	case "2", "6", "a", "e":
		return true
	}
	return false
}

// sortedHomeDevices are the devices by type, then by label.
func sortedHomeDevices(h *Home) []HomeDevice {
	rank := map[string]int{}
	for i, k := range homeTypeOrder {
		rank[k] = i
	}
	out := append([]HomeDevice(nil), h.Devices...)
	sort.SliceStable(out, func(i, j int) bool {
		ki, _ := homeType(out[i])
		kj, _ := homeType(out[j])
		if ki != kj {
			return rank[ki] < rank[kj]
		}
		return strings.ToLower(homeLabel(out[i])) < strings.ToLower(homeLabel(out[j]))
	})
	return out
}
