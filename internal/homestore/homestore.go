// Package homestore keeps what the local network scan stores, and the
// names the person gives its devices, in ~/.rosmarops/home/: the networks
// the person confirmed as theirs, each network's devices with the day each
// was first seen, and the names. It never leaves the computer: only the
// HTML report's «My home», a page on this computer, draws it; no JSON
// output, AI export, results package, usage statistics or problem report
// reads it.
package homestore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Version is the format of both files. Adding an optional field keeps it;
// removing, renaming or changing the meaning of a field raises it. The map of
// the home reads these files too, so docs/home-folder.md describes them and
// TestFormatIsStable fixes their keys.
const Version = 1

// maxDevices bounds the devices kept per network; the ones seen longest ago
// go first.
const maxDevices = 512

const (
	networksFile = "networks.json"
	devicesFile  = "devices.json"
)

// Dir is ~/.rosmarops/home.
func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".rosmarops", "home"), nil
}

// Network is a network the person confirmed as theirs, identified by its
// gateway and the gateway's hardware address: another router, or the same
// address on another network, is another network and is asked again.
type Network struct {
	Gateway    string `json:"gateway"`
	GatewayMAC string `json:"gateway_mac"`
	// ConfirmedAt: when the person said this network is theirs.
	ConfirmedAt string `json:"confirmed_at"`
	// ResponsibleAt: when the person, on a computer that looks like an
	// organisation's, said they run this network or have permission. Empty
	// when it was not asked.
	ResponsibleAt string `json:"responsible_at,omitempty"`
}

// ID is the network's identity.
func (n Network) ID() string { return n.Gateway + "|" + n.GatewayMAC }

// Networks is networks.json.
type Networks struct {
	Version  int       `json:"version"`
	Networks []Network `json:"networks"`
}

// Find returns the confirmed network with this identity.
func (ns Networks) Find(gateway, mac string) (Network, bool) {
	for _, n := range ns.Networks {
		if n.Gateway == gateway && n.GatewayMAC == mac {
			return n, true
		}
	}
	return Network{}, false
}

// Put records or replaces a confirmed network.
func (ns *Networks) Put(n Network) {
	for i, x := range ns.Networks {
		if x.ID() == n.ID() {
			ns.Networks[i] = n
			return
		}
	}
	ns.Networks = append(ns.Networks, n)
}

// Device is one device of a network.
type Device struct {
	Address      string   `json:"address"`
	MAC          string   `json:"mac,omitempty"`
	Manufacturer string   `json:"manufacturer,omitempty"`
	Names        []string `json:"names,omitempty"`
	Services     []string `json:"services,omitempty"`
	Model        string   `json:"model,omitempty"`
	FirstSeen    string   `json:"first_seen"`
	LastSeen     string   `json:"last_seen"`
}

// key identifies a device across scans: its hardware address when known,
// otherwise its address.
func (d Device) key() string {
	if d.MAC != "" {
		return "mac:" + d.MAC
	}
	return "ip:" + d.Address
}

// Inventory is one network's devices. Network is the network's ID.
type Inventory struct {
	Network  string `json:"network"`
	LastScan string `json:"last_scan"`
	// PreviousScan is the scan before LastScan, empty after the first one:
	// a device first seen after it is new since the previous scan.
	PreviousScan string   `json:"previous_scan,omitempty"`
	Devices      []Device `json:"devices"`
	// NotRead lists the methods of the last scan ("mdns", "ssdp") that were
	// not used because their question could not be kept on this network's
	// interface; empty when every method ran.
	NotRead []string `json:"not_read,omitempty"`
	// Unfinished says why the last scan ended before it finished: "stopped"
	// (the person stopped it) or "limit" (it reached its time limit). Empty
	// when it finished. What it found until then is kept all the same.
	Unfinished string `json:"unfinished,omitempty"`
}

// Why a scan ended before it finished.
const (
	UnfinishedStopped = "stopped"
	UnfinishedLimit   = "limit"
)

// NewSincePrevious reports whether d appeared in the last scan and was not
// there before. Nothing is new on the first scan: there was no earlier one
// to compare with.
func (inv Inventory) NewSincePrevious(d Device) bool {
	return inv.PreviousScan != "" && d.FirstSeen > inv.PreviousScan
}

// Devices is devices.json.
type Devices struct {
	Version   int         `json:"version"`
	Inventory []Inventory `json:"inventory"`
}

// Merge adds one scan's devices to the network's inventory: a device seen
// before keeps its first-seen date and takes the new details; a new one is
// first seen now. It returns the keys of the devices new in this scan.
func (ds *Devices) Merge(network string, seen []Device, now time.Time) map[string]bool {
	stamp := now.UTC().Format(time.RFC3339)
	var inv *Inventory
	for i := range ds.Inventory {
		if ds.Inventory[i].Network == network {
			inv = &ds.Inventory[i]
		}
	}
	if inv == nil {
		ds.Inventory = append(ds.Inventory, Inventory{Network: network})
		inv = &ds.Inventory[len(ds.Inventory)-1]
	}
	byKey := map[string]int{}
	for i, d := range inv.Devices {
		byKey[d.key()] = i
	}
	isNew := map[string]bool{}
	for _, d := range seen {
		d.LastSeen = stamp
		if i, ok := byKey[d.key()]; ok {
			d.FirstSeen = inv.Devices[i].FirstSeen
			inv.Devices[i] = d
			continue
		}
		d.FirstSeen = stamp
		isNew[d.key()] = true
		byKey[d.key()] = len(inv.Devices)
		inv.Devices = append(inv.Devices, d)
	}
	sort.SliceStable(inv.Devices, func(i, j int) bool { return inv.Devices[i].LastSeen > inv.Devices[j].LastSeen })
	if len(inv.Devices) > maxDevices {
		inv.Devices = inv.Devices[:maxDevices]
	}
	if inv.LastScan != "" && inv.LastScan != stamp {
		inv.PreviousScan = inv.LastScan
	}
	inv.LastScan = stamp
	return isNew
}

// SetUnfinished records why the network's last scan ended before it
// finished, or "" when it finished. Call it after Merge, which creates the
// network's inventory.
func (ds *Devices) SetUnfinished(network, why string) {
	for i := range ds.Inventory {
		if ds.Inventory[i].Network == network {
			ds.Inventory[i].Unfinished = why
		}
	}
}

// SetNotRead records which methods the network's last scan could not use.
// Call it after Merge, which creates the network's inventory.
func (ds *Devices) SetNotRead(network string, methods []string) {
	for i := range ds.Inventory {
		if ds.Inventory[i].Network == network {
			ds.Inventory[i].NotRead = append([]string(nil), methods...)
		}
	}
}

// IsNew reports whether d was first seen in the scan Merge returned keys for.
func IsNew(keys map[string]bool, d Device) bool { return keys[d.key()] }

// LoadNetworks reads networks.json; a missing file is no network.
func LoadNetworks(dir string) (Networks, error) {
	ns := Networks{Version: Version}
	err := load(filepath.Join(dir, networksFile), &ns)
	return ns, err
}

// SaveNetworks writes networks.json.
func SaveNetworks(dir string, ns Networks) error {
	ns.Version = Version
	return save(dir, networksFile, ns)
}

// LoadDevices reads devices.json; a missing file is no device.
func LoadDevices(dir string) (Devices, error) {
	ds := Devices{Version: Version}
	err := load(filepath.Join(dir, devicesFile), &ds)
	return ds, err
}

// SaveDevices writes devices.json.
func SaveDevices(dir string, ds Devices) error {
	ds.Version = Version
	return save(dir, devicesFile, ds)
}

func load(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	var probe struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(b, &probe); err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	if probe.Version != Version {
		return fmt.Errorf("read %s: version %d, expected %d", filepath.Base(path), probe.Version, Version)
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	return nil
}

// save writes a file of the folder atomically: a temporary file beside it,
// then a rename, readable only by the person.
func save(dir, name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+name+"-*.tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	ok = true
	return nil
}
