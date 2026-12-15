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
	"strings"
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
// types `rosmarops network scan`, reads the text that says what it will do
// and answers yes, on a network they say is theirs. Nothing else in the
// program imports internal/localscan (a trust test checks it), so run,
// session-check, statusline, the weekly task and the plugin cannot start it.
// What it finds stays in ~/.rosmarops/home/. The next review draws it in the
// HTML report's «My home», a page on this computer; it is never part of the
// report's JSON, the AI export, a results package, the usage statistics or
// a problem report.

// Seams for the tests; production reads the system and scans for real.
var (
	networkCurrent             = localscan.Current
	networkLook                = localscan.Look
	networkScan                = localscan.Scan
	networkHomeDir             = homestore.Dir
	networkNow                 = time.Now
	networkIn        io.Reader = os.Stdin
	networkOut       io.Writer = os.Stdout
	networkCanAsk              = func() bool { return canAsk(os.Stdin, os.Stdout) }
	networkAskWindow           = askNetworkWindow
)

// newNetworkCmd is `rosmarops network scan` and `rosmarops network name`.
func newNetworkCmd() *cli.Command {
	return &cli.Command{
		Name: "network", Short: "cli.cmd.network.short",
		Subs: []*cli.Command{
			{
				Name: "scan", Short: "cli.cmd.network.scan.short", Args: 0,
				Flags:  []cli.Flag{{Name: "lang", Default: systemLang(), Usage: "cli.flag.lang"}},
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
	say := func(key string, p map[string]string) { fmt.Fprintln(out, cat.Text(key, p)) }

	// Nobody to ask, nobody to scan for: the scan never runs unattended.
	if !networkCanAsk() {
		say("network.no_console", nil)
		return nil
	}
	n, neighbours, err := networkCurrent()
	switch {
	case errors.Is(err, localscan.ErrUnsupported):
		say("network.unsupported", nil)
		return nil
	case err != nil:
		say("network.no_network", nil)
		return nil
	}
	look := networkLook(n)
	if look.Public {
		say("network.public", nil)
		return nil
	}

	// The scan starts only when the person presses «Scan my network» under
	// the text that says what it does (the window, on Windows), or answers
	// yes to the same text in the console where there is no window.
	q := yesNo{r: bufio.NewReader(networkIn), out: out, cat: cat}
	switch networkAskWindow(cat) {
	case networkWindowScan:
	case networkWindowNotNow:
		say("network.scan.declined", nil)
		return nil
	default:
		if !q.ask("network.scan.ask", nil) {
			say("network.scan.declined", nil)
			return nil
		}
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
		if !q.ask("network.confirm.own", gw) {
			say("network.confirm.declined", nil)
			return nil
		}
		known = homestore.Network{Gateway: n.Gateway.String(), GatewayMAC: n.GatewayMAC, ConfirmedAt: networkNow().UTC().Format(time.RFC3339)}
	}
	if len(look.Organisation) > 0 && known.ResponsibleAt == "" {
		if !q.ask("network.confirm.organisation", nil) {
			say("network.confirm.declined", nil)
			return nil
		}
		known.ResponsibleAt = networkNow().UTC().Format(time.RFC3339)
	}
	nets.Put(known)
	if err := homestore.SaveNetworks(dir, nets); err != nil {
		return err
	}

	say("network.scan.running", nil)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	result, err := networkScan(ctx, n, neighbours)
	if err != nil {
		say("network.scan.failed", map[string]string{"error": err.Error()})
		return nil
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
	if err := homestore.SaveDevices(dir, devs); err != nil {
		return err
	}

	say("network.result.count", map[string]string{"n": fmt.Sprint(len(seen))})
	for _, d := range seen {
		fmt.Fprintln(out, deviceLine(cat, d, homestore.IsNew(newKeys, d), d.Address == n.Gateway.String()))
	}
	if result.Incomplete {
		say("network.result.incomplete", nil)
	}
	for _, m := range result.NotRead {
		say("network.result.not_read", map[string]string{"method": methodName(m)})
	}
	say("network.result.silent", nil)
	say("network.result.saved", map[string]string{"dir": dir})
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
