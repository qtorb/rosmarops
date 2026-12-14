package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/homestore"
	"github.com/qtorb/rosmarops/internal/localscan"
)

// The local network scan, program side. It runs only here: when the person
// types `rosmarops network scan`, reads the text that says what it will do
// and answers yes, on a network they say is theirs. Nothing else in the
// program imports internal/localscan (a trust test checks it), so run,
// session-check, statusline, the weekly task and the plugin cannot start it.
// What it finds stays in ~/.rosmarops/home/ and is never part of a report,
// a results package, the usage statistics or a problem report.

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

// newNetworkCmd is `rosmarops network scan`.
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
	say("network.result.silent", nil)
	say("network.result.saved", map[string]string{"dir": dir})
	return nil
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
