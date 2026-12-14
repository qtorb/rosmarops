package main

import (
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/homestore"
	"github.com/qtorb/rosmarops/internal/localscan"
)

func nameNow(t *testing.T, device, name, room string) {
	t.Helper()
	inv := cli.Invocation{Flags: map[string]string{"lang": "en", "room": room}, Args: []string{device, name}}
	if err := runNetworkName(inv); err != nil {
		t.Fatal(err)
	}
}

// TestNetworkNameNamesADevice: the person names a device of the last scan,
// by its address when it has no hardware address; the name and the room
// go in names.json, and the report's home shows them.
func TestNetworkNameNamesADevice(t *testing.T) {
	f := setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
	nameNow(t, "192.168.1.3", "Den TV", "Den")
	if !strings.Contains(f.out.String(), "There is no network scan yet") || f.wrote("names.json") {
		t.Fatalf("no scan, no name:\n%s", f.out.String())
	}
	scanNow(t)
	f.out.Reset()
	nameNow(t, "192.168.1.3", "Den TV", "Den")
	if !strings.Contains(f.out.String(), "is now called “Den TV”") {
		t.Fatalf("output:\n%s", f.out.String())
	}
	names, err := homestore.LoadNames(f.dir)
	if err != nil || len(names.Names) != 1 || names.Names[0].Device != "192.168.1.3" || names.Names[0].Room != "Den" {
		t.Fatalf("names.json: %+v %v", names, err)
	}
	h := reportHome()
	found := false
	for _, d := range h.Devices {
		if d.Address == "192.168.1.3" {
			found = d.Name == "Den TV" && d.Room == "Den"
		}
	}
	if !found {
		t.Fatalf("the report's home lacks the name: %+v", h)
	}

	// By hardware address, any case; an empty name forgets it.
	nameNow(t, "00:D0:EF:00:00:01", "Router", "")
	nameNow(t, "192.168.1.3", "", "")
	names, _ = homestore.LoadNames(f.dir)
	if len(names.Names) != 1 || names.Names[0].Name != "Router" {
		t.Fatalf("names.json: %+v", names)
	}

	f.out.Reset()
	nameNow(t, "192.168.1.99", "Nope", "")
	nameNow(t, "192.168.1.3", strings.Repeat("x", 61), "")
	nameNow(t, "192.168.1.3", "two\nlines", "")
	out := f.out.String()
	if !strings.Contains(out, "No device 192.168.1.99") || strings.Count(out, "at most 60 characters") != 2 {
		t.Fatalf("refusals:\n%s", out)
	}
}
