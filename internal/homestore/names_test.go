package homestore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNamesPutFindForget(t *testing.T) {
	now := time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC)
	tv := Device{Address: "192.168.1.31", MAC: "f4:f5:d8:11:22:33"}
	bare := Device{Address: "192.168.1.77"}
	var ns Names
	ns.Put("n", tv, "TV", "Living room", now)
	ns.Put("n", bare, "Thing", "", now)
	ns.Put("n", Device{Address: "192.168.1.200", MAC: "F4:F5:D8:11:22:33"}, "Den TV", "", now)
	if n, ok := ns.Find("n", tv); !ok || n.Name != "Den TV" || n.Room != "" {
		t.Fatalf("the same hardware address is the same device, at any address: %+v", ns)
	}
	if _, ok := ns.Find("other", tv); ok {
		t.Fatal("a name belongs to its network")
	}
	if n, ok := ns.Find("n", bare); !ok || n.Device != "192.168.1.77" {
		t.Fatalf("without a hardware address, by address: %+v", n)
	}
	ns.Put("n", bare, "", "", now)
	if _, ok := ns.Find("n", bare); ok || len(ns.Names) != 1 {
		t.Fatalf("an empty name forgets: %+v", ns)
	}
}

// TestNamesFormat fixes names.json's keys, as TestFormatIsStable does for
// the scan's files.
func TestNamesFormat(t *testing.T) {
	dir := t.TempDir()
	var ns Names
	ns.Put("192.168.1.1|aa:bb:cc:00:00:01", Device{Address: "192.168.1.31", MAC: "f4:f5:d8:11:22:33"}, "TV", "Living room", time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC))
	if err := SaveNames(dir, ns); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, namesFile))
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(v)
	want := `{"names":[{"device":"f4:f5:d8:11:22:33","name":"TV","named_at":"2026-12-14T11:00:00Z","network":"192.168.1.1|aa:bb:cc:00:00:01","room":"Living room"}],"version":1}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	back, err := LoadNames(dir)
	if err != nil || len(back.Names) != 1 {
		t.Fatalf("%+v %v", back, err)
	}
}

func TestLatestOnlyConfirmed(t *testing.T) {
	a := Network{Gateway: "192.168.1.1", GatewayMAC: "aa"}
	ds := Devices{Inventory: []Inventory{{Network: a.ID(), LastScan: "2026-12-13T10:00:00Z"}, {Network: "10.0.0.1|bb", LastScan: "2026-12-14T10:00:00Z"}}}
	inv, n, ok := Latest(Networks{Networks: []Network{a}}, ds)
	if !ok || n != a || inv.Network != a.ID() {
		t.Fatalf("the latest scan of a confirmed network: %+v %+v %v", inv, n, ok)
	}
	if _, _, ok := Latest(Networks{}, ds); ok {
		t.Fatal("no confirmed network, no home")
	}
}
