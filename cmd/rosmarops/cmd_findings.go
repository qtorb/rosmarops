package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/state"
)

// newFindingsCmd is `rosmarops findings` (BV-184): it opens the «No me afecta»
// window (Windows) or the console list (macOS/Linux) with the last review's
// findings, at any time, so the person can dismiss findings or recover ones
// they dismissed before — without waiting for a new finding.
func newFindingsCmd() *cli.Command {
	return &cli.Command{
		Name: "findings", Short: "cli.cmd.findings.short", Long: "cli.cmd.findings.long", Args: cli.AnyArgs,
		Flags: []cli.Flag{
			{Name: "lang", Default: systemLang(), Usage: "cli.flag.lang"},
			// A rosmarops://fix/<id> link opens the window on that finding.
			{Name: linkFindingFlag, Hidden: true},
		},
		Before: integrityCheck,
		Run:    runFindings,
	}
}

func runFindings(inv cli.Invocation) error {
	cfgPath, err := config.ResolveConfigPath()
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	// CTO-49 v2: a configuration outside ~/.rosmarops (a ./rosmarops.config.json
	// in the working directory) is never changed: say so and write nothing.
	if outside, _ := dismissConfigOutside(cfgPath); outside {
		cat, err := catalog.Load(inv.Flags["lang"])
		if err != nil {
			cat, _ = catalog.Load(catalog.DefaultLang)
		}
		fmt.Fprintln(os.Stdout, cat.Text("findings.config_outside", map[string]string{"path": cfgPath}))
		return nil
	}
	stPath, err := state.StatePath()
	if err != nil {
		return fmt.Errorf("resolve state path: %w", err)
	}
	// From a link: the window opens on that finding only when it is in the
	// last review and has a fix recipe; otherwise it says so and opens
	// nothing. Opening changes nothing: only «Fix it» in the window writes.
	if id := inv.Flags[linkFindingFlag]; id != "" {
		if !linkFindingFixable(inv.Flags["lang"], cfgPath, id) {
			cat, err := catalog.Load(inv.Flags["lang"])
			if err != nil {
				cat, _ = catalog.Load(catalog.DefaultLang)
			}
			switch _, err := lastReviewFinding(id); {
			case !guard.IsFindingID(id):
				fmt.Fprintln(os.Stdout, cat.Text("guard.link.invalid", nil))
			case errors.Is(err, errNotInReview):
				fmt.Fprintln(os.Stdout, cat.Text("guard.link.not_found", nil))
			default:
				fmt.Fprintln(os.Stdout, cat.Text("guard.cli.no_recipe", map[string]string{"id": id}))
			}
			pauseOwnConsole(cat)
			return nil
		}
		defer offerFocusInWindow(id)()
	}
	// `rosmarops findings` always shows (no «only when new» gate).
	offerDismissAfterReport(inv.Flags["lang"], cfgPath, stPath, false, time.Now())
	return nil
}
