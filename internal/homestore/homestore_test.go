package homestore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNetworksRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "home")
	ns, err := LoadNetworks(dir)
	if err != nil || len(ns.Networks) != 0 {
		t.Fatalf("missing file: %v %v", ns, err)
	}
	ns.Put(Network{Gateway: "192.168.1.1", GatewayMAC: "aa:bb:cc:00:00:01", ConfirmedAt: "2026-12-13T10:00:00Z"})
	ns.Put(Network{Gateway: "192.168.1.1", GatewayMAC: "aa:bb:cc:00:00:01", ConfirmedAt: "2026-12-14T10:00:00Z"})
	if err := SaveNetworks(dir, ns); err != nil {
		t.Fatal(err)
	}
	got, err := LoadNetworks(dir)
	if err != nil || len(got.Networks) != 1 || got.Networks[0].ConfirmedAt != "2026-12-14T10:00:00Z" {
		t.Fatalf("got %+v %v", got, err)
	}
	if _, ok := got.Find("192.168.1.1", "aa:bb:cc:00:00:02"); ok {
		t.Fatal("another gateway hardware address is another network")
	}
	fi, err := os.Stat(filepath.Join(dir, networksFile))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestMergeKeepsFirstSeen(t *testing.T) {
	var ds Devices
	t1 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	newKeys := ds.Merge("n", []Device{{Address: "192.168.1.40", MAC: "00:d0:ef:00:00:01"}}, t1)
	if len(newKeys) != 1 {
		t.Fatal("first scan: every device is new")
	}
	t2 := t1.Add(24 * time.Hour)
	seen := []Device{
		{Address: "192.168.1.41", MAC: "00:d0:ef:00:00:01", Names: []string{"TV"}},
		{Address: "192.168.1.50"},
	}
	newKeys = ds.Merge("n", seen, t2)
	if IsNew(newKeys, seen[0]) || !IsNew(newKeys, seen[1]) {
		t.Fatalf("new = %v", newKeys)
	}
	inv := ds.Inventory[0]
	for _, d := range inv.Devices {
		if d.MAC == "00:d0:ef:00:00:01" && (d.FirstSeen != t1.Format(time.RFC3339) || d.Address != "192.168.1.41") {
			t.Fatalf("device = %+v", d)
		}
	}
}

func TestLoadRefusesOtherVersion(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, devicesFile), []byte(`{"version":9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDevices(dir); err == nil {
		t.Fatal("another version must not be read")
	}
}

func TestNewSincePrevious(t *testing.T) {
	var ds Devices
	t1 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	ds.Merge("n", []Device{{Address: "192.168.1.40", MAC: "00:d0:ef:00:00:01"}}, t1)
	inv := ds.Inventory[0]
	if inv.PreviousScan != "" || inv.NewSincePrevious(inv.Devices[0]) {
		t.Fatalf("first scan: nothing to compare with: %+v", inv)
	}
	t2 := t1.Add(time.Hour)
	ds.Merge("n", []Device{{Address: "192.168.1.40", MAC: "00:d0:ef:00:00:01"}, {Address: "192.168.1.50"}}, t2)
	inv = ds.Inventory[0]
	if inv.PreviousScan != t1.Format(time.RFC3339) || inv.LastScan != t2.Format(time.RFC3339) {
		t.Fatalf("scans: %+v", inv)
	}
	for _, d := range inv.Devices {
		if got, want := inv.NewSincePrevious(d), d.MAC == ""; got != want {
			t.Fatalf("%+v new = %v", d, got)
		}
	}
}

// TestFormatIsStable fixes the keys of both files: the home map reads them,
// so a change here is a change of format (see Version).
func TestFormatIsStable(t *testing.T) {
	dir := t.TempDir()
	ns := Networks{Networks: []Network{{Gateway: "192.168.1.1", GatewayMAC: "aa:bb:cc:00:00:01", ConfirmedAt: "2026-12-13T10:00:00Z", ResponsibleAt: "2026-12-13T10:00:01Z"}}}
	ds := Devices{Inventory: []Inventory{{
		Network: "192.168.1.1|aa:bb:cc:00:00:01", LastScan: "2026-12-14T10:00:00Z", PreviousScan: "2026-12-13T10:00:00Z",
		Devices: []Device{{
			Address: "192.168.1.40", MAC: "00:d0:ef:00:00:01", Manufacturer: "Maker", Names: []string{"TV"},
			Services: []string{"_airplay._tcp"}, Model: "Model", FirstSeen: "2026-12-13T10:00:00Z", LastSeen: "2026-12-14T10:00:00Z",
		}},
		NotRead: []string{"ssdp"},
	}}}
	if err := SaveNetworks(dir, ns); err != nil {
		t.Fatal(err)
	}
	if err := SaveDevices(dir, ds); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		networksFile: `{"networks":[{"confirmed_at":"2026-12-13T10:00:00Z","gateway":"192.168.1.1","gateway_mac":"aa:bb:cc:00:00:01","responsible_at":"2026-12-13T10:00:01Z"}],"version":1}`,
		devicesFile:  `{"inventory":[{"devices":[{"address":"192.168.1.40","first_seen":"2026-12-13T10:00:00Z","last_seen":"2026-12-14T10:00:00Z","mac":"00:d0:ef:00:00:01","manufacturer":"Maker","model":"Model","names":["TV"],"services":["_airplay._tcp"]}],"last_scan":"2026-12-14T10:00:00Z","network":"192.168.1.1|aa:bb:cc:00:00:01","not_read":["ssdp"],"previous_scan":"2026-12-13T10:00:00Z"}],"version":1}`,
	}
	for name, w := range want {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		got, _ := json.Marshal(v)
		if string(got) != w {
			t.Errorf("%s:\n got %s\nwant %s", name, got, w)
		}
	}
}

// TestSetUnfinished: why the last scan ended early is kept per network and
// cleared by a scan that finished; it leaves the format's version as it is.
func TestSetUnfinished(t *testing.T) {
	dir := t.TempDir()
	ds := Devices{Version: Version, Inventory: []Inventory{{Network: "a"}, {Network: "b"}}}
	ds.SetUnfinished("a", UnfinishedStopped)
	if ds.Inventory[0].Unfinished != "stopped" || ds.Inventory[1].Unfinished != "" {
		t.Fatalf("%+v", ds.Inventory)
	}
	if err := SaveDevices(dir, ds); err != nil {
		t.Fatal(err)
	}
	got, err := LoadDevices(dir)
	if err != nil || got.Version != 1 || got.Inventory[0].Unfinished != "stopped" {
		t.Fatalf("%+v %v", got, err)
	}
	got.SetUnfinished("a", "")
	if err := SaveDevices(dir, got); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "devices.json"))
	if strings.Contains(string(raw), "unfinished") {
		t.Fatalf("a scan that finished keeps nothing: %s", raw)
	}
}
