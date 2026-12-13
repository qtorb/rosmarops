package homestore

import (
	"os"
	"path/filepath"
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
