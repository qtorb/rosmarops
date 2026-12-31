package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
)

// The confirmation window is what a link from the Workspace or the report
// opens: one notice, or one problem, and the one thing to do with it. It
// shows the change before making it: the file that changes and what it
// adds. Opening it writes nothing; only the person's confirmation in it
// does, and only that change. A fix (rosmarops://fix/<finding id>) changes
// the agent's settings file through Guard; accepting or dismissing a
// problem (rosmarops://accept/<problem id>, rosmarops://dismiss/<problem
// id>) and marking a key in git as changed write ~/.rosmarops/config.json,
// as the findings window does.

// What the confirmation window does.
const (
	decideFix     = "fix"     // a fix that removes the notice
	decideReduce  = "reduce"  // a fix that lowers the exposure and leaves the notice
	decideApplied = "applied" // the fix is already in the file: nothing to do
	decideAccept  = "accept"  // accept every pending notice of a problem
	decideDismiss = "dismiss" // dismiss every notice of a problem
	decideRotated = "rotated" // a key in git the person says they changed
)

// The confirmation window's buttons.
const (
	decideBtnConfirm = "confirm"
	decideBtnNotNow  = "not-now"
	decideBtnUndo    = "undo"
	decideBtnCheck   = "check"
	decideBtnClose   = "close"
)

// decision is one confirmation: what it does, on which findings, and what
// it needs to do it and to undo it.
type decision struct {
	kind     string
	o        dismissOffer
	cfgPath  string
	stPath   string
	finding  string   // the notice of a fix or of a key in git
	ids      []string // the notices it changes
	severity string   // rules.SeverityRed or rules.SeverityYellow
	notice   string   // the notice's or the problem's title
	when     string   // a dismissal's «When it doesn't apply»
	credID   string   // a key in git: its credential
	// before are the lists of config.json as they were, for Undo.
	before config.AllowList
	// reply is the last fix's answer, for its Undo.
	reply fixReply
}

// decideRefusal is a link the window opens nothing for: the text key that
// says why, and its parameters.
type decideRefusal struct {
	key    string
	params map[string]string
}

// loadFixDecision is the confirmation of a «Fix it» link: the fix of
// finding id, or, for a key saved in git, «I have changed it».
func loadFixDecision(lang, cfgPath, stPath, id string) (decision, *decideRefusal) {
	if !guard.IsFindingID(id) {
		return decision{}, &decideRefusal{key: "guard.link.invalid"}
	}
	o, r := loadDecideOffer(lang, cfgPath)
	if r != nil {
		return decision{}, r
	}
	var card *report.FindingCard
	for i := range o.cards {
		if o.cards[i].ID == id {
			card = &o.cards[i]
		}
	}
	if card == nil {
		return decision{}, &decideRefusal{key: "guard.link.not_found"}
	}
	d := decision{o: o, cfgPath: cfgPath, stPath: stPath, finding: id, ids: []string{id}, severity: card.Severity, notice: card.Title, before: o.cfg.AllowList}
	switch {
	case o.fix != nil && o.fix.plans[id].FindingID != "":
		d.kind = decideFix
		if o.fix.kind(id) == guard.OfferReduce {
			d.kind = decideReduce
		}
	case o.fix != nil && o.fix.applied[id] != "":
		d.kind = decideApplied
	case card.CredID != "":
		d.kind, d.credID = decideRotated, card.CredID
	default:
		return decision{}, &decideRefusal{key: "guard.cli.no_recipe", params: map[string]string{"id": id}}
	}
	return d, nil
}

// loadProblemDecision is the confirmation of an accept or dismiss link:
// every pending notice of the problem whose id is id, and for a dismissal
// the accepted ones too, in the latest review on this computer.
func loadProblemDecision(lang, cfgPath, stPath, action, id string) (decision, *decideRefusal) {
	if !guard.IsProblemID(id) {
		return decision{}, &decideRefusal{key: "guard.link.invalid"}
	}
	o, r := loadDecideOffer(lang, cfgPath)
	if r != nil {
		return decision{}, r
	}
	v := o.v
	if err := v.LoadMapGraph(report.DataDir(o.reportDir)); err != nil {
		slog.Info("confirmation: the review's graph was not read; keys are not grouped by service", "err", err)
	}
	is, ok := report.IssueByID(v, o.cat, o.home, id)
	if !ok {
		return decision{}, &decideRefusal{key: "guard.link.not_found"}
	}
	d := decision{o: o, cfgPath: cfgPath, stPath: stPath, severity: is.Severity, notice: is.Title, before: o.cfg.AllowList}
	switch action {
	case guard.ProblemAccept:
		d.kind, d.ids = decideAccept, is.Pending
	default:
		d.kind, d.ids = decideDismiss, append(append([]string{}, is.Pending...), is.Accepted...)
	}
	if len(d.ids) == 0 {
		// Every notice of the problem is already accepted: nothing to accept.
		return decision{}, &decideRefusal{key: "guard.link.not_found"}
	}
	for _, c := range o.cards {
		if c.ID == d.ids[0] {
			d.when = c.WhenApplies
		}
	}
	return d, nil
}

// loadDecideOffer reads the latest review as the findings window does,
// or says why there is nothing to open.
func loadDecideOffer(lang, cfgPath string) (dismissOffer, *decideRefusal) {
	if outside, _ := dismissConfigOutside(cfgPath); outside {
		return dismissOffer{}, &decideRefusal{key: "findings.config_outside", params: map[string]string{"path": cfgPath}}
	}
	o, ok := dismissOfferHook(lang, cfgPath, false)
	if !ok {
		return dismissOffer{}, &decideRefusal{key: "guard.link.not_found"}
	}
	return o, nil
}

// confirmView is the question: the notice or the problem, what will
// happen, the file that changes and what it adds, and the action with «Not
// now» under it.
func (d *decision) confirmView() startView {
	cat := d.o.cat
	v := startView{Bar: -1, Notice: &viewNotice{Severity: d.severity, Name: cat.Text("findings."+d.severity, nil), Text: d.notice}}
	notNow := button(cat, decideBtnNotNow, "findings.no", nil)
	var primary startButton
	switch d.kind {
	case decideFix, decideReduce:
		p := d.o.fix.plans[d.finding]
		params := fixParams(cat, p)
		v.Lines = append(v.Lines, cat.Text("guard.fix.confirm.body", params))
		if d.kind == decideReduce {
			v.Title = cat.Text("decide.reduce.title", map[string]string{"agent": p.Agent})
			v.Lines = append(v.Lines, cat.Text("guard.reduce.confirm", nil))
			primary = button(cat, decideBtnConfirm, "guard.reduce.button", nil)
		} else {
			v.Title = cat.Text("guard.fix.confirm.title", map[string]string{"agent": p.Agent})
			if n := 1 + len(d.o.fix.together(d.finding)); n > 1 {
				v.Lines = append(v.Lines, cat.Text("guard.fix.confirm.many", map[string]string{"n": strconv.Itoa(n)}))
			}
			primary = button(cat, decideBtnConfirm, "guard.fix.button", nil)
		}
		v.Box = &viewBox{FileLabel: cat.Text("decide.file", nil), File: params["file"], AddsLabel: cat.Text("decide.adds", nil), Adds: planAdds(p)}
	case decideApplied:
		v.Title = cat.Text("start.title", nil)
		v.Lines = []string{d.o.fix.applied[d.finding]}
		v.Secondary = []startButton{button(cat, decideBtnClose, "network.window.close", nil)}
		return v
	case decideAccept, decideDismiss, decideRotated:
		list, entries := d.configAdds(time.Now())
		if len(d.ids) > 1 {
			v.Lines = append(v.Lines, cat.Text("decide.many", map[string]string{"n": strconv.Itoa(len(d.ids))}))
		}
		switch d.kind {
		case decideAccept:
			v.Title = cat.Text("decide.accept.title", nil)
			v.Lines = append(v.Lines, cat.Text("decide.accept.body", nil))
			primary = button(cat, decideBtnConfirm, "findings.accept", nil)
		case decideDismiss:
			v.Title = cat.Text("decide.dismiss.title", nil)
			v.Lines = append(v.Lines, cat.Text("decide.dismiss.body", nil))
			if d.when != "" {
				v.Lines = append(v.Lines, cat.Text("findings.when", nil)+" "+d.when)
			}
			primary = button(cat, decideBtnConfirm, "findings.dismiss", nil)
		default:
			// A key in git: the card's own line under «When it doesn't
			// apply» says what «I have changed it» records.
			for _, c := range d.o.cards {
				if c.ID == d.finding && c.WhenRotated != "" {
					v.Lines = append(v.Lines, c.WhenRotated)
				}
			}
			primary = button(cat, decideBtnConfirm, "findings.rotated", nil)
		}
		v.Box = &viewBox{
			FileLabel: cat.Text("decide.file", nil), File: guard.DisplayFile(d.cfgPath, d.o.home),
			AddsLabel: cat.Text("decide.adds", nil), Adds: append([]string{list}, entries...),
		}
	}
	v.Primary = &primary
	v.Secondary = []startButton{notNow}
	return v
}

// planAdds are a fix's lines in the box: the key of the file it changes,
// then one line per entry it adds, with «+» before; a value it replaces
// shows the value before with «−» and the new one with «+».
func planAdds(p guard.Plan) []string {
	out := []string{p.Change.Key}
	if len(p.Change.Rules) > 0 {
		for _, r := range p.Change.Rules {
			out = append(out, "+ "+r)
		}
		return out
	}
	// Reading the file to show what it holds writes nothing.
	if pp, err := guard.Prepare(p); err == nil && !pp.NoChange() {
		if b := pp.Before(); b.Existed && b.Value != nil {
			out = append(out, "− "+jsonValue(b.Value))
		}
	}
	return append(out, "+ "+jsonValue(p.Change.Value))
}

// jsonValue is a settings value as the file writes it.
func jsonValue(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// configAdds are the list of config.json a decision adds to and its new
// entries, as the file writes them.
func (d *decision) configAdds(now time.Time) (string, []string) {
	today := now.Local().Format("2006-01-02")
	entry := func(id string) string {
		return "+ " + jsonValue(map[string]string{"id": id, "date": today})
	}
	var list string
	var ids []string
	switch d.kind {
	case decideAccept:
		list, ids = "allow_list.accepted", d.ids
	case decideDismiss:
		list, ids = "allow_list.dismissed", d.ids
	default:
		list, ids = "allow_list.rotated_credentials", []string{d.credID}
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, entry(id))
	}
	return list, out
}

// busyView is the question while the change is written: both buttons off.
func busyView(v startView) startView {
	if v.Primary != nil {
		p := *v.Primary
		p.Enabled = false
		v.Primary = &p
	}
	sec := make([]startButton, len(v.Secondary))
	for i, b := range v.Secondary {
		b.Enabled = false
		sec[i] = b
	}
	v.Secondary = sec
	return v
}

// apply makes the change the person confirmed, and is the window after it.
func (d *decision) apply(now time.Time) startView {
	cat := d.o.cat
	done := func(text string, undo bool) startView {
		v := startView{Bar: -1, Title: d.confirmView().Title, Lines: []string{text}}
		check := button(cat, decideBtnCheck, "guard.fix.check", nil)
		v.Primary = &check
		if undo {
			v.Secondary = append(v.Secondary, button(cat, decideBtnUndo, "guard.fix.undo", nil))
		}
		v.Secondary = append(v.Secondary, button(cat, decideBtnClose, "network.window.close", nil))
		return v
	}
	closeOnly := func(text string) startView {
		return startView{Bar: -1, Title: d.confirmView().Title, Lines: []string{text}, Secondary: []startButton{button(cat, decideBtnClose, "network.window.close", nil)}}
	}
	switch d.kind {
	case decideFix, decideReduce:
		r, _ := d.o.fix.handle("fix " + d.finding)
		d.reply = r
		switch r.State {
		case "done":
			return done(r.Text, r.Undo)
		case "reduced":
			return done(cat.Text("guard.reduce.done.plain", nil), r.Undo)
		}
		return closeOnly(r.Text)
	case decideAccept, decideDismiss, decideRotated:
		if err := d.saveChoice(now); err != nil {
			slog.Warn("confirmation: config.json not written", "err", err)
			return closeOnly(cat.Text("guard.fix.refused.changed", fixParams(cat, guard.Plan{Path: d.cfgPath, Home: d.o.home})))
		}
		key := "decide.accept.done"
		if d.kind == decideDismiss {
			key = "decide.dismiss.done"
		}
		return done(cat.Text(key, nil), true)
	}
	return closeOnly("")
}

// undo puts back what apply changed, and is the window after it.
func (d *decision) undo(now time.Time) startView {
	cat := d.o.cat
	closeOnly := func(text string) startView {
		return startView{Bar: -1, Title: d.confirmView().Title, Lines: []string{text}, Secondary: []startButton{button(cat, decideBtnClose, "network.window.close", nil)}}
	}
	switch d.kind {
	case decideFix, decideReduce:
		r, _ := d.o.fix.handle("undo " + d.finding)
		return closeOnly(r.Text)
	default:
		al := d.before
		rotated := al.RotatedCredentials
		if err := writeFindingLists(d.cfgPath, d.o.reportDir, d.stPath, al.Dismissed, al.Accepted, &rotated); err != nil {
			slog.Warn("confirmation: config.json not put back", "err", err)
			return closeOnly(cat.Text("guard.undo.refused", fixParams(cat, guard.Plan{Path: d.cfgPath, Home: d.o.home})))
		}
		return closeOnly(cat.Text("decide.undone", nil))
	}
}

// saveChoice writes config.json with the decision added to what the person
// had already decided, through the findings window's own save: the other
// findings keep their list and their date. What they had decided is read
// from config.json as it is now, not from the review, so a confirmation
// made after the review is kept.
func (d *decision) saveChoice(now time.Time) error {
	cur, err := config.LoadConfig(d.cfgPath)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	al := cur.AllowList
	inAcc, inDis, inRot := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, e := range al.Accepted {
		inAcc[e.ID] = true
	}
	for _, e := range al.Dismissed {
		inDis[e.ID] = true
	}
	for _, e := range al.RotatedCredentials {
		inRot[e.ID] = true
	}
	add := map[string]bool{}
	for _, id := range d.ids {
		add[id] = true
	}
	var choice findingChoice
	for _, c := range d.o.cards {
		switch {
		case d.kind == decideRotated && c.ID == d.finding:
			choice.Rotated = append(choice.Rotated, c.ID)
		case d.kind == decideAccept && add[c.ID]:
			choice.Accepted = append(choice.Accepted, c.ID)
		case d.kind == decideDismiss && add[c.ID]:
			choice.Dismissed = append(choice.Dismissed, c.ID)
		case c.CredID != "" && inRot[c.CredID]:
			choice.Rotated = append(choice.Rotated, c.ID)
		case inDis[c.ID]:
			choice.Dismissed = append(choice.Dismissed, c.ID)
		case inAcc[c.ID]:
			choice.Accepted = append(choice.Accepted, c.ID)
		}
	}
	d.before = al
	return saveFindingChoice(d.cfgPath, d.o.reportDir, d.stPath, al, d.o.cards, choice, now.Local().Format("2006-01-02"))
}

// decideHost runs the confirmation window. Everything it touches from
// outside is a field, so the tests run it with a fake window.
type decideHost struct {
	d   *decision
	ui  startUI
	now func() time.Time
	// checkNow is «Check it now»: the start window, reviewing.
	checkNow func()
}

// run shows the confirmation until the person closes it. Opening it
// writes nothing: only «confirm» changes a file.
func (h *decideHost) run() int {
	h.ui.render(h.d.confirmView())
	current := h.d.confirmView()
	for ev := range h.ui.events() {
		if ev == "closed" {
			return 0
		}
		switch strings.TrimPrefix(ev, "press ") {
		case decideBtnConfirm:
			if current.Primary == nil || current.Primary.ID != decideBtnConfirm {
				continue
			}
			h.ui.render(busyView(current))
			current = h.d.apply(h.now())
			h.ui.render(current)
		case decideBtnUndo:
			current = h.d.undo(h.now())
			h.ui.render(current)
		case decideBtnCheck:
			h.ui.close()
			if h.checkNow != nil {
				h.checkNow()
			}
			return 0
		case decideBtnNotNow, decideBtnClose:
			h.ui.close()
			return 0
		}
	}
	return 0
}
