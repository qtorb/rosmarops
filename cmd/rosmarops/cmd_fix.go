package main

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// newFixCmd is `rosmarops fix <finding>`: it applies the finding's fix recipe
// to the agent's own settings file, only after the person answers yes to the
// question that says which file changes and what for. `--undo` puts the key
// back while it still holds what the fix left. It is the only command that
// writes an agent's settings, and only when the person runs it.
func newFixCmd() *cli.Command {
	return &cli.Command{
		Name: "fix", Short: "guard.fix.button", Long: "guard.cli.help", Args: 1,
		Flags: []cli.Flag{
			{Name: "lang", Default: systemLang(), Usage: "cli.flag.lang"},
			{Name: "undo", Bool: true, Usage: "guard.fix.undo"},
		},
		Before: integrityCheck,
		Run:    runFix,
	}
}

func runFix(inv cli.Invocation) error {
	cat, err := catalog.Load(inv.Flags["lang"])
	if err != nil {
		cat, _ = catalog.Load(catalog.DefaultLang)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home: %w", err)
	}
	id := inv.Args[0]
	f, err := lastReviewFinding(id)
	if errors.Is(err, errNotInReview) {
		fmt.Fprintln(os.Stdout, cat.Text("guard.link.not_found", nil))
		return nil
	}
	if err != nil {
		return err
	}
	// Undo has to reach a fix that is already in the file, also one Guard no
	// longer offers because its change removes nothing more.
	planFor := guard.OfferFor
	if inv.Flags["undo"] == "true" {
		planFor = guard.PlanFor
	}
	p, err := planFor(f, home, os.Getenv)
	if errors.Is(err, guard.ErrNoFix) {
		fmt.Fprintln(os.Stdout, cat.Text("guard.cli.no_recipe", map[string]string{"id": id}))
		return nil
	}
	if err != nil {
		return fmt.Errorf("finding %s: %w", id, err)
	}
	now := time.Now()
	if err := guard.Prune(home, now); err != nil {
		return fmt.Errorf("guard log: %w", err)
	}
	if inv.Flags["undo"] == "true" {
		text, err := undoFix(cat, p, now)
		if text != "" {
			fmt.Fprintln(os.Stdout, text)
		}
		return err
	}
	pp, err := guard.Prepare(p)
	if err != nil {
		if text, ok := guardRefusal(cat, p, err); ok {
			fmt.Fprintln(os.Stdout, text)
			return nil
		}
		return err
	}
	fmt.Fprint(os.Stdout, cat.Text("guard.console.prompt", fixParams(cat, p))+" ")
	if !isTerminal(os.Stdin) {
		fmt.Fprintln(os.Stdout)
		return nil // no one to answer: nothing changes
	}
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if !consoleYes(line) {
		return nil
	}
	text, err := commitFix(cat, pp, now)
	if text != "" {
		fmt.Fprintln(os.Stdout, text)
	}
	return err
}

// commitFix writes an accepted fix and returns the text that says how it
// went: done, or the refusal.
func commitFix(cat catalog.Catalog, pp *guard.Prepared, now time.Time) (string, error) {
	if err := pp.Commit(now); err != nil {
		if text, ok := guardRefusal(cat, pp.Plan, err); ok {
			return text, nil
		}
		return "", err
	}
	return cat.Text("guard.fix.done", fixParams(cat, pp.Plan)), nil
}

// undoFix undoes the last fix of the plan's finding and returns its text.
func undoFix(cat catalog.Catalog, p guard.Plan, now time.Time) (string, error) {
	if err := guard.Undo(p, now); err != nil {
		if text, ok := guardRefusal(cat, p, err); ok {
			return text, nil
		}
		return "", err
	}
	return cat.Text("guard.fix.undone", nil), nil
}

// fixParams are the parameters of the guard.* texts for a plan.
func fixParams(cat catalog.Catalog, p guard.Plan) map[string]string {
	home, _ := os.UserHomeDir()
	if p.Home != "" {
		home = p.Home
	}
	change := cat.Text("guard.recipe."+p.Recipe, map[string]string{"target": report.ListNames(cat, p.Targets)})
	return map[string]string{"agent": p.Agent, "file": guard.DisplayFile(p.Path, home), "change": change, "id": p.FindingID}
}

// guardRefusal is the text of a refusal; false for any other error.
func guardRefusal(cat catalog.Catalog, p guard.Plan, err error) (string, bool) {
	params := fixParams(cat, p)
	for _, r := range []struct {
		err error
		key string
	}{
		{guard.ErrChanged, "guard.fix.refused.changed"},
		{guard.ErrManaged, "guard.fix.refused.managed"},
		{guard.ErrOutsideHome, "guard.fix.refused.outside_home"},
		{guard.ErrLocked, "guard.fix.refused.locked"},
		{guard.ErrNoRecord, "guard.undo.nothing"},
		{guard.ErrLink, "guard.fix.refused.link"},
		{guard.ErrFormat, "guard.fix.refused.format"},
		{guard.ErrUndoChanged, "guard.undo.refused"},
	} {
		if errors.Is(err, r.err) {
			return cat.Text(r.key, params), true
		}
	}
	return "", false
}

// lastReviewFinding is the finding with this id in the last review, among
// the active and the dismissed ones.
func lastReviewFinding(id string) (rules.Finding, error) {
	cfgPath, err := config.ResolveConfigPath()
	if err != nil {
		return rules.Finding{}, fmt.Errorf("resolve config path: %w", err)
	}
	cfg, err := config.LoadConfig(cfgPath)
	if err != nil {
		return rules.Finding{}, fmt.Errorf("load config: %w", err)
	}
	reportDir := cfg.ReportDirectory
	if reportDir == "" {
		if reportDir, err = report.DefaultReportDir(); err != nil {
			return rules.Finding{}, fmt.Errorf("resolve report dir: %w", err)
		}
	}
	v, err := report.ReadV2(report.DataDir(reportDir), nil, 0)
	if err != nil {
		return rules.Finding{}, fmt.Errorf("read the last review: %w", err)
	}
	for _, list := range [][]rules.Finding{v.Findings, v.Dismissed} {
		for _, f := range list {
			if f.ID == id {
				return f, nil
			}
		}
	}
	return rules.Finding{}, fmt.Errorf("finding %s: %w", id, errNotInReview)
}

// errNotInReview is a finding id that is not in the last review: there is
// nothing RosmarOps can fix for it.
var errNotInReview = errors.New("not in the last review")

// fixable reports whether the window offers «Fix it» on a finding, and with
// which plan.
func fixable(f rules.Finding, home string) (guard.Plan, bool) {
	p, err := guard.OfferFor(f, home, os.Getenv)
	return p, err == nil
}

// fixOffer is «Fix it» in the findings window: the plan of each finding that
// has a fix recipe. It exists only while `rosmarops findings` shows the
// window; never after a review, from the scheduled task or from any other
// command.
type fixOffer struct {
	cat   catalog.Catalog
	plans map[string]guard.Plan
	now   func() time.Time
}

// newFixOffer is the offer for the findings of the last review v.
func newFixOffer(cat catalog.Catalog, v report.V2, home string) *fixOffer {
	o := &fixOffer{cat: cat, plans: map[string]guard.Plan{}, now: time.Now}
	for _, list := range [][]rules.Finding{v.Findings, v.Dismissed} {
		for _, f := range list {
			if p, ok := fixable(f, home); ok {
				o.plans[f.ID] = p
			}
		}
	}
	return o
}

// fixReply is the window's answer to a «fix» or «undo» line: the text to show,
// whether Undo is offered next, and which outcome it was (State), so the map
// window knows how to draw the line and where the focus goes: "done",
// "undone", the refusal's text key without "guard." («fix.refused.managed»,
// «undo.refused», …), or "" when nothing could be done for another reason.
type fixReply struct {
	Text  string `json:"text"`
	Undo  bool   `json:"undo"`
	State string `json:"state,omitempty"`
}

// refusalState is the reply state of a refusal: the key of its text without
// "guard."; "" for any other error.
func refusalState(err error) string {
	for _, r := range []struct {
		err   error
		state string
	}{
		{guard.ErrChanged, "fix.refused.changed"},
		{guard.ErrManaged, "fix.refused.managed"},
		{guard.ErrOutsideHome, "fix.refused.outside_home"},
		{guard.ErrLocked, "fix.refused.locked"},
		{guard.ErrNoRecord, "undo.nothing"},
		{guard.ErrLink, "fix.refused.link"},
		{guard.ErrFormat, "fix.refused.format"},
		{guard.ErrUndoChanged, "undo.refused"},
	} {
		if errors.Is(err, r.err) {
			return r.state
		}
	}
	return ""
}

// handle runs one «fix <id>» or «undo <id>» line from the window, after the
// person confirmed in it, and returns the reply. ok is false for any other
// line.
func (o *fixOffer) handle(line string) (fixReply, bool) {
	op, id, _ := strings.Cut(strings.TrimSpace(line), " ")
	if op != "fix" && op != "undo" {
		return fixReply{}, false
	}
	p, found := o.plans[id]
	if !found {
		return fixReply{}, true
	}
	now := o.now()
	if err := guard.Prune(p.Home, now); err != nil {
		slog.Info("guard: log pruning failed", "err", err)
	}
	if op == "undo" {
		if err := guard.Undo(p, now); err != nil {
			text, _ := guardRefusal(o.cat, p, err)
			if text == "" {
				slog.Info("guard: undo failed", "finding", id, "err", err)
			}
			return fixReply{Text: text, State: refusalState(err)}, true
		}
		return fixReply{Text: o.cat.Text("guard.fix.undone", nil), State: "undone"}, true
	}
	pp, err := guard.Prepare(p)
	if err != nil {
		text, _ := guardRefusal(o.cat, p, err)
		if text == "" {
			slog.Info("guard: fix not applied", "finding", id, "err", err)
		}
		return fixReply{Text: text, State: refusalState(err)}, true
	}
	if err := pp.Commit(now); err != nil {
		text, _ := guardRefusal(o.cat, p, err)
		if text == "" {
			slog.Info("guard: fix not applied", "finding", id, "err", err)
		}
		return fixReply{Text: text, State: refusalState(err)}, true
	}
	return fixReply{Text: o.cat.Text("guard.fix.done", fixParams(o.cat, p)), Undo: guard.HasFix(p.Home, id, p.Path), State: "done"}, true
}

// confirm is what the window says before a fix of finding id, which file
// changes and what, and that file as the text names it; ok is false when
// the finding has no fix.
func (o *fixOffer) confirm(id string) (body, file string, ok bool) {
	if o == nil {
		return "", "", false
	}
	p, found := o.plans[id]
	if !found {
		return "", "", false
	}
	params := fixParams(o.cat, p)
	return o.cat.Text("guard.fix.confirm.body", params), params["file"], true
}
