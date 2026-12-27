package main

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/homestore"
	"github.com/qtorb/rosmarops/internal/report"
)

// TestRebuiltReviewKeepsTheHome: a review rebuilt after the console's
// questions draws the same «My home» as the first build; before, the
// rebuilt review had no home and the rewritten page drew it empty.
func TestRebuiltReviewKeepsTheHome(t *testing.T) {
	net := homestore.Network{Gateway: "192.168.1.1", GatewayMAC: "aa:bb:cc:00:00:01", ConfirmedAt: "2026-12-13T10:00:00Z"}
	ds := homestore.Devices{Version: 1, Inventory: []homestore.Inventory{{
		Network: net.ID(), LastScan: "2026-12-14T10:00:00Z",
		Devices: []homestore.Device{{Address: "192.168.1.1", MAC: "aa:bb:cc:00:00:01", FirstSeen: "2026-12-14T10:00:00Z", LastSeen: "2026-12-14T10:00:00Z"}},
	}}}
	home := report.NewHome(homestore.Networks{Version: 1, Networks: []homestore.Network{net}}, ds, homestore.Names{})
	if home == nil {
		t.Fatal("no home: the test would be vacuous")
	}
	prev := report.V2{Home: home, SpaceConnected: true, UsageState: "u", ProblemsUnsent: 2}
	var rebuilt report.V2
	carryToRebuilt(&rebuilt, prev)
	if rebuilt.Home != home || !rebuilt.SpaceConnected || rebuilt.UsageState != "u" || rebuilt.ProblemsUnsent != 2 {
		t.Fatalf("rebuilt: %+v", rebuilt)
	}
}
