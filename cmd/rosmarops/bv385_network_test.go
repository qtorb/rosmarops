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

	"github.com/qtorb/rosmarops/internal/catalog"

	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/homestore"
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
	ow := networkAskWindow
	t.Cleanup(func() {
		networkCurrent, networkLook, networkScan, networkHomeDir = oc, ol, os_, oh
		networkIn, networkOut, networkCanAsk, networkNow = oi, oo, oa, on
		networkAskWindow = ow
	})
	// The console unless a test shows the window: the tests never open one.
	networkAskWindow = func(catalog.Catalog) networkWindowAnswer { return networkWindowNotShown }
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

// TestNetworkScanWindow: on Windows the scan starts on the window's «Scan my
// network», without the console's yes; «Not now», the X or Esc scan nothing
// and ask nothing more.
func TestNetworkScanWindow(t *testing.T) {
	f := setupNetwork(t, "y\n", localscan.Context{}, nil)
	networkAskWindow = func(catalog.Catalog) networkWindowAnswer { return networkWindowScan }
	scanNow(t)
	if f.scans != 1 || strings.Contains(f.out.String(), "Scan my network?") {
		t.Fatalf("the window's button starts the scan, and the console does not ask again:\n%s", f.out.String())
	}

	f = setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
	networkAskWindow = func(catalog.Catalog) networkWindowAnswer { return networkWindowNotNow }
	scanNow(t)
	if f.scans != 0 || f.wrote("networks.json") || !strings.Contains(f.out.String(), "Nothing was scanned.") {
		t.Fatalf("«Not now» scans nothing and asks nothing more:\n%s", f.out.String())
	}
}

func TestNetworkWindowTexts(t *testing.T) {
	for _, lang := range []string{"en", "es"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		title, body := networkWindowTexts(cat.Text("network.scan.ask", nil))
		if title == "" || body == "" || strings.Contains(body, "[y/N]") || strings.HasSuffix(body, "\n") {
			t.Fatalf("%s: title %q body %q", lang, title, body)
		}
		if lang == "en" {
			if title != "Scan my network?" || !strings.HasPrefix(body, "RosmarOps will ask the devices") || !strings.HasSuffix(body, "Windows or macOS may ask you to allow it.") {
				t.Fatalf("title %q body %q", title, body)
			}
			if got := cat.Text("network.window.scan", nil); got != "Scan my network" {
				t.Fatalf("button %q", got)
			}
		}
	}
}

func TestReadNetworkWindow(t *testing.T) {
	for in, want := range map[string]networkWindowAnswer{
		"":                    networkWindowNotShown,
		"scan\n":              networkWindowNotShown,
		"SHOWN\nscan\n":       networkWindowScan,
		"SHOWN\nnotnow\n":     networkWindowNotNow,
		"SHOWN\nCLIENT=1,2\n": networkWindowNotNow,
	} {
		if got := <-readNetworkWindow(strings.NewReader(in)); got != want {
			t.Errorf("%q: got %v, want %v", in, got, want)
		}
	}
	never := make(chan networkWindowAnswer, 1)
	killed := false
	got := awaitNetworkWindow(never, time.Minute, func(time.Duration) <-chan time.Time {
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}, func() { killed = true; never <- networkWindowNotShown })
	if got != networkWindowNotNow || !killed {
		t.Fatalf("no answer in time: %v killed=%v", got, killed)
	}
}

// TestNetworkScanSaysWhatItCouldNotRead: a method the scan could not keep on
// the network is named in the console and kept for «My home».
func TestNetworkScanSaysWhatItCouldNotRead(t *testing.T) {
	f := setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
	networkScan = func(_ context.Context, n localscan.Network, _ []localscan.Neighbour) (localscan.Inventory, error) {
		f.scans++
		return localscan.Inventory{Network: n, NotRead: []string{localscan.MethodMDNS}, Devices: []localscan.Device{
			{Address: n.Gateway, MAC: n.GatewayMAC},
		}}, nil
	}
	scanNow(t)
	if out := f.out.String(); !strings.Contains(out, "We couldn't use mDNS on this network") || strings.Contains(out, "use SSDP") {
		t.Fatalf("output:\n%s", out)
	}
	ds, err := homestore.LoadDevices(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Inventory) != 1 || strings.Join(ds.Inventory[0].NotRead, ",") != "mdns" {
		t.Fatalf("kept: %+v", ds.Inventory)
	}
}
