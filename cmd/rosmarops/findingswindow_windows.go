//go:build windows

package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/winpath"
)

// dismissCard is one finding as the window draws it (BV-184 §4). It carries no
// secret and no graph detail; only what the person reads.
type dismissCard struct {
	ID    string `json:"id"`
	Sev   string `json:"sev"`   // "red" or "yellow"
	Title string `json:"title"` // the finding's title
	What  string `json:"what"`  // the report's «what it means»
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
	// Fix offers «Fix it» in the open detail (only from `rosmarops
	// findings`), with the question the window asks before it.
	Fix      bool   `json:"fix"`
	FixTitle string `json:"fix_title"`
	FixBody  string `json:"fix_body"`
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
	// Guard: «Fix it», the question's two buttons and «Undo».
	FixButton    string        `json:"fix_button"`
	FixYes       string        `json:"fix_yes"`
	FixNo        string        `json:"fix_no"`
	Undo         string        `json:"undo"`
	No           string        `json:"no"`
	Save         string        `json:"save"`
	Cards        []dismissCard `json:"cards"`
	Icon         string        `json:"icon"`
	IconFallback string        `json:"iconfallback"`
	// EncProbe is a fixed string with non-ASCII characters used only by the
	// self-test to check the UTF-8 pipeline end to end.
	EncProbe string `json:"enc_probe"`
	// Map is the last review's map, placed for the window, the same the
	// report draws (report.BuildWindowMap). The window does not draw it yet.
	Map *report.WindowMap `json:"map,omitempty"`
}

// withMap adds the map to the window's configuration.
func withMap(c dismissWindowConfig, mapOf func() report.WindowMap) dismissWindowConfig {
	if mapOf != nil {
		m := mapOf()
		c.Map = &m
	}
	return c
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
		FixYes:       cat.Text("guard.fix.confirm.yes", nil),
		FixNo:        cat.Text("guard.fix.confirm.no", nil),
		Undo:         cat.Text("guard.fix.undo", nil),
		Save:         cat.Text("findings.save", nil),
		Icon:         icon,
		EncProbe:     dismissEncProbe,
	}
	for _, c := range cards {
		sub := ""
		if !c.New && c.Since != "" {
			sub = cat.Text("findings.sub.since", map[string]string{"date": c.Since})
		}
		card := dismissCard{
			ID: c.ID, Sev: c.Severity, Title: c.Title, What: c.WhatItMeans, When: c.WhenApplies,
			New: c.New, Since: sub, Agent: c.Agent, Group: c.Group,
			State:     cardState(c.Group),
			Rotatable: c.CredID != "", WhenRotated: c.WhenRotated,
		}
		card.FixTitle, card.FixBody, card.Fix = windowFix.confirm(c.ID)
		out.Cards = append(out.Cards, card)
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
	return driveDismissWindowFix(out, nil, nil)
}

// driveDismissWindowFix is driveDismissWindow that also answers the window's
// «fix <id>» and «undo <id>» lines, sent after the person confirmed in it,
// with one base64 JSON line on reply.
func driveDismissWindowFix(out io.Reader, fix *fixOffer, reply io.Writer) (findingChoice, bool) {
	r := bufio.NewReader(out)
	first, _ := r.ReadString('\n')
	for fix != nil && reply != nil {
		ans, ok := fix.handle(strings.TrimRight(first, "\r\n"))
		if !ok {
			break
		}
		b, _ := json.Marshal(ans)
		if _, err := io.WriteString(reply, base64.StdEncoding.EncodeToString(b)+"\n"); err != nil {
			return findingChoice{}, false
		}
		first, _ = r.ReadString('\n')
	}
	noteSelfTestShown(first, "findings", findingsSelfTestEnv)
	if strings.TrimRight(first, "\r\n") != "save" {
		return findingChoice{}, false
	}
	dismissed, _ := r.ReadString('\n')
	accepted, _ := r.ReadString('\n')
	rotated, _ := r.ReadString('\n')
	return findingChoice{Dismissed: strings.Fields(dismissed), Accepted: strings.Fields(accepted), Rotated: strings.Fields(rotated)}, true
}

// showDismiss shows the findings window on Windows and returns both lists the
// person left chosen and whether they saved. Any failure to show the window is
// logged and treated as «Not now».
func showDismiss(cards []report.FindingCard, cat catalog.Catalog, mapOf func() report.WindowMap) (findingChoice, bool) {
	ps := winpath.PowerShellExe()
	if ps == "" {
		ps = "powershell"
	}
	cmd := exec.Command(ps, windowCmdArgs()...)
	cmd.Env = winpath.ChildEnv(os.Environ())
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
	if err := writeWindowScript(stdin, dismissWindowScript); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		recordWindowFailure()
		return findingChoice{}, false
	}
	if _, err := stdin.Write([]byte(dismissWindowInput(withMap(dismissWindowConfigFrom(cat, cards), mapOf)) + "\n")); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return findingChoice{}, false
	}
	type res struct {
		ids   findingChoice
		saved bool
	}
	done := make(chan res, 1)
	fix := windowFix
	go func() {
		ids, saved := driveDismissWindowFix(stdout, fix, stdin)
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
