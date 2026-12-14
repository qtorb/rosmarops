package homestore

import (
	"path/filepath"
	"strings"
	"time"
)

const namesFile = "names.json"

// Name is what the person called one device of a network and, if they
// chose one, the room it is in. Only the person writes it, with
// `rosmarops network name`; the scan never does.
type Name struct {
	Network string `json:"network"`
	// Device is the device's hardware address, or its address when the scan
	// found none: the same identity the scans use.
	Device  string `json:"device"`
	Name    string `json:"name"`
	Room    string `json:"room,omitempty"`
	NamedAt string `json:"named_at"`
}

// Names is names.json.
type Names struct {
	Version int    `json:"version"`
	Names   []Name `json:"names"`
}

// DeviceID is how names.json refers to a device: its hardware address, or
// its address when it has none.
func DeviceID(d Device) string {
	if d.MAC != "" {
		return d.MAC
	}
	return d.Address
}

// Find returns the name given to d on network.
func (ns Names) Find(network string, d Device) (Name, bool) {
	id := DeviceID(d)
	for _, n := range ns.Names {
		if n.Network == network && strings.EqualFold(n.Device, id) {
			return n, true
		}
	}
	return Name{}, false
}

// Put records the name of a device, or forgets it when the name is empty.
func (ns *Names) Put(network string, d Device, name, room string, now time.Time) {
	id := DeviceID(d)
	out := ns.Names[:0]
	for _, n := range ns.Names {
		if !(n.Network == network && strings.EqualFold(n.Device, id)) {
			out = append(out, n)
		}
	}
	ns.Names = out
	if name == "" {
		return
	}
	ns.Names = append(ns.Names, Name{Network: network, Device: id, Name: name, Room: room, NamedAt: now.UTC().Format(time.RFC3339)})
}

// LoadNames reads names.json; a missing file is no name.
func LoadNames(dir string) (Names, error) {
	ns := Names{Version: Version}
	err := load(filepath.Join(dir, namesFile), &ns)
	return ns, err
}

// SaveNames writes names.json.
func SaveNames(dir string, ns Names) error {
	ns.Version = Version
	if ns.Names == nil {
		ns.Names = []Name{}
	}
	return save(dir, namesFile, ns)
}

// Latest is the inventory of a confirmed network scanned most recently, and
// that network; false when no confirmed network has one.
func Latest(ns Networks, ds Devices) (Inventory, Network, bool) {
	var best Inventory
	var net Network
	found := false
	for _, inv := range ds.Inventory {
		for _, n := range ns.Networks {
			if n.ID() == inv.Network && (!found || inv.LastScan > best.LastScan) {
				best, net, found = inv, n, true
			}
		}
	}
	return best, net, found
}
