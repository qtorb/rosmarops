//go:build windows

package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/state"
	"github.com/qtorb/rosmarops/internal/winpath"
)

// dismissCard is one finding as the window draws it (BV-184 §4). It carries no
// secret and no graph detail; only what the person reads.
type dismissCard struct {
	ID    string `json:"id"`
	Sev   string `json:"sev"`   // "red" or "yellow"
	Title string `json:"title"` // the finding's title
	What  string `json:"what"`  // the report's «what it means»
	Why   string `json:"why"`   // why the finding still stands, or empty
	When  string `json:"when"`  // findings.when.<rule>
	New   bool   `json:"new"`   // a new finding
	Since string `json:"since"` // the localized «open since» sentence; empty when New
	Agent string `json:"agent"` // the agent, or empty for a machine finding
	Group string `json:"group"` // "new", "rest", "accepted", "dismissed" or "rotated"
	// State is the button chosen when the window opens (BV-236 §5, BV-314):
	// "accepted" («Lo asumo»), "dismissed" («Descartar»), "rotated" («Ya la
	// he cambiado») or "" (pending).
	State string `json:"state"`
	// Rotatable marks a key saved in git (BV-314): only its row has «Ya la
	// he cambiado», and its detail adds WhenRotated under «When it doesn't
	// apply».
	Rotatable   bool   `json:"rotatable"`
	WhenRotated string `json:"when_rotated"`
	// Fix offers «Fix it» on the finding (only from `rosmarops findings`).
	// FixBody says, before the click, which file changes and what; FixFile
	// is that file as FixBody names it, set in a fixed-width font.
	Fix     bool   `json:"fix"`
	FixBody string `json:"fix_body"`
	FixFile string `json:"fix_file"`
	// FixLabel is the button's name: «Fix it» only when the change makes
	// the finding go away (Fixable), and then it counts as fixable and has
	// the blue dot; another name when it only lowers the exposure. FixNote
	// is one more line under FixBody.
	FixLabel string `json:"fix_label"`
	FixNote  string `json:"fix_note"`
	Fixable  bool   `json:"fixable"`
	// Applied says the change is already in the file: no button.
	Applied string `json:"applied"`
}

// windowProblem is one row of the window's list: a problem, with the
// report's title for it and its findings (cards) in the report's order.
// Count is «{n} findings», empty for a problem of one finding, whose row is
// the finding's own.
type windowProblem struct {
	ID       string   `json:"id"`
	Sev      string   `json:"sev"` // "red" or "yellow"
	Title    string   `json:"title"`
	Count    string   `json:"count"`
	Findings []string `json:"findings"`
}

// windowProblemsFrom are ps as the window draws them.
func windowProblemsFrom(ps []report.Problem) []windowProblem {
	out := make([]windowProblem, 0, len(ps))
	for _, p := range ps {
		out = append(out, windowProblem{ID: p.Key, Sev: p.Severity, Title: p.Title, Count: p.CountText, Findings: p.Findings})
	}
	return out
}

// windowProblems gives the problems of the findings window being shown, or
// is nil: the window then lists one row per finding.
var windowProblems func() []report.Problem

// offerProblemsInWindow makes the next findings window list the problems of
// (one row per problem), and returns the function that takes it back.
func offerProblemsInWindow(of func() []report.Problem) func() {
	windowProblems = of
	return func() { windowProblems = nil }
}

// dismissWindowConfig is everything the window draws, all text from the
// catalog, passed as base64 JSON on the first stdin line (BV-184 §4).
type dismissWindowConfig struct {
	Title        string `json:"title"`
	Q            string `json:"q"`
	Text         string `json:"text"`
	GroupNew     string `json:"group_new"`
	GroupRest    string `json:"group_rest"`
	GroupAccept  string `json:"group_accepted"`
	GroupDismiss string `json:"group_dismissed"`
	Accept       string `json:"accept"`  // «Lo asumo»
	Dismiss      string `json:"dismiss"` // «Descartar»
	Rotate       string `json:"rotate"`  // «Ya la he cambiado» (BV-314)
	Red          string `json:"red"`
	Yellow       string `json:"yellow"`
	SubNew       string `json:"sub_new"`
	WhatLabel    string `json:"what_label"`
	WhenLabel    string `json:"when_label"`
	// W3: «{accepted} · {dismissed}», each with its form of 1, or TallyNone.
	Tally       string `json:"tally"`
	TallyAOne   string `json:"tally_a_one"`
	TallyAOther string `json:"tally_a_other"`
	TallyDOne   string `json:"tally_d_one"`
	TallyDOther string `json:"tally_d_other"`
	TallyNone   string `json:"tally_none"`
	// BV-314: the keys changed, added to the tally only when a row offers
	// «Ya la he cambiado».
	TallyROne   string `json:"tally_r_one"`
	TallyROther string `json:"tally_r_other"`
	// Guard: «Fix it» and «Undo».
	FixButton string `json:"fix_button"`
	Undo      string `json:"undo"`
	// Check is «Check it now», beside «Undo» on a finding just fixed; empty
	// when the window cannot fix. Checked is what the review it ran found,
	// shown above the findings when the window opens again, and CheckedFewer
	// whether findings went away.
	Check        string        `json:"check,omitempty"`
	Checked      string        `json:"checked,omitempty"`
	CheckedFewer bool          `json:"checked_fewer,omitempty"`
	No           string        `json:"no"`
	Save         string        `json:"save"`
	Cards        []dismissCard `json:"cards"`
	// Problems are the list's rows, one per problem; empty, the list has one
	// row per finding.
	Problems     []windowProblem `json:"problems,omitempty"`
	Icon         string          `json:"icon"`
	IconFallback string          `json:"iconfallback"`
	// EncProbe is a fixed string with non-ASCII characters used only by the
	// self-test to check the UTF-8 pipeline end to end.
	EncProbe string `json:"enc_probe"`
	// Map is the last review's map, placed for the window, the same the
	// report draws (report.BuildWindowMap).
	Map *report.WindowMap `json:"map,omitempty"`
	// T are the map window's other texts, by catalog code (mapWindowTextKeys).
	T map[string]string `json:"t"`
	// IntroSeen: the person already closed «How to read the map», so it does
	// not open by itself.
	IntroSeen bool `json:"intro_seen"`
	// Focus is the finding a rosmarops:// link opens the window on, with its
	// panel open; empty when the window was not opened from a link.
	Focus string `json:"focus,omitempty"`
}

// mapWindowTextKeys are the catalog codes the map window shows besides the
// fields above, as templates: the window fills {n}, {urgent}, {review},
// {from} and {to} itself.
var mapWindowTextKeys = []string{
	"map.aria", "map.screen", "map.level1", "map.level1.counts", "map.level2.can", "map.level2.none", "map.level2.hidden",
	"map.level3", "map.level3.fix", "map.level3.from", "map.line.findings", "map.more", "map.legend.ok",
	"map.sev.red", "map.sev.amb", "map.sev.ok",
	"map.kind.agent", "map.kind.key", "map.kind.file", "map.kind.server", "map.kind.service", "map.kind.home",
	"map.kind.internet", "map.kind.more",
	"guard.map.fixable", "guard.map.count", "guard.map.count.one", "guard.map.fixed", "guard.map.others",
	"guard.map.by_hand", "guard.map.before", "guard.map.after", "guard.fix.how_by_hand",
	"guard.legend.red", "guard.legend.amber", "guard.legend.blue", "guard.legend.green", "guard.legend.reopen",
	"guard.intro.title", "guard.intro.body", "guard.intro.ok",
}

// withMap adds the map to the window's configuration, as the window draws
// it (mapForWindow), and returns it for the session that places it again.
func withMap(c dismissWindowConfig, mapOf func() report.WindowMap, canFix bool) (dismissWindowConfig, *report.WindowMap) {
	if mapOf == nil {
		return c, nil
	}
	m := mapForWindow(mapOf(), canFix)
	c.Map = &m
	return c, &m
}

// windowState is the state the map window records «How to read the map» in,
// or "" when it is not shown from a review the person asked for.
var windowState string

// offerIntroInWindow makes the next findings window read and record in the
// state at path whether «How to read the map» was seen, and returns the
// function that takes it back.
func offerIntroInWindow(path string) func() {
	windowState = path
	return func() { windowState = "" }
}

// introSeen is whether the state at path records «How to read the map» as
// seen; a state that cannot be read counts as seen, so the window does not
// show it every time it opens without being able to record it.
func introSeen(path string) bool {
	if path == "" {
		return true
	}
	st, err := state.LoadState(path)
	if err != nil {
		return true
	}
	return st.MapIntroSeen()
}

// windowFocus is the finding the next findings window opens on, or "".
var windowFocus string

// offerFocusInWindow makes the next findings window open on finding id, with
// its panel open, and returns the function that takes it back. Choosing the
// finding changes nothing: only «Fix it» in the panel does.
func offerFocusInWindow(id string) func() {
	windowFocus = id
	return func() { windowFocus = "" }
}

// dismissEncProbe is the fixed probe string (a middle dot, an á and an ñ).
const dismissEncProbe = "·áñ"

// windowFix is the «Fix it» offer of the findings window being shown, or nil.
var windowFix *fixOffer

// offerFixInWindow makes the next findings window offer «Fix it» with o, and
// returns the function that takes the offer back.
func offerFixInWindow(o *fixOffer) func() {
	windowFix = o
	return func() { windowFix = nil }
}

// dismissWindowConfigFrom builds the window config from the finding cards and
// the catalog. The per-card «open since» subtitle is resolved here (with the
// localized long date already in the card), so the window only draws strings.
func dismissWindowConfigFrom(cat catalog.Catalog, cards []report.FindingCard) dismissWindowConfig {
	icon, _ := os.Executable()
	out := dismissWindowConfig{
		Title:        "RosmarOps",
		Q:            cat.Text("findings.q.accept", nil),    // W1
		Text:         cat.Text("findings.text.accept", nil), // W2
		GroupNew:     cat.Text("findings.group.new", nil),
		GroupRest:    cat.Text("findings.group.rest", nil),
		GroupAccept:  cat.Text("findings.group.accepted", nil),
		GroupDismiss: cat.Text("findings.group.dismissed", nil),
		Accept:       cat.Text("findings.accept", nil),
		Dismiss:      cat.Text("findings.dismiss", nil),
		Rotate:       cat.Text("findings.rotated", nil),
		Red:          cat.Text("findings.red", nil),
		Yellow:       cat.Text("findings.yellow", nil),
		SubNew:       cat.Text("findings.sub.new", nil),
		WhatLabel:    cat.Text("findings.what", nil),
		WhenLabel:    cat.Text("findings.when", nil),
		Tally:        cat.Text("findings.tally", nil),
		TallyAOne:    cat.Text("findings.tally.accepted.one", nil),
		TallyAOther:  cat.Text("findings.tally.accepted.other", nil),
		TallyDOne:    cat.Text("findings.tally.dismissed.one", nil),
		TallyDOther:  cat.Text("findings.tally.dismissed.other", nil),
		TallyNone:    cat.Text("findings.tally.none", nil),
		TallyROne:    cat.Text("findings.tally.rotated.one", nil),
		TallyROther:  cat.Text("findings.tally.rotated.other", nil),
		No:           cat.Text("findings.no", nil),
		FixButton:    cat.Text("guard.fix.button", nil),
		Undo:         cat.Text("guard.fix.undo", nil),
		Save:         cat.Text("findings.save", nil),
		Icon:         icon,
		EncProbe:     dismissEncProbe,
		T:            map[string]string{},
	}
	for _, k := range mapWindowTextKeys {
		out.T[k] = cat.Text(k, nil)
	}
	for _, c := range cards {
		sub := ""
		if !c.New && c.Since != "" {
			sub = cat.Text("findings.sub.since", map[string]string{"date": c.Since})
		}
		card := dismissCard{
			ID: c.ID, Sev: c.Severity, Title: c.Title, What: c.WhatItMeans, Why: c.Why, When: c.WhenApplies,
			New: c.New, Since: sub, Agent: c.Agent, Group: c.Group,
			State:     cardState(c.Group),
			Rotatable: c.CredID != "", WhenRotated: c.WhenRotated,
		}
		fc := windowFix.card(c.ID)
		card.Fix, card.FixBody, card.FixFile = fc.Offer, fc.Body, fc.File
		card.FixLabel, card.FixNote, card.Fixable, card.Applied = fc.Label, fc.Note, fc.Fixable, fc.Applied
		out.Cards = append(out.Cards, card)
	}
	if windowFix != nil {
		out.Check = cat.Text("guard.fix.check", nil)
	}
	return out
}

// cardState is the button a card's group starts chosen: «Lo asumo» for the
// accepted group, «Descartar» for the dismissed one, none (pending) otherwise.
func cardState(group string) string {
	switch group {
	case report.CardGroupAccepted:
		return "accepted"
	case report.CardGroupDismissed:
		return "dismissed"
	}
	return ""
}

func dismissWindowInput(c dismissWindowConfig) string {
	b, _ := json.Marshal(c)
	return base64.StdEncoding.EncodeToString(b)
}

// driveDismissWindow reads the window's answer (BV-236 §5, BV-314): "save",
// then a line of the space-separated ids marked «Descartar», a line of those
// marked «Lo asumo» and a line of those marked «Ya la he cambiado» (any
// possibly empty); or "cancel" (or a closed stream) for «Not now». It returns
// the lists and whether saved.
func driveDismissWindow(out io.Reader) (findingChoice, bool) {
	return driveMapWindow(out, nil, nil)
}

// driveDismissWindowFix is driveDismissWindow that also answers the window's
// «fix <id>» and «undo <id>» lines, sent after the person confirmed in it,
// with one base64 JSON line on reply.
func driveDismissWindowFix(out io.Reader, fix *fixOffer, reply io.Writer) (findingChoice, bool) {
	return driveMapWindow(out, &mapWindowSession{fix: fix}, reply)
}

// showDismiss shows the findings window on Windows and returns both lists the
// person left chosen and whether they saved. Any failure to show the window is
// logged and treated as «Not now».
func showDismiss(cards []report.FindingCard, cat catalog.Catalog, mapOf func() report.WindowMap) (findingChoice, bool) {
	// With a Workspace, the problems and what to do with them are there,
	// with a confirmation window for each: the big window is not shown, and
	// `rosmarops findings` lists the findings in the console.
	if workspaceConnectedHook() {
		return consoleDismiss(cards, cat, mapOf)
	}
	ps := winpath.PowerShellExe()
	if ps == "" {
		ps = "powershell"
	}
	cmd := exec.Command(ps, windowCmdArgs()...)
	cmd.Env = winpath.ChildEnv(findingsWindowEnv(os.Environ()))
	stdin, err := cmd.StdinPipe()
	if err != nil {
		recordWindowFailure()
		return findingChoice{}, false
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		recordWindowFailure()
		return findingChoice{}, false
	}
	// Under the self-test hook only, the window's error output goes to the
	// run's log when it ends; otherwise it stays discarded.
	errOut := selfTestStderr(findingsSelfTestEnv)
	if errOut != nil {
		cmd.Stderr = errOut
	}
	defer logSelfTestStderr(errOut, "findings")
	if err := cmd.Start(); err != nil {
		slog.Info("dismiss window not shown", "err", err)
		recordWindowFailure()
		return findingChoice{}, false
	}
	if err := writeWindow(stdin, mapWindowScript); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		recordWindowFailure()
		return findingChoice{}, false
	}
	fix := windowFix
	cfg, m := withMap(dismissWindowConfigFrom(cat, cards), mapOf, fix != nil)
	cfg.IntroSeen = introSeen(windowState)
	if windowProblems != nil {
		cfg.Problems = windowProblemsFrom(windowProblems())
	}
	cfg.Focus = windowFocus
	if windowChecked.Text != "" {
		// After «Check it now» the window opens on all the findings: the one
		// it was opened for may be gone.
		cfg.Checked, cfg.CheckedFewer, cfg.Focus = windowChecked.Text, windowChecked.Fewer, ""
	}
	sess := &mapWindowSession{fix: fix, m: m, statePath: windowState}
	if _, err := stdin.Write([]byte(dismissWindowInput(cfg) + "\n")); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return findingChoice{}, false
	}
	type res struct {
		ids   findingChoice
		saved bool
	}
	done := make(chan res, 1)
	go func() {
		ids, saved := driveMapWindow(stdout, sess, stdin)
		done <- res{ids, saved}
	}()
	var out res
	select {
	case out = <-done:
	case <-time.After(15 * time.Minute):
		slog.Info("dismiss window: no answer in 15 minutes; closing as «Not now»")
		_ = cmd.Process.Kill()
		<-done
	}
	_ = stdin.Close()
	waitWindowExit(cmd, "findings", windowExitLimit)
	return out.ids, out.saved
}

// workspaceConnectedHook reports whether this computer is connected to a
// Workspace: the permission in the state and the local credential, never
// the network. The tests replace it.
var workspaceConnectedHook = func() bool {
	paths, err := resolveSpacePaths()
	return err == nil && isSpaceConnected(paths)
}
