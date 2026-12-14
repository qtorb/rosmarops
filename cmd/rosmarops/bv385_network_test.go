package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/localscan"
)

type networkFake struct {
	scans int
	out   *bytes.Buffer
	dir   string
}

func setupNetwork(t *testing.T, answers string, look localscan.Context, currentErr error) *networkFake {
	t.Helper()
	f := &networkFake{out: &bytes.Buffer{}, dir: filepath.Join(t.TempDir(), "home")}
	n, err := localscan.NetworkFor("eth0", "192.168.1.10/24", "192.168.1.1", "00:d0:ef:00:00:01")
	if err != nil {
		t.Fatal(err)
	}
	oc, ol, os_, oh, oi, oo, oa, on := networkCurrent, networkLook, networkScan, networkHomeDir, networkIn, networkOut, networkCanAsk, networkNow
	t.Cleanup(func() {
		networkCurrent, networkLook, networkScan, networkHomeDir = oc, ol, os_, oh
		networkIn, networkOut, networkCanAsk, networkNow = oi, oo, oa, on
	})
	networkCurrent = func() (localscan.Network, []localscan.Neighbour, error) { return n, nil, currentErr }
	networkLook = func(localscan.Network) localscan.Context { return look }
	networkScan = func(_ context.Context, n localscan.Network, _ []localscan.Neighbour) (localscan.Inventory, error) {
		f.scans++
		return localscan.Inventory{Network: n, Devices: []localscan.Device{
			{Address: n.Gateway, MAC: n.GatewayMAC, Manufacturer: "IGT"},
			{Address: n.Gateway.Next().Next(), Names: []string{"Living room TV"}, Model: "TV 55"},
		}}, nil
	}
	networkHomeDir = func() (string, error) { return f.dir, nil }
	networkIn = strings.NewReader(answers)
	networkOut = f.out
	networkCanAsk = func() bool { return true }
	networkNow = func() time.Time { return time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC) }
	return f
}

func scanNow(t *testing.T) {
	t.Helper()
	if err := runNetworkScan(cli.Invocation{Flags: map[string]string{"lang": "en"}}); err != nil {
		t.Fatal(err)
	}
}

func (f *networkFake) wrote(name string) bool {
	_, err := os.Stat(filepath.Join(f.dir, name))
	return err == nil
}

func TestNetworkScanAsksThenScans(t *testing.T) {
	f := setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
	scanNow(t)
	out := f.out.String()
	if f.scans != 1 {
		t.Fatalf("scans = %d\n%s", f.scans, out)
	}
	for _, want := range []string{
		"Scan my network? RosmarOps will ask the devices on this network what they are called",
		"router is at 192.168.1.1 (IGT)",
		"Living room TV", "TV 55", "router", "new",
		"Devices that don't announce themselves may not appear.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if !f.wrote("networks.json") || !f.wrote("devices.json") {
		t.Fatal("the confirmed network and the devices are kept")
	}

	// The same network again: the signed question again, the network's not.
	f2 := setupNetwork(t, "y\n", localscan.Context{}, nil)
	f2.dir = f.dir
	scanNow(t)
	if f2.scans != 1 || strings.Contains(f2.out.String(), "Is this your network") {
		t.Fatalf("a confirmed network is not asked again:\n%s", f2.out.String())
	}
	if strings.Contains(f2.out.String(), "  ·  new") {
		t.Fatalf("devices seen before are not new:\n%s", f2.out.String())
	}
}

func TestNetworkScanNeverWithoutYes(t *testing.T) {
	for name, tc := range map[string]struct {
		answers string
		look    localscan.Context
		err     error
		noAsk   bool
	}{
		"no to the scan":        {answers: "n\n"},
		"no answer":             {answers: ""},
		"no to the network":     {answers: "y\nn\n"},
		"public profile":        {answers: "y\ny\n", look: localscan.Context{Public: true, ProfileKnown: true}},
		"organisation, no":      {answers: "y\ny\nn\n", look: localscan.Context{Organisation: []string{"mdm"}}},
		"unsupported system":    {answers: "y\ny\n", err: localscan.ErrUnsupported},
		"unidentified network":  {answers: "y\ny\n", err: errors.Join(localscan.ErrNoNetwork)},
		"nobody at the console": {answers: "y\ny\n", noAsk: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := setupNetwork(t, tc.answers, tc.look, tc.err)
			if tc.noAsk {
				networkCanAsk = func() bool { return false }
			}
			scanNow(t)
			if f.scans != 0 {
				t.Fatalf("scanned:\n%s", f.out.String())
			}
			if f.wrote("devices.json") {
				t.Fatal("nothing is stored without a scan")
			}
			if name != "organisation, no" && f.wrote("networks.json") {
				t.Fatal("no confirmation is stored without the person's yes")
			}
		})
	}
}

func TestNetworkForRefusesAnUnidentifiedNetwork(t *testing.T) {
	for _, c := range [][3]string{
		{"192.168.1.10/24", "192.168.2.1", "00:d0:ef:00:00:01"},
		{"192.168.1.10/24", "192.168.1.1", ""},
		{"203.0.113.10/24", "203.0.113.1", "00:d0:ef:00:00:01"},
	} {
		if _, err := localscan.NetworkFor("eth0", c[0], c[1], c[2]); !errors.Is(err, localscan.ErrNoNetwork) {
			t.Errorf("%v: err = %v", c, err)
		}
	}
}

func TestNetworkScanOrganisationAsked(t *testing.T) {
	f := setupNetwork(t, "y\ny\ny\n", localscan.Context{Organisation: []string{"domain"}}, nil)
	scanNow(t)
	if f.scans != 1 || !strings.Contains(f.out.String(), "looks like it belongs to an organisation") {
		t.Fatalf("scans = %d\n%s", f.scans, f.out.String())
	}
}
