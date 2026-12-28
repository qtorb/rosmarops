package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"

	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/homestore"
	"github.com/qtorb/rosmarops/internal/localscan"
	"github.com/qtorb/rosmarops/internal/report"
)

type networkFake struct {
	scans       int
	out         *bytes.Buffer
	dir         string
	leftConsole bool
	rewrites    int
	opened      []string
}

func setupNetwork(t *testing.T, answers string, look localscan.Context, currentErr error) *networkFake {
	t.Helper()
	f := &networkFake{out: &bytes.Buffer{}, dir: filepath.Join(t.TempDir(), "home")}
	n, err := localscan.NetworkFor("eth0", "192.168.1.10/24", "192.168.1.1", "00:d0:ef:00:00:01")
	if err != nil {
		t.Fatal(err)
	}
	oc, ol, os_, oh, oi, oo, oa, on := networkCurrent, networkLook, networkScan, networkHomeDir, networkIn, networkOut, networkCanAsk, networkNow
	ow, olk, olc, orr, oor, owin := networkWindowTalk, networkLock, networkLeaveConsole, networkRewriteReport, networkOpenReport, networkOnWindows
	t.Cleanup(func() {
		networkCurrent, networkLook, networkScan, networkHomeDir = oc, ol, os_, oh
		networkIn, networkOut, networkCanAsk, networkNow = oi, oo, oa, on
		networkWindowTalk, networkLock, networkLeaveConsole, networkRewriteReport, networkOpenReport = ow, olk, olc, orr, oor
		networkOnWindows = owin
	})
	// Windows unless a test says otherwise: the link's conversation is then
	// in the window.
	networkOnWindows = true
	// The console unless a test shows the window: the tests never open one,
	// never draw in a real report and never open a browser.
	networkWindowTalk = func(catalog.Catalog, netTalker, bool) (netTalker, bool) { return nil, false }
	networkLock = func() (func(), bool) { return func() {}, true }
	networkLeaveConsole = func() { f.leftConsole = true }
	networkRewriteReport = func() (string, error) { f.rewrites++; return "", report.ErrNoHomeReport }
	networkOpenReport = func(path string) { f.opened = append(f.opened, path) }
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

// fakeTalk is the window for the tests: it answers each step with the next
// of its answers (none left: closed), and records what it showed.
type fakeTalk struct {
	answers  []string
	shown    []string
	ran      bool
	stopped  bool
	closed   bool
	stopNow  bool // «Stop now» while the scan runs
	notShown bool // the running step cannot be shown
}

func (f *fakeTalk) step(s netStep) string {
	f.shown = append(f.shown, s.Key)
	if len(f.answers) == 0 {
		return s.Closed
	}
	a := f.answers[0]
	f.answers = f.answers[1:]
	return a
}

func (f *fakeTalk) running(stop func()) (func(), bool) {
	if f.notShown {
		return func() {}, false
	}
	f.ran = true
	f.shown = append(f.shown, "network.window.running")
	if f.stopNow {
		f.stopped = true
		stop()
	}
	return func() {}, true
}
func (f *fakeTalk) inWindow() bool { return true }
func (f *fakeTalk) close()         { f.closed = true }

func withWindow(answers ...string) *fakeTalk {
	w := &fakeTalk{answers: answers}
	networkWindowTalk = func(catalog.Catalog, netTalker, bool) (netTalker, bool) { return w, true }
	return w
}

// TestNetworkScanWindow: on Windows every step is in the window and nothing
// is asked or said in the console until the result: the scan starts on
// «Scan my network», then the network's and the organisation's questions;
// «Not now», a «No» or the X scan nothing.
func TestNetworkScanWindow(t *testing.T) {
	f := setupNetwork(t, "y\ny\ny\n", localscan.Context{Organisation: []string{"domain"}}, nil)
	w := withWindow(netAnswerScan, netAnswerYes, netAnswerYes, netAnswerClose)
	scanNow(t)
	if f.scans != 1 || strings.Contains(f.out.String(), "Scan my network?") || strings.Contains(f.out.String(), "Is this your network") {
		t.Fatalf("the window asks, the console does not:\n%s", f.out.String())
	}
	want := "network.scan.ask network.confirm.own network.confirm.organisation network.window.running network.window.no_report"
	if got := strings.Join(w.shown, " "); got != want {
		t.Fatalf("steps %q, want %q", got, want)
	}
	if !strings.Contains(f.out.String(), "Devices found: 2") || !w.closed {
		t.Fatalf("the console still says the result, and the window closes:\n%s", f.out.String())
	}

	for name, answers := range map[string][]string{
		"not now":           {netAnswerNotNow},
		"closed":            nil,
		"no to the network": {netAnswerScan, netAnswerNo, netAnswerClose},
		"network closed":    {netAnswerScan},
	} {
		f := setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
		w := withWindow(answers...)
		scanNow(t)
		if f.scans != 0 || f.wrote("networks.json") || w.ran {
			t.Fatalf("%s: scanned or kept a network:\n%s", name, f.out.String())
		}
		if f.out.Len() != 0 {
			t.Fatalf("%s: the console said %q", name, f.out.String())
		}
		if name == "not now" && len(w.shown) != 1 {
			t.Fatalf("«Not now» shows nothing more: %v", w.shown)
		}
		if name == "no to the network" && w.shown[len(w.shown)-1] != "network.confirm.declined" {
			t.Fatalf("a «No» says nothing was scanned: %v", w.shown)
		}
	}
}

// TestNetworkScanWindowSteps: no network, a system without the scan, a
// public network and a failed scan are steps of the window with «Close».
func TestNetworkScanWindowSteps(t *testing.T) {
	for want, tc := range map[string]struct {
		look localscan.Context
		err  error
	}{
		"network.unsupported": {err: localscan.ErrUnsupported},
		"network.no_network":  {err: localscan.ErrNoNetwork},
		"network.public":      {look: localscan.Context{Public: true, ProfileKnown: true}},
	} {
		f := setupNetwork(t, "", tc.look, tc.err)
		w := withWindow()
		scanNow(t)
		if f.scans != 0 || strings.Join(w.shown, " ") != want || f.out.Len() != 0 {
			t.Errorf("%s: steps %v, console %q", want, w.shown, f.out.String())
		}
	}
	f := setupNetwork(t, "", localscan.Context{}, nil)
	networkScan = func(context.Context, localscan.Network, []localscan.Neighbour) (localscan.Inventory, error) {
		return localscan.Inventory{}, errors.New("broken")
	}
	w := withWindow(netAnswerScan, netAnswerYes)
	scanNow(t)
	if last := w.shown[len(w.shown)-1]; last != "network.scan.failed" || f.wrote("devices.json") || f.rewrites != 0 {
		t.Errorf("a failed scan: steps %v", w.shown)
	}
}

// TestNetworkScanStopNow: «Stop now» stops the scan as Ctrl+C does; what it
// found is kept and drawn.
func TestNetworkScanStopNow(t *testing.T) {
	f := setupNetwork(t, "", localscan.Context{}, nil)
	stopped := false
	networkScan = func(ctx context.Context, n localscan.Network, _ []localscan.Neighbour) (localscan.Inventory, error) {
		f.scans++
		stopped = ctx.Err() != nil
		return localscan.Inventory{Network: n, Incomplete: true, Devices: []localscan.Device{{Address: n.Gateway, MAC: n.GatewayMAC}}}, nil
	}
	w := withWindow(netAnswerScan, netAnswerYes)
	w.stopNow = true
	scanNow(t)
	if !stopped || !f.wrote("devices.json") || f.rewrites != 1 {
		t.Fatalf("stopped %v, kept %v, drawn %d", stopped, f.wrote("devices.json"), f.rewrites)
	}
	if got := lastUnfinished(t, f.dir); got != homestore.UnfinishedStopped {
		t.Fatalf("kept unfinished %q, want stopped", got)
	}
	out := f.out.String()
	if !strings.Contains(out, "You stopped the scan before it finished; some devices may be missing.") || strings.Contains(out, "2-minute limit") {
		t.Fatalf("the console says why it ended:\n%s", out)
	}
}

// TestNetworkScanLimit: a scan that ends at its own time limit, with
// nobody stopping it, keeps «limit» and the console says so; the next scan
// that finishes clears it.
func TestNetworkScanLimit(t *testing.T) {
	f := setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
	limit := true
	networkScan = func(_ context.Context, n localscan.Network, _ []localscan.Neighbour) (localscan.Inventory, error) {
		f.scans++
		return localscan.Inventory{Network: n, Incomplete: limit, Devices: []localscan.Device{{Address: n.Gateway, MAC: n.GatewayMAC}}}, nil
	}
	scanNow(t)
	if got := lastUnfinished(t, f.dir); got != homestore.UnfinishedLimit {
		t.Fatalf("kept unfinished %q, want limit", got)
	}
	if out := f.out.String(); !strings.Contains(out, "2-minute limit") || strings.Contains(out, "You stopped the scan") {
		t.Fatalf("the console says it reached the limit:\n%s", out)
	}
	limit = false
	f.out.Reset()
	networkIn = strings.NewReader("y\n")
	scanNow(t)
	if got := lastUnfinished(t, f.dir); got != "" || f.scans != 2 {
		t.Fatalf("a scan that finished keeps %q (scans %d)", got, f.scans)
	}
	if out := f.out.String(); strings.Contains(out, "limit") || strings.Contains(out, "You stopped") {
		t.Fatalf("a scan that finished says it did not:\n%s", out)
	}
}

// lastUnfinished is why the kept scan ended early.
func lastUnfinished(t *testing.T, dir string) string {
	t.Helper()
	ds, err := homestore.LoadDevices(dir)
	if err != nil || len(ds.Inventory) != 1 {
		t.Fatalf("devices: %+v %v", ds, err)
	}
	return ds.Inventory[0].Unfinished
}

// TestNetworkScanDrawsTheReport: a scan that ends draws the home in the last
// report and opens it, the window closed first; with no report the window
// says so.
func TestNetworkScanDrawsTheReport(t *testing.T) {
	f := setupNetwork(t, "", localscan.Context{}, nil)
	w := withWindow(netAnswerScan, netAnswerYes)
	networkRewriteReport = func() (string, error) { f.rewrites++; return "/r/report.html", nil }
	networkOpenReport = func(path string) {
		if !w.closed {
			t.Error("the report opens with the window still open")
		}
		f.opened = append(f.opened, path)
	}
	scanNow(t)
	if f.rewrites != 1 || strings.Join(f.opened, ",") != "/r/report.html" {
		t.Fatalf("drawn %d, opened %v", f.rewrites, f.opened)
	}
	if last := w.shown[len(w.shown)-1]; last != "network.window.running" {
		t.Fatalf("a result screen after the scan: %v", w.shown)
	}

	f = setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
	scanNow(t)
	if !strings.Contains(f.out.String(), "The scan is saved. Run RosmarOps to see your home on the map.") || len(f.opened) != 0 {
		t.Fatalf("no report, in the console:\n%s", f.out.String())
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
	read := func(in string) []netEvent {
		var out []netEvent
		for e := range readNetworkWindow(strings.NewReader(in)) {
			out = append(out, e)
		}
		return out
	}
	if got := read("1 scan\n"); len(got) != 0 {
		t.Errorf("an answer before SHOWN: %v", got)
	}
	got := read("SHOWN\nCLIENT=1,2\n1 scan\n2 closed\nx y z\n")
	if len(got) != 3 || !got[0].shown || got[1] != (netEvent{seq: 1, id: "scan"}) || got[2] != (netEvent{seq: 2, id: "closed"}) {
		t.Errorf("events %v", got)
	}
}

// TestWindowTalk: the window's conversation reads each step's own answer
// only, counts the X and ten minutes without an answer as the step's
// «closed» answer, shows nothing after the window ended, and asks in the
// console when the window could not be shown.
func TestWindowTalk(t *testing.T) {
	cat, _ := catalog.Load("en")
	ev := make(chan netEvent, 8)
	var sent []netWindowStep
	killed := false
	never := func(time.Duration) <-chan time.Time { return nil }
	w := &windowTalk{cat: cat, after: never, start: func(first netWindowStep) (*netWindowProc, bool) {
		sent = append(sent, first)
		return &netWindowProc{
			send: func(s netWindowStep) error { sent = append(sent, s); return nil },
			ev:   ev, end: func() {}, kill: func() { killed = true },
		}, true
	}}
	ev <- netEvent{seq: 9, id: "yes"} // an answer for no step of now
	ev <- netEvent{seq: 1, id: "scan"}
	if got := w.step(netAskScan()); got != netAnswerScan || sent[0].Seq != 1 || sent[0].TitleText != "Scan my network?" {
		t.Fatalf("first step: %q %+v", got, sent)
	}
	ev <- netEvent{seq: 2, id: netAnswerNo}
	if got := w.step(netAskYesNo("network.confirm.organisation", nil)); got != netAnswerNo {
		t.Fatalf("«No»: %q", got)
	}
	if b := sent[1].Buttons; len(b) != 2 || b[0].Text != "Yes" || !b[0].Primary || b[1].Text != "No" || b[1].Primary {
		t.Fatalf("buttons %+v", b)
	}
	w.after = func(time.Duration) <-chan time.Time {
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}
	if got := w.step(netAskYesNo("network.confirm.own", map[string]string{"gateway": "g", "maker": "m"})); got != netAnswerNo || !killed {
		t.Fatalf("no answer in ten minutes: %q killed=%v", got, killed)
	}
	n := len(sent)
	if got := w.step(netTell("network.confirm.declined", nil)); got != netAnswerClose || len(sent) != n {
		t.Fatalf("after the window ended: %q, sent %d", got, len(sent)-n)
	}

	// The X: the step's «no», and the window shows nothing more.
	ev2 := make(chan netEvent, 2)
	sent = nil
	x := &windowTalk{cat: cat, after: never, start: func(first netWindowStep) (*netWindowProc, bool) {
		sent = append(sent, first)
		return &netWindowProc{send: func(s netWindowStep) error { sent = append(sent, s); return nil }, ev: ev2, end: func() {}, kill: func() {}}, true
	}}
	ev2 <- netEvent{seq: 1, id: netAnswerClosed}
	if got := x.step(netAskYesNo("network.confirm.own", map[string]string{"gateway": "g", "maker": "m"})); got != netAnswerNo {
		t.Fatalf("the X is «No»: %q", got)
	}
	if got := x.step(netTell("network.confirm.declined", nil)); got != netAnswerClose || len(sent) != 1 {
		t.Fatalf("after the X: %q, sent %d", got, len(sent))
	}

	var out bytes.Buffer
	console := consoleTalk{q: yesNo{r: bufio.NewReader(strings.NewReader("y\n")), out: &out, cat: cat}, say: func(k string, p map[string]string) { out.WriteString(cat.Text(k, p) + "\n") }}
	fb := &windowTalk{cat: cat, fallback: console, after: never, start: func(netWindowStep) (*netWindowProc, bool) { return nil, false }}
	if got := fb.step(netAskScan()); got != netAnswerScan || !strings.Contains(out.String(), "Scan my network?") || fb.inWindow() {
		t.Fatalf("not shown: asked in the console: %q %q", got, out.String())
	}
}

// TestNetworkNoWindowNoConsole: a window that cannot be shown, with no
// console to ask in (the link's, which closed), asks nobody and scans
// nothing; with a console, the console asks.
func TestNetworkNoWindowNoConsole(t *testing.T) {
	withLatestCode(t, testScanCode, true)
	for _, linked := range []bool{true, false} {
		f := setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
		networkWindowTalk = func(cat catalog.Catalog, fallback netTalker, _ bool) (netTalker, bool) {
			if _, nobody := fallback.(*nobodyTalk); nobody != linked {
				t.Errorf("linked %v: fallback %T", linked, fallback)
			}
			return &windowTalk{cat: cat, fallback: fallback, after: func(time.Duration) <-chan time.Time { return nil }, start: func(netWindowStep) (*netWindowProc, bool) { return nil, false }}, true
		}
		flags := map[string]string{"lang": "en"}
		if linked {
			flags[linkScanFlag] = testScanCode
		}
		if err := runNetworkScan(cli.Invocation{Flags: flags}); err != nil {
			t.Fatal(err)
		}
		if linked && f.scans != 0 {
			t.Fatalf("scanned with nobody to ask")
		}
		if !linked && (f.scans != 1 || !strings.Contains(f.out.String(), "Scan my network?")) {
			t.Fatalf("the console asks when the window is not shown:\n%s", f.out.String())
		}
	}
	var out []string
	n := &nobodyTalk{say: func(k string, _ map[string]string) { out = append(out, k) }}
	if n.step(netAskScan()) != netAnswerNotNow || n.step(netAskYesNo("network.confirm.own", nil)) != netAnswerNo || strings.Join(out, ",") != "network.no_console" {
		t.Fatalf("nobody: %v", out)
	}
}

// TestRunningStopsOnStopNow: «Stop now» and closing the window call stop;
// the end of the scan ends the wait.
func TestRunningStopsOnStopNow(t *testing.T) {
	cat, _ := catalog.Load("en")
	ev := make(chan netEvent, 4)
	var sent []netWindowStep
	w := &windowTalk{cat: cat, after: func(time.Duration) <-chan time.Time { return nil }, start: func(first netWindowStep) (*netWindowProc, bool) {
		return &netWindowProc{send: func(s netWindowStep) error { sent = append(sent, s); return nil }, ev: ev, end: func() {}, kill: func() {}}, true
	}}
	ev <- netEvent{shown: true}
	ev <- netEvent{seq: 1, id: "scan"}
	w.step(netAskScan())
	stopped := make(chan struct{})
	end, _ := w.running(func() { close(stopped) })
	if len(sent) != 1 || sent[0].Buttons[0].Text != "Stop now" || sent[0].TitleText != "Asking the devices on this network…" {
		t.Fatalf("running step %+v", sent)
	}
	ev <- netEvent{seq: sent[0].Seq, id: netAnswerStop}
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("«Stop now» did not stop the scan")
	}
	end()
	end2, _ := w.running(func() { t.Error("stopped with no press") })
	end2()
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

// TestNetworkScanNotWithoutRunningStep: the person answered in the window
// and the step that says the scan is running cannot be shown: nothing is
// sent, nothing of the scan is kept, the report is neither drawn nor
// opened, and the console says the scan failed.
func TestNetworkScanNotWithoutRunningStep(t *testing.T) {
	f := setupNetwork(t, "", localscan.Context{}, nil)
	w := withWindow(netAnswerScan, netAnswerYes)
	w.notShown = true
	scanNow(t)
	if f.scans != 0 || f.wrote("devices.json") || f.rewrites != 0 || len(f.opened) != 0 {
		t.Fatalf("scans %d, kept %v, drawn %d, opened %v", f.scans, f.wrote("devices.json"), f.rewrites, f.opened)
	}
	if !strings.Contains(f.out.String(), "The scan could not finish: the window could not show the scan. Nothing was saved.") {
		t.Fatalf("the console does not say the scan failed:\n%s", f.out.String())
	}
}

// TestNetworkNothingSavedWithoutRunningStep: «Nothing was saved.» is true.
// After «Scan my network» and «Yes», a running step that cannot be shown
// leaves the home folder as it was: the network's confirmation is not kept,
// and the next time asks again.
func TestNetworkNothingSavedWithoutRunningStep(t *testing.T) {
	f := setupNetwork(t, "", localscan.Context{}, nil)
	w := withWindow(netAnswerScan, netAnswerYes)
	w.notShown = true
	scanNow(t)
	if _, err := os.Stat(f.dir); !os.IsNotExist(err) {
		entries, _ := os.ReadDir(f.dir)
		t.Fatalf("the home folder was written: %v %v", err, entries)
	}
	w = withWindow(netAnswerScan, netAnswerNo)
	scanNow(t)
	if got := strings.Join(w.shown, " "); got != "network.scan.ask network.confirm.own network.confirm.declined" {
		t.Fatalf("the next time does not ask about the network again: %q", got)
	}

	// With a home folder already there, nothing in it changes either.
	f = setupNetwork(t, "", localscan.Context{}, nil)
	withWindow(netAnswerScan, netAnswerYes, netAnswerClose)
	scanNow(t)
	before := homeFiles(t, f.dir)
	w = withWindow(netAnswerScan, netAnswerYes)
	w.notShown = true
	networkCurrent = func() (localscan.Network, []localscan.Neighbour, error) {
		n, err := localscan.NetworkFor("eth0", "10.0.0.10/24", "10.0.0.1", "00:d0:ef:00:00:02")
		return n, nil, err
	}
	scanNow(t)
	if after := homeFiles(t, f.dir); !reflect.DeepEqual(before, after) {
		t.Fatalf("the home folder changed:\nbefore %v\nafter  %v", before, after)
	}
}

// TestNetworkNothingSavedWhenScanFails: a scan that fails after the running
// step, stopped before its first send included (the scan then ends with the
// stop as its error), leaves the home folder as it was, and the text says
// «Nothing was saved.».
func TestNetworkNothingSavedWhenScanFails(t *testing.T) {
	for name, scanErr := range map[string]error{"fails": errors.New("no socket"), "stopped before the first send": context.Canceled} {
		failing := func(f *networkFake) {
			networkScan = func(context.Context, localscan.Network, []localscan.Neighbour) (localscan.Inventory, error) {
				f.scans++
				return localscan.Inventory{}, scanErr
			}
		}
		// In the console, with no home folder yet.
		f := setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
		failing(f)
		scanNow(t)
		if f.scans != 1 || !strings.Contains(f.out.String(), "Nothing was saved.") {
			t.Fatalf("%s: scans %d, console:\n%s", name, f.scans, f.out.String())
		}
		if _, err := os.Stat(f.dir); !os.IsNotExist(err) {
			entries, _ := os.ReadDir(f.dir)
			t.Fatalf("%s: the home folder was written: %v %v", name, err, entries)
		}

		// In the window, with a home folder from an earlier scan of another
		// network: nothing in it changes, and the next time asks again.
		f = setupNetwork(t, "", localscan.Context{}, nil)
		withWindow(netAnswerScan, netAnswerYes, netAnswerClose)
		scanNow(t)
		before := homeFiles(t, f.dir)
		networkCurrent = func() (localscan.Network, []localscan.Neighbour, error) {
			n, err := localscan.NetworkFor("eth0", "10.0.0.10/24", "10.0.0.1", "00:d0:ef:00:00:02")
			return n, nil, err
		}
		failing(f)
		w := withWindow(netAnswerScan, netAnswerYes, netAnswerClose)
		scanNow(t)
		if !strings.Contains(strings.Join(w.shown, " "), "network.scan.failed") {
			t.Fatalf("%s: steps %v", name, w.shown)
		}
		if after := homeFiles(t, f.dir); !reflect.DeepEqual(before, after) {
			t.Fatalf("%s: the home folder changed:\nbefore %v\nafter  %v", name, before, after)
		}
		w = withWindow(netAnswerScan, netAnswerNo)
		scanNow(t)
		if got := strings.Join(w.shown, " "); got != "network.scan.ask network.confirm.own network.confirm.declined" {
			t.Fatalf("%s: the next time does not ask about the network again: %q", name, got)
		}
	}
}

// homeFiles is each file of the home folder and its content.
func homeFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = string(b)
	}
	return out
}

// TestWindowRunningNotShown: a window that cannot take the running step, or
// that is already gone, says so, notes the window failure as any window
// does, and the scan does not start.
func TestWindowRunningNotShown(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	ev := make(chan netEvent, 4)
	calls, noted := 0, 0
	w := &windowTalk{cat: cat, after: func(time.Duration) <-chan time.Time { return nil }, windowFailed: func() { noted++ }, start: func(first netWindowStep) (*netWindowProc, bool) {
		return &netWindowProc{send: func(netWindowStep) error {
			calls++
			return errors.New("pipe closed")
		}, ev: ev, end: func() {}, kill: func() {}}, true
	}}
	ev <- netEvent{shown: true}
	ev <- netEvent{seq: 1, id: netAnswerScan}
	if w.step(netAskScan()) != netAnswerScan {
		t.Fatal("no answer to the first step")
	}
	if noted != 0 {
		t.Fatalf("a window that answered noted %d failures", noted)
	}
	if _, ok := w.running(func() { t.Error("stopped") }); ok || calls != 1 || noted != 1 {
		t.Fatalf("running shown %v after a failed send (%d sends, %d noted)", ok, calls, noted)
	}
	if _, ok := w.running(func() {}); ok || noted != 2 {
		t.Fatalf("a gone window shows the running step, or notes nothing (%d noted)", noted)
	}
}

// TestNetworkWindowNoSelfTestWhenPublished: only a development build passes
// the self-test's variables to the window; any build with a version number,
// a prerelease, a test exe or a journeys candidate included, does not, and
// the window then answers nothing by itself.
func TestNetworkWindowNoSelfTestWhenPublished(t *testing.T) {
	env := []string{"PATH=/bin", networkSelfTestEnv + "=1", networkSelfTestAnswersEnv + "=scan,yes", "rosmarops_network_window_selftest=1", "ROSMAROPS_NETWORK_WINDOW_SHOT_DIR=x"}
	prev := version
	t.Cleanup(func() { version = prev })
	for v, kept := range map[string]bool{"1.4.2": false, devVersion: true, "0.27.0-rc1": false, "0.26.2-test.81": false, "0.26.2-journeys.3": false} {
		version = v
		got := strings.Join(networkWindowEnv(env), " ")
		has := strings.Contains(strings.ToUpper(got), "SELFTEST")
		if has != kept || !strings.Contains(got, "PATH=/bin") || !strings.Contains(got, "SHOT_DIR=x") {
			t.Errorf("%s: window environment %q", v, got)
		}
	}
}

// TestNetworkWindowTitleNotSplitByMaker: the title and the body are split by
// the catalog's text, not by the values put in it: a maker with «. » in its
// name stays in the title.
func TestNetworkWindowTitleNotSplitByMaker(t *testing.T) {
	for lang, body := range map[string]string{"en": "Is this your network", "es": "¿Es tu red"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := windowStep(cat, netAskYesNo("network.confirm.own", map[string]string{"gateway": "192.168.1.1", "maker": "Acme Co. Ltd"}), 1)
		if !strings.HasSuffix(s.TitleText, "(Acme Co. Ltd).") || !strings.HasPrefix(s.Body, body) {
			t.Errorf("%s: title %q, body %q", lang, s.TitleText, s.Body)
		}
		// The console says the whole text, as before.
		if c := cat.Text("network.confirm.own", map[string]string{"gateway": "192.168.1.1", "maker": "Acme Co. Ltd"}); !strings.Contains(c, "(Acme Co. Ltd). "+body) {
			t.Errorf("%s: console text %q", lang, c)
		}
	}
}

// TestNetworkWindowNoAnswerNoScan: what the window wrote is read as the
// answer. Nothing at all (nobody answered), or a window that was shown and
// then ended with no answer, is the step's «Not now» or «No»: nothing is
// scanned.
func TestNetworkWindowNoAnswerNoScan(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	talkOn := func(out string) *windowTalk {
		return &windowTalk{cat: cat, after: func(time.Duration) <-chan time.Time { return nil }, start: func(netWindowStep) (*netWindowProc, bool) {
			return &netWindowProc{send: func(netWindowStep) error { return nil }, ev: readNetworkWindow(strings.NewReader(out)), end: func() {}, kill: func() {}}, true
		}}
	}
	for name, out := range map[string]string{
		"empty":                  "",
		"an answer before SHOWN": "1 scan\n",
		"shown, no answer":       "SHOWN\nCLIENT=1,2\n",
		"shown, another step's":  "SHOWN\n2 scan\n",
	} {
		if got := talkOn(out).step(netAskScan()); got != netAnswerNotNow {
			t.Errorf("%s: scan question answered %q", name, got)
		}
		if got := talkOn(out).step(netAskYesNo("network.confirm.own", map[string]string{"gateway": "192.168.1.1", "maker": "IGT"})); got != netAnswerNo {
			t.Errorf("%s: network question answered %q", name, got)
		}
		f := setupNetwork(t, "", localscan.Context{}, nil)
		w := talkOn(out)
		networkWindowTalk = func(catalog.Catalog, netTalker, bool) (netTalker, bool) { return w, true }
		scanNow(t)
		if f.scans != 0 || f.wrote("devices.json") {
			t.Errorf("%s: scanned %d", name, f.scans)
		}
	}
}
