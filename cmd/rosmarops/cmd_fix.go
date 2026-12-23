package main

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strconv"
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
	o, err := guard.OfferFor(f, home, os.Getenv)
	if errors.Is(err, guard.ErrNoFix) {
		fmt.Fprintln(os.Stdout, cat.Text("guard.cli.no_recipe", map[string]string{"id": id}))
		return nil
	}
	if err != nil {
		return fmt.Errorf("finding %s: %w", id, err)
	}
	p := o.Plan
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
	if o.Kind == guard.OfferApplied {
		// The file already holds the change: there is nothing to do, and
		// asking again would only say «Done» for nothing.
		text := appliedText(cat, p)
		if text == "" {
			text = cat.Text("guard.cli.no_recipe", map[string]string{"id": id})
		}
		fmt.Fprintln(os.Stdout, text)
		return nil
	}
	pp, err := guard.Prepare(p)
	if err != nil {
		if text, ok := guardRefusal(cat, p, err); ok {
			fmt.Fprintln(os.Stdout, text)
			return nil
		}
		return err
	}
	if o.Kind == guard.OfferReduce {
		fmt.Fprintln(os.Stdout, cat.Text("guard.reduce.confirm", nil))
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
	text, err := commitFix(cat, pp, now, o.Kind)
	if text != "" {
		fmt.Fprintln(os.Stdout, text)
	}
	return err
}

// appliedText says that a recipe's change is already in the file; "" for a
// recipe with no text for it.
func appliedText(cat catalog.Catalog, p guard.Plan) string {
	key := ""
	switch p.Recipe {
	case rules.ActionAskEditRule:
		key = "guard.applied"
	case rules.ActionAskReadRule:
		key = "guard.applied.read"
	}
	if key == "" {
		return ""
	}
	return cat.Text(key, map[string]string{"agent": p.Agent})
}

// doneText says how an applied change went: «Done» only when the finding
// goes away with it (for n findings when the one change fixes several);
// otherwise that it was applied and the finding stays. why says whether the
// finding shows, below this text, the line about console commands: only
// then does the text point the person to it.
func doneText(cat catalog.Catalog, p guard.Plan, kind string, n int, why bool) string {
	params := fixParams(cat, p)
	switch {
	case kind == guard.OfferReduce && why:
		return cat.Text("guard.reduce.done", params)
	case kind == guard.OfferReduce:
		return cat.Text("guard.reduce.done.plain", params)
	case n > 1:
		params["n"] = strconv.Itoa(n)
		return cat.Text("guard.fix.done.many", params)
	}
	return cat.Text("guard.fix.done", params)
}

// commitFix writes an accepted fix and returns the text that says how it
// went: done, or the refusal.
func commitFix(cat catalog.Catalog, pp *guard.Prepared, now time.Time, kind string) (string, error) {
	if err := pp.Commit(now); err != nil {
		if text, ok := guardRefusal(cat, pp.Plan, err); ok {
			return text, nil
		}
		return "", err
	}
	// The console shows nothing below this line, so it never says «see why
	// below».
	return doneText(cat, pp.Plan, kind, 1, false), nil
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

// fixOffer is «Fix it» in the findings window: the plan of each finding
// that has a change to make. It exists only while `rosmarops findings` shows
// the window; never after a review, from the scheduled task or from any
// other command.
type fixOffer struct {
	cat   catalog.Catalog
	plans map[string]guard.Plan
	// kinds says what each plan does (guard.OfferFix or guard.OfferReduce);
	// a plan with no kind is a fix.
	kinds map[string]string
	// applied are the findings whose change is already in the file, with
	// the line that says so ("" when there is no text for the recipe).
	// They have no plan: there is nothing to press.
	applied map[string]string
	// pressed is, for a finding fixed together with another one by the same
	// change, the finding whose fix was pressed: Undo undoes that one.
	pressed map[string]string
	// why are the findings that show, below the fix's own text, the line
	// about console commands allowed without asking.
	why map[string]bool
	now func() time.Time
}

// newFixOffer is the offer for the findings of the last review v.
func newFixOffer(cat catalog.Catalog, v report.V2, home string) *fixOffer {
	o := &fixOffer{cat: cat, plans: map[string]guard.Plan{}, kinds: map[string]string{}, applied: map[string]string{}, now: time.Now}
	for _, list := range [][]rules.Finding{v.Findings, v.Dismissed} {
		for _, f := range list {
			of, err := guard.OfferFor(f, home, os.Getenv)
			if err != nil {
				continue
			}
			if of.Kind == guard.OfferApplied {
				o.applied[f.ID] = appliedText(cat, of.Plan)
				continue
			}
			o.plans[f.ID], o.kinds[f.ID] = of.Plan, of.Kind
		}
	}
	return o
}

// kind is what finding id's plan does.
func (o *fixOffer) kind(id string) string {
	if k := o.kinds[id]; k != "" {
		return k
	}
	return guard.OfferFix
}

// known reports whether the window has something to say about fixing
// finding id: a change to make, or that it is already made.
func (o *fixOffer) known(id string) bool {
	if o == nil {
		return false
	}
	if _, ok := o.plans[id]; ok {
		return true
	}
	_, ok := o.applied[id]
	return ok
}

// together are the other findings the fix of finding id fixes too: those
// whose own fix is the very same change (same file, key and value) and goes
// away with it. A change that only lowers the exposure fixes none.
func (o *fixOffer) together(id string) []string {
	p, ok := o.plans[id]
	if !ok || o.kind(id) != guard.OfferFix {
		return nil
	}
	var out []string
	for other, q := range o.plans {
		if other != id && o.kind(other) == guard.OfferFix && guard.SameChange(p, q) {
			out = append(out, other)
		}
	}
	sort.Strings(out)
	return out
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
	// Also are the other findings the same change fixed, or that the Undo
	// put back: the window draws them the same way.
	Also []string `json:"also,omitempty"`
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
		// A finding fixed by another one's change is undone by undoing
		// that change, which puts all of them back.
		first := id
		if f, ok := o.pressed[id]; ok {
			first = f
		}
		if err := guard.Undo(o.plans[first], now); err != nil {
			text, _ := guardRefusal(o.cat, p, err)
			if text == "" {
				slog.Info("guard: undo failed", "finding", id, "err", err)
			}
			return fixReply{Text: text, State: refusalState(err)}, true
		}
		var also []string
		for _, other := range append([]string{first}, o.together(first)...) {
			delete(o.pressed, other)
			if other != id {
				also = append(also, other)
			}
		}
		return fixReply{Text: o.cat.Text("guard.fix.undone", nil), State: "undone", Also: also}, true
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
	if o.kind(id) == guard.OfferReduce {
		// The change is made and can be undone, but the finding stays: it
		// is not drawn as fixed.
		return fixReply{Text: doneText(o.cat, p, guard.OfferReduce, 1, o.why[id]), Undo: guard.HasFix(p.Home, id, p.Path), State: "reduced"}, true
	}
	also := o.together(id)
	if o.pressed == nil {
		o.pressed = map[string]string{}
	}
	for _, other := range also {
		o.pressed[other] = id
	}
	return fixReply{Text: doneText(o.cat, p, guard.OfferFix, 1+len(also), false), Undo: guard.HasFix(p.Home, id, p.Path), State: "done", Also: also}, true
}

// fixCard is what the window shows about fixing one finding.
type fixCard struct {
	// Offer: there is a change to make, with a button named Label. Body
	// says which file changes and what, File is that file as Body names it,
	// and Note is one more line under it: that the one change fixes several
	// findings, or that it does not remove this one.
	Offer bool
	Label string
	Body  string
	File  string
	Note  string
	// Fixable: the change makes the finding go away. Only then is it «Fix
	// it», counted as fixable and marked with the blue dot.
	Fixable bool
	// Applied says the change is already in the file; nothing to press.
	Applied string
}

// card is what the window shows about fixing finding id.
func (o *fixOffer) card(id string) fixCard {
	if o == nil {
		return fixCard{}
	}
	p, found := o.plans[id]
	if !found {
		return fixCard{Applied: o.applied[id]}
	}
	params := fixParams(o.cat, p)
	c := fixCard{Offer: true, Body: o.cat.Text("guard.fix.confirm.body", params), File: params["file"]}
	if o.kind(id) == guard.OfferReduce {
		c.Label = o.cat.Text("guard.reduce.button", nil)
		c.Note = o.cat.Text("guard.reduce.confirm", nil)
		return c
	}
	c.Fixable = true
	c.Label = o.cat.Text("guard.fix.button", nil)
	if n := 1 + len(o.together(id)); n > 1 {
		c.Note = o.cat.Text("guard.fix.confirm.many", map[string]string{"n": strconv.Itoa(n)})
	}
	return c
}

// confirm is what the window says before a fix of finding id, which file
// changes and what, and that file as the text names it; ok is false when
// the finding has no change to make.
func (o *fixOffer) confirm(id string) (body, file string, ok bool) {
	c := o.card(id)
	return c.Body, c.File, c.Offer
}
