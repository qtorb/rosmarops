package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/homestore"
	"github.com/qtorb/rosmarops/internal/localscan"
	"github.com/qtorb/rosmarops/internal/report"
)

// The local network scan, program side. It runs only here: when the person
// types `rosmarops network scan`, or opens the report's «Scan my network»
// link (which opens this same command, only with the latest report's code),
// reads the text that says what it will do and presses «Scan my network» (or
// answers yes in the console), on a network they say is theirs. The link
// never scans by itself. Nothing else in the
// program imports internal/localscan (a trust test checks it), so run,
// session-check, statusline, the weekly task and the plugin cannot start it.
// What it finds stays in ~/.rosmarops/home/. The next review draws it in the
// HTML report's «My home», a page on this computer; it is never part of the
// report's JSON, the AI export, a results package, the usage statistics or
// a problem report.

// Seams for the tests; production reads the system and scans for real.
var (
	networkCurrent                = localscan.Current
	networkLook                   = localscan.Look
	networkScan                   = localscan.Scan
	networkHomeDir                = homestore.Dir
	networkNow                    = time.Now
	networkIn           io.Reader = os.Stdin
	networkOut          io.Writer = os.Stdout
	networkCanAsk                 = func() bool { return canAsk(os.Stdin, os.Stdout) }
	networkWindowTalk             = newNetworkWindowTalk
	networkLock                   = lockNetworkWindow
	networkLeaveConsole           = leaveOwnConsole
	// networkOnWindows: only Windows has the «Scan my network» window; on
	// another system the link's conversation is the console's own.
	networkOnWindows     = runtime.GOOS == "windows"
	networkRewriteReport = rewriteHomeReport
	networkOpenReport    = func(path string) { openReport(path) }
)

// newNetworkCmd is `rosmarops network scan` and `rosmarops network name`.
func newNetworkCmd() *cli.Command {
	return &cli.Command{
		Name: "network", Short: "cli.cmd.network.short",
		Subs: []*cli.Command{
			{
				Name: "scan", Short: "cli.cmd.network.scan.short", Args: 0,
				Flags: []cli.Flag{
					{Name: "lang", Default: systemLang(), Usage: "cli.flag.lang"},
					// The report's rosmarops://network/scan/<code> link opens
					// this command with its code.
					{Name: linkScanFlag, Hidden: true},
				},
				Before: integrityCheck,
				Run:    runNetworkScan,
			},
			{
				Name: "name", Short: "cli.cmd.network.name.short", Long: "cli.cmd.network.name.long", Args: 2,
				Flags: []cli.Flag{
					{Name: "lang", Default: systemLang(), Usage: "cli.flag.lang"},
					{Name: "room", Usage: "cli.flag.room"},
				},
				Before: integrityCheck,
				Run:    runNetworkName,
			},
		},
	}
}

// yesNo reads one answer per question from the same reader: only «y» or «s»
// is yes; anything else, or no answer, is no.
type yesNo struct {
	r   *bufio.Reader
	out io.Writer
	cat catalog.Catalog
}

func (q yesNo) ask(key string, p map[string]string) bool {
	fmt.Fprint(q.out, q.cat.Text(key, p))
	answer, _ := q.r.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes", "s", "si", "sí":
		return true
	}
	return false
}

func runNetworkScan(inv cli.Invocation) error {
	cat, err := catalog.Load(inv.Flags["lang"])
	if err != nil {
		return fmt.Errorf("load catalog: %w", err)
	}
	out := networkOut
	// From the report's link: only with the latest report's code, as main
	// already checked; anything else is refused like any link RosmarOps
	// does not open. On Windows its console is the program's own, and the
	// conversation is all in the window, so the console closes. On another
	// system there is no window: the link was typed in a terminal, and the
	// conversation is that of `network scan`, every text in view, or none
	// when there is no console.
	linked := inv.Flags[linkScanFlag] != ""
	windowOnly := linked && networkOnWindows
	if linked {
		if !scanLinkCurrent(inv.Flags[linkScanFlag]) {
			refuseLink()
			return nil
		}
		if windowOnly {
			networkLeaveConsole()
			out = io.Discard
		}
	}
	say := func(key string, p map[string]string) { fmt.Fprintln(out, cat.Text(key, p)) }

	// One «Scan my network» window at a time: another one open ends this
	// one, with nothing shown and nothing scanned.
	release, ok := networkLock()
	if !ok {
		say("network.scan.declined", nil)
		return nil
	}
	defer release()

	console := consoleTalk{q: yesNo{r: bufio.NewReader(networkIn), out: out, cat: cat}, say: say}
	// If the window cannot be shown, the console asks; with no console
	// either, nobody is asked and nothing is scanned.
	var fallback netTalker = console
	if windowOnly || !networkCanAsk() {
		fallback = &nobodyTalk{say: say}
	}
	var talk netTalker = console
	if w, ok := networkWindowTalk(cat, fallback, linked); ok {
		// The window counts as someone to ask.
		talk = w
	} else if !networkCanAsk() {
		// Nobody to ask, nobody to scan for: the scan never runs
		// unattended.
		say("network.no_console", nil)
		return nil
	}
	defer talk.close()

	n, neighbours, err := networkCurrent()
	switch {
	case errors.Is(err, localscan.ErrUnsupported):
		talk.step(netTell("network.unsupported", nil))
		return nil
	case err != nil:
		talk.step(netTell("network.no_network", nil))
		return nil
	}
	// A network Windows has as public is never scanned, whatever the
	// person answers.
	look := networkLook(n)
	if look.Public {
		talk.step(netTell("network.public", nil))
		return nil
	}

	// The signed text, then the scan only on «Scan my network» (or the
	// console's yes). «Not now», the X, Esc or ten minutes without an
	// answer scan nothing and show nothing more.
	if talk.step(netAskScan()) != netAnswerScan {
		if !talk.inWindow() {
			say("network.scan.declined", nil)
		}
		return nil
	}

	dir, err := networkHomeDir()
	if err != nil {
		return err
	}
	nets, err := homestore.LoadNetworks(dir)
	if err != nil {
		return err
	}
	gw := map[string]string{"gateway": n.Gateway.String(), "maker": gatewayMaker(cat, n.GatewayMAC)}
	known, ok := nets.Find(n.Gateway.String(), n.GatewayMAC)
	if !ok {
		if talk.step(netAskYesNo("network.confirm.own", gw)) != netAnswerYes {
			talk.step(netTell("network.confirm.declined", nil))
			return nil
		}
		known = homestore.Network{Gateway: n.Gateway.String(), GatewayMAC: n.GatewayMAC, ConfirmedAt: networkNow().UTC().Format(time.RFC3339)}
	}
	if len(look.Organisation) > 0 && known.ResponsibleAt == "" {
		if talk.step(netAskYesNo("network.confirm.organisation", nil)) != netAnswerYes {
			talk.step(netTell("network.confirm.declined", nil))
			return nil
		}
		known.ResponsibleAt = networkNow().UTC().Format(time.RFC3339)
	}

	// Ctrl+C, «Stop now» or closing the window stop the scan; what it
	// found until then is kept.
	sigCtx, stopSignal := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stopSignal()
	ctx, cancel := context.WithCancel(sigCtx)
	defer cancel()
	// Whether the person stopped it, to tell that apart from the scan's own
	// time limit, which ends it the same way.
	var personStopped atomic.Bool
	endRunning, shown := talk.running(func() { personStopped.Store(true); cancel() })
	if !shown {
		// Nothing is sent and nothing of the scan is kept: the person would
		// not see that it runs, nor how to stop it.
		say("network.scan.failed", map[string]string{"error": "the window could not show the scan"})
		return nil
	}
	result, err := networkScan(ctx, n, neighbours)
	endRunning()
	if err != nil {
		talk.step(netTell("network.scan.failed", map[string]string{"error": err.Error()}))
		return nil
	}
	// The confirmation is kept only once the scan has ended without an
	// error (finished, or stopped with what it found): when the running
	// step cannot be shown, or the scan fails, stopped before its first
	// send included, nothing of the network is saved and the next time asks
	// again, as the text that ends in «Nothing was saved.» says.
	nets.Put(known)
	if err := homestore.SaveNetworks(dir, nets); err != nil {
		return err
	}

	seen := make([]homestore.Device, 0, len(result.Devices))
	for _, d := range result.Devices {
		seen = append(seen, homestore.Device{
			Address: d.Address.String(), MAC: d.MAC, Manufacturer: d.Manufacturer,
			Names: d.Names, Services: d.Services, Model: d.Model,
		})
	}
	devs, err := homestore.LoadDevices(dir)
	if err != nil {
		return err
	}
	newKeys := devs.Merge(known.ID(), seen, networkNow())
	devs.SetNotRead(known.ID(), result.NotRead)
	unfinished := ""
	if result.Incomplete {
		unfinished = homestore.UnfinishedLimit
		if personStopped.Load() || sigCtx.Err() != nil {
			unfinished = homestore.UnfinishedStopped
		}
	}
	devs.SetUnfinished(known.ID(), unfinished)
	if err := homestore.SaveDevices(dir, devs); err != nil {
		return err
	}

	say("network.result.count", map[string]string{"n": fmt.Sprint(len(seen))})
	for _, d := range seen {
		fmt.Fprintln(out, deviceLine(cat, d, homestore.IsNew(newKeys, d), d.Address == n.Gateway.String()))
	}
	switch unfinished {
	case homestore.UnfinishedStopped:
		say("network.result.stopped", nil)
	case homestore.UnfinishedLimit:
		say("network.result.incomplete", nil)
	}
	for _, m := range result.NotRead {
		say("network.result.not_read", map[string]string{"method": methodName(m)})
	}
	say("network.result.silent", nil)
	say("network.result.saved", map[string]string{"dir": dir})

	// The home drawn in the last report, which then opens on «My home»;
	// with no report to draw it in, say so.
	path, err := networkRewriteReport()
	if err != nil {
		if !errors.Is(err, report.ErrNoHomeReport) {
			slog.Warn("home not drawn in the report", "err", err)
		}
		talk.step(netTell("network.window.no_report", nil))
		return nil
	}
	talk.close()
	networkOpenReport(path)
	return nil
}

// methodName is how the console names a scan method: the protocol's own
// name, the same in every language.
func methodName(m string) string {
	switch m {
	case localscan.MethodMDNS:
		return "mDNS"
	case localscan.MethodSSDP:
		return "SSDP"
	}
	return m
}

// gatewayMaker names the router's maker for the confirmation, or says it
// is unknown.
func gatewayMaker(cat catalog.Catalog, mac string) string {
	if m := localscan.Manufacturer(mac); m != "" {
		return m
	}
	return cat.Text("network.maker_unknown", nil)
}

// deviceLine is one device in the console: its address, what it calls
// itself, its model or maker, and whether it is new or the router.
func deviceLine(cat catalog.Catalog, d homestore.Device, isNew, router bool) string {
	parts := []string{fmt.Sprintf("  %-15s", d.Address)}
	if len(d.Names) > 0 {
		parts = append(parts, strings.Join(d.Names, ", "))
	}
	switch {
	case d.Model != "" && d.Manufacturer != "":
		parts = append(parts, d.Model+" ("+d.Manufacturer+")")
	case d.Model != "":
		parts = append(parts, d.Model)
	case d.Manufacturer != "":
		parts = append(parts, d.Manufacturer)
	case localscan.Randomized(d.MAC):
		parts = append(parts, cat.Text("network.device.private_address", nil))
	}
	if router {
		parts = append(parts, cat.Text("network.device.router", nil))
	}
	if isNew {
		parts = append(parts, cat.Text("network.device.new", nil))
	}
	return strings.Join(parts, "  ·  ")
}

// Bounds of what the person types for a device: a name and a room are short
// labels, one line each.
const (
	maxDeviceName = 60
	maxDeviceRoom = 40
)

// runNetworkName is `rosmarops network name <device> <name> [--room R]`:
// the person names a device of the network they scanned last, found by the
// hardware address or address its card in the report shows. An empty name
// forgets the name. It writes only names.json in the home folder, and it
// never touches the network.
func runNetworkName(inv cli.Invocation) error {
	cat, err := catalog.Load(inv.Flags["lang"])
	if err != nil {
		return fmt.Errorf("load catalog: %w", err)
	}
	out := networkOut
	say := func(key string, p map[string]string) { fmt.Fprintln(out, cat.Text(key, p)) }
	device, name, room := strings.TrimSpace(inv.Args[0]), strings.TrimSpace(inv.Args[1]), strings.TrimSpace(inv.Flags["room"])
	if !labelOK(name, maxDeviceName) || !labelOK(room, maxDeviceRoom) {
		say("network.name.invalid", map[string]string{"name": fmt.Sprint(maxDeviceName), "room": fmt.Sprint(maxDeviceRoom)})
		return nil
	}
	dir, err := networkHomeDir()
	if err != nil {
		return err
	}
	nets, err := homestore.LoadNetworks(dir)
	if err != nil {
		return err
	}
	devs, err := homestore.LoadDevices(dir)
	if err != nil {
		return err
	}
	inventory, _, ok := homestore.Latest(nets, devs)
	if !ok {
		say("network.name.no_scan", nil)
		return nil
	}
	var found *homestore.Device
	for i, d := range inventory.Devices {
		if strings.EqualFold(homestore.DeviceID(d), device) || strings.EqualFold(d.MAC, device) || d.Address == device {
			found = &inventory.Devices[i]
			break
		}
	}
	if found == nil {
		say("network.name.not_found", map[string]string{"device": device})
		return nil
	}
	names, err := homestore.LoadNames(dir)
	if err != nil {
		return err
	}
	names.Put(inventory.Network, *found, name, room, networkNow())
	if err := homestore.SaveNames(dir, names); err != nil {
		return err
	}
	if name == "" {
		say("network.name.forgotten", map[string]string{"device": device})
		return nil
	}
	say("network.name.saved", map[string]string{"device": device, "name": name})
	return nil
}

// labelOK: a name or room is one line of printable text, at most max
// characters.
func labelOK(s string, max int) bool {
	if utf8.RuneCountInString(s) > max {
		return false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// reportHome is the home the report's «My home» draws: the last scan of a
// network the person confirmed, with the names they gave. nil when there is
// none, or when the home folder cannot be read, which leaves the view
// explaining how to turn it on.
func reportHome() *report.Home {
	dir, err := networkHomeDir()
	if err != nil {
		slog.Warn("home folder", "err", err)
		return nil
	}
	nets, err := homestore.LoadNetworks(dir)
	if err != nil {
		slog.Warn("home networks", "err", err)
		return nil
	}
	devs, err := homestore.LoadDevices(dir)
	if err != nil {
		slog.Warn("home devices", "err", err)
		return nil
	}
	names, err := homestore.LoadNames(dir)
	if err != nil {
		// The devices still show, under the names they announce.
		slog.Warn("home names", "err", err)
		names = homestore.Names{}
	}
	return report.NewHome(nets, devs, names)
}
