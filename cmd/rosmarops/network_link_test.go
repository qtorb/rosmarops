package main

import (
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/localscan"
)

// The code of the latest report in these tests.
const testScanCode = "0123456789abcdef"

func withLatestCode(t *testing.T, code string, ok bool) {
	t.Helper()
	old := latestReportCodeHook
	t.Cleanup(func() { latestReportCodeHook = old })
	latestReportCodeHook = func() (string, bool) { return code, ok }
}

// network_link_exact_form: only rosmarops://network/scan/<the latest
// report's code>, as the only argument, opens; a trailing slash, a query,
// a fragment, another action, no code, another code, a code of another form
// or a second argument is refused.
func TestNetworkLinkExactForm(t *testing.T) {
	withLatestCode(t, testScanCode, true)
	link := "rosmarops://network/scan/" + testScanCode
	args, ok := scanLinkArgs([]string{link})
	if !ok || strings.Join(args, " ") != "network scan --link "+testScanCode {
		t.Fatalf("the exact link: %v %v", args, ok)
	}
	for _, bad := range [][]string{
		{link + "/"},
		{link + "?x=1"},
		{link + "#home"},
		{link + "0"},
		{link[:len(link)-1]},
		{"rosmarops://network/scan"},
		{"rosmarops://network/scan/"},
		{"rosmarops://network/run/" + testScanCode},
		{"rosmarops://network/" + testScanCode},
		{"rosmarops://fix/" + testScanCode},
		{"rosmarops://network/scan/fedcba9876543210"},
		{"rosmarops://network/scan/0123456789ABCDEF"},
		{"rosmarops://network/scan/0123456%89abcdef"},
		{" " + link},
		{link + " "},
		{"\n" + link},
		{link + "\n"},
		{"rosmarops:network/scan/" + testScanCode},
		{"rosmarops:///network/scan/" + testScanCode},
		{"ROSMAROPS://NETWORK/SCAN/" + testScanCode},
		{"Rosmarops://network/scan/" + testScanCode},
		{"rosmarops://network/scan/0123456789abcdeg"},
		{link, "run"},
		{},
	} {
		if args, ok := scanLinkArgs(bad); ok {
			t.Errorf("%q opens %v", bad, args)
		}
		if len(bad) == 1 {
			if _, ok := linkArgs(bad); ok {
				t.Errorf("%q opens the findings window", bad)
			}
		}
	}
	withLatestCode(t, "", false)
	if _, ok := scanLinkArgs([]string{link}); ok {
		t.Error("with no report on this computer, the link opens")
	}
}

// network_link_goes_through_command: the link becomes `rosmarops network
// scan`, the command a person types, with its integrity check; in it,
// every check runs in the same order as for the typed command, and a code
// that is not the latest report's is refused there too.
func TestNetworkLinkGoesThroughCommand(t *testing.T) {
	withLatestCode(t, testScanCode, true)
	args, _ := scanLinkArgs([]string{"rosmarops://network/scan/" + testScanCode})
	var scan *cli.Command
	for _, c := range newRootCmd().Subs {
		if c.Name == args[0] {
			for _, s := range c.Subs {
				if s.Name == args[1] {
					scan = s
				}
			}
		}
	}
	if scan == nil || reflect.ValueOf(scan.Run).Pointer() != reflect.ValueOf(runNetworkScan).Pointer() ||
		reflect.ValueOf(scan.Before).Pointer() != reflect.ValueOf(integrityCheck).Pointer() {
		t.Fatal("the link does not open `rosmarops network scan` with its integrity check")
	}
	hidden := false
	for _, f := range scan.Flags {
		hidden = hidden || (f.Name == linkScanFlag && f.Hidden)
	}
	if !hidden {
		t.Fatal("the link's flag is not a hidden flag of the command")
	}

	linked := func(t *testing.T, look localscan.Context, err error, answers ...string) (*networkFake, *fakeTalk) {
		t.Helper()
		f := setupNetwork(t, "", look, err)
		w := withWindow(answers...)
		if err := runNetworkScan(cli.Invocation{Flags: map[string]string{"lang": "en", linkScanFlag: testScanCode}}); err != nil {
			t.Fatal(err)
		}
		if !f.leftConsole {
			t.Error("from the link the program's own console stays")
		}
		return f, w
	}
	for want, tc := range map[string]struct {
		look    localscan.Context
		err     error
		answers []string
	}{
		"network.no_network":  {err: localscan.ErrNoNetwork},
		"network.unsupported": {err: localscan.ErrUnsupported},
		"network.public":      {look: localscan.Context{Public: true, ProfileKnown: true}},
		"network.scan.ask":    {answers: []string{netAnswerNotNow}},
		"network.scan.ask network.confirm.own network.confirm.declined": {answers: []string{netAnswerScan, netAnswerNo}},
		"network.scan.ask network.confirm.own network.confirm.organisation network.confirm.declined": {
			look: localscan.Context{Organisation: []string{"mdm"}}, answers: []string{netAnswerScan, netAnswerYes, netAnswerNo},
		},
		"network.scan.ask network.confirm.own network.window.running network.window.no_report": {answers: []string{netAnswerScan, netAnswerYes}},
	} {
		f, w := linked(t, tc.look, tc.err, tc.answers...)
		if got := strings.Join(w.shown, " "); got != want {
			t.Errorf("steps %q, want %q", got, want)
		}
		if (f.scans == 1) != strings.Contains(want, "running") {
			t.Errorf("%s: scans %d", want, f.scans)
		}
		if f.out.Len() != 0 {
			t.Errorf("%s: from the link the console said %q", want, f.out.String())
		}
	}

	// Another code, at the command: refused like any link, nothing shown.
	f := setupNetwork(t, "", localscan.Context{}, nil)
	w := withWindow(netAnswerScan, netAnswerYes)
	withLatestCode(t, "fedcba9876543210", true)
	out := captureStdout(t, func() {
		if err := runNetworkScan(cli.Invocation{Flags: map[string]string{"lang": "en", linkScanFlag: testScanCode}}); err != nil {
			t.Fatal(err)
		}
	})
	if f.scans != 0 || len(w.shown) != 0 || f.leftConsole || !strings.Contains(out, "This is not a link RosmarOps can open. Nothing was changed.") {
		t.Fatalf("another code: scans %d, steps %v, out %q", f.scans, w.shown, out)
	}
}

// TestNetworkLinkOutsideWindows: on a system without the window, the link
// typed in a terminal has the conversation of `network scan`: the first
// step's text is in the console before any answer is read. With no console,
// no answer is read and nothing is scanned.
func TestNetworkLinkOutsideWindows(t *testing.T) {
	withLatestCode(t, testScanCode, true)
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	first := cat.Text("network.scan.ask", nil)

	f := setupNetwork(t, "", localscan.Context{}, nil)
	networkOnWindows = false
	var outAtFirstRead string
	networkIn = &firstReadSpy{r: strings.NewReader("y\ny\n"), seen: func() { outAtFirstRead = f.out.String() }}
	if err := runNetworkScan(cli.Invocation{Flags: map[string]string{"lang": "en", linkScanFlag: testScanCode}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(outAtFirstRead, first) {
		t.Fatalf("an answer was read before the first step's text was shown; the console then said %q", outAtFirstRead)
	}
	if f.leftConsole || f.scans != 1 || !strings.Contains(f.out.String(), "Devices found: 2") {
		t.Fatalf("left the console %v, scans %d, console:\n%s", f.leftConsole, f.scans, f.out.String())
	}

	f = setupNetwork(t, "", localscan.Context{}, nil)
	networkOnWindows = false
	networkCanAsk = func() bool { return false }
	networkIn = &firstReadSpy{r: strings.NewReader("y\ny\n"), seen: func() { t.Error("an answer was read with no console") }}
	if err := runNetworkScan(cli.Invocation{Flags: map[string]string{"lang": "en", linkScanFlag: testScanCode}}); err != nil {
		t.Fatal(err)
	}
	if f.scans != 0 {
		t.Fatalf("scanned %d times with no console", f.scans)
	}
	if _, err := os.Stat(f.dir); !os.IsNotExist(err) {
		t.Fatalf("the home folder was written (%v)", err)
	}
}

// firstReadSpy calls seen on the first read.
type firstReadSpy struct {
	r    io.Reader
	seen func()
	done bool
}

func (s *firstReadSpy) Read(p []byte) (int, error) {
	if !s.done {
		s.done = true
		s.seen()
	}
	return s.r.Read(p)
}

// network_link_no_scan_without_press: opening the link and not pressing
// «Scan my network» (closing the window, «Not now», ten minutes) sends
// nothing and keeps nothing: the scan never runs, and nothing is written.
func TestNetworkLinkNoScanWithoutPress(t *testing.T) {
	withLatestCode(t, testScanCode, true)
	for _, answers := range [][]string{nil, {netAnswerNotNow}, {"closed"}} {
		f := setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
		w := withWindow(answers...)
		if err := runNetworkScan(cli.Invocation{Flags: map[string]string{"lang": "en", linkScanFlag: testScanCode}}); err != nil {
			t.Fatal(err)
		}
		if f.scans != 0 || w.ran || f.rewrites != 0 || len(f.opened) != 0 {
			t.Fatalf("%v: scanned %d, ran %v, drew %d", answers, f.scans, w.ran, f.rewrites)
		}
		if _, err := os.Stat(f.dir); !os.IsNotExist(err) {
			t.Fatalf("%v: the home folder was written (%v)", answers, err)
		}
	}
}

// TestNetworkOneWindow: while a «Scan my network» window is open, another
// one, by the link or the command, ends without a window and scans nothing.
func TestNetworkOneWindow(t *testing.T) {
	withLatestCode(t, testScanCode, true)
	for _, flags := range []map[string]string{{"lang": "en"}, {"lang": "en", linkScanFlag: testScanCode}} {
		f := setupNetwork(t, "y\ny\n", localscan.Context{}, nil)
		networkLock = func() (func(), bool) { return func() {}, false }
		w := withWindow(netAnswerScan, netAnswerYes)
		if err := runNetworkScan(cli.Invocation{Flags: flags}); err != nil {
			t.Fatal(err)
		}
		if f.scans != 0 || len(w.shown) != 0 {
			t.Fatalf("%v: a second window: scans %d, steps %v", flags, f.scans, w.shown)
		}
	}
}

// captureStdout is what f prints on the standard output.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		var b strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		done <- b.String()
	}()
	defer func() { os.Stdout = old }()
	f()
	_ = w.Close()
	return <-done
}
