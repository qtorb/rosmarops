package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/kit"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/state"
)

// The start window is what RosmarOps shows when it is opened with no
// arguments (the Start menu, a double click) or through the space's
// rosmarops://run link. It only reads the state and the latest report to
// show them, and writes nothing: a review starts only when the person
// presses «Review now», and runs in a hidden child process (start-child) so
// that it can be cancelled while the window stays open. «See findings» and
// «Connect to my space» run in a child too, with the integrity check their
// commands have.

// spaceURL is the address «Open my space» asks the system to open in the
// default browser. The browser makes that connection; RosmarOps opens no
// socket for it and adds nothing to the address.
const spaceURL = "https://app.rosmarops.com"

// The start window's buttons, as the window reports them when pressed.
const (
	startBtnCheck     = "check"
	startBtnFindings  = "findings"
	startBtnSpaceOpen = "space-open"
	startBtnConnect   = "connect"
	startBtnReport    = "report"
	startBtnNetwork   = "network"
	startBtnCancel    = "cancel"
	startBtnClose     = "close"
)

// startReposSlowAfter is how long the repositories count may stay still
// before the window explains that one repository takes long, as the
// console does.
const startReposSlowAfter = reposSlowAfter

// startData is what the start window shows when no review is running. It is
// read from the state, the latest report and the space's local credential;
// reading it writes nothing and opens no socket.
type startData struct {
	hasRun     bool                // the state records a finished review
	lastRun    time.Time           // when; zero when it cannot be read
	unreadable bool                // there is a review but its report cannot be read
	reds       int                 // red findings not accepted, as the report counts them
	score      *int                // the machine score; nil when there is none
	reason     string              // why there is no score (index reason code)
	band       string              // the score's band (index.Band*); "" with no score
	tally      report.ProblemTally // the problems in red and in amber, as the Workspace counts them
	space      bool                // this computer is connected to a Workspace
}

// loadStartData reads the start window's data. It never writes: the state is
// only read, and so are the configuration, report.v2.json and its graph.
// The repositories are not searched for: the window reads the report as it
// was written.
func loadStartData() startData {
	var d startData
	stPath, err := state.StatePath()
	if err != nil {
		return d
	}
	st, err := state.LoadState(stPath)
	if err != nil || !st.HasRun() {
		d.space = startSpaceConnected(stPath)
		return d
	}
	d.hasRun = true
	if t, err := time.Parse(time.RFC3339, st.LastRun); err == nil {
		d.lastRun = t
	}
	d.space = startSpaceConnected(stPath)
	reportDir := ""
	if cfgPath, err := config.ResolveConfigPath(); err == nil {
		if cfg, err := config.LoadConfig(cfgPath); err == nil {
			reportDir = cfg.ReportDirectory
		}
	}
	if reportDir == "" {
		if reportDir, err = report.DefaultReportDir(); err != nil {
			d.unreadable = true
			return d
		}
	}
	dataDir := report.DataDir(reportDir)
	v, err := report.ReadV2(dataDir, nil, 0)
	if err != nil {
		slog.Info("start window: the latest report was not read", "err", err)
		d.unreadable = true
		return d
	}
	d.reds, d.score, d.reason, d.band = startCounts(v)
	withGraph := v
	if err := withGraph.LoadMapGraph(dataDir); err != nil {
		slog.Info("start window: the review's graph was not read; keys are not grouped by service", "err", err)
	}
	d.tally = report.Tally(withGraph)
	return d
}

// startSpaceConnected is isSpaceConnected for the start window: the
// permission in the state and the local credential, never the network.
func startSpaceConnected(stPath string) bool {
	storePath, err := kit.StorePath()
	if err != nil {
		return false
	}
	return isSpaceConnected(spacePaths{store: storePath, state: stPath})
}

// startCounts are the report's red findings not accepted, the score the
// report shows (ShownScore) and its band, or why there is none.
func startCounts(v report.V2) (reds int, score *int, reason, band string) {
	for _, f := range v.Findings {
		if f.Severity == rules.SeverityRed && f.Accepted == nil {
			reds++
		}
	}
	m := report.ShownScore(v)
	if m.Value != nil {
		n := *m.Value
		return reds, &n, "", m.Band
	}
	return reds, nil, m.Unavailable, ""
}

// startButton is one of the window's buttons.
type startButton struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Enabled bool   `json:"enabled"`
}

// startView is what the window draws: the title, up to two lines, the
// progress bar (Bar -1 when there is none), the primary button across the
// whole width and the secondary ones under it. The window draws exactly
// this; every text comes from the catalog.
type startView struct {
	Title     string        `json:"title"`
	Lines     []string      `json:"lines"`
	Bar       int           `json:"bar"`
	BarName   string        `json:"barname"`
	Primary   *startButton  `json:"primary"`
	Secondary []startButton `json:"secondary"`
	// Notice and Box are the confirmation window's: the notice the
	// question is about, and the change it makes. The start window's
	// views have neither.
	Notice *viewNotice `json:"notice,omitempty"`
	Box    *viewBox    `json:"box,omitempty"`
}

// viewNotice is the notice a confirmation is about: its level, the
// level's name for screen readers, and its title.
type viewNotice struct {
	Severity string `json:"severity"`
	Name     string `json:"name"`
	Text     string `json:"text"`
}

// viewBox is the change a confirmation makes: the file that changes, and
// what it adds, one line per entry.
type viewBox struct {
	FileLabel string   `json:"filelabel"`
	File      string   `json:"file"`
	AddsLabel string   `json:"addslabel"`
	Adds      []string `json:"adds"`
}

func button(cat catalog.Catalog, id, key string, params map[string]string) startButton {
	return startButton{ID: id, Text: cat.Text(key, params), Enabled: true}
}

// joinPieces joins a line's pieces with « · », leaving out the empty ones.
func joinPieces(pieces ...string) string {
	var kept []string
	for _, p := range pieces {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " · ")
}

// startWhen is a review's day in local calendar days: today, yesterday or
// n days ago.
func startWhen(cat catalog.Catalog, t, now time.Time) string {
	t, now = t.Local(), now.Local()
	day := func(x time.Time) time.Time { return time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, time.Local) }
	days := int(day(now).Sub(day(t)).Hours()/24 + 0.5)
	switch {
	case days <= 0:
		return cat.Text("start.when.today", nil)
	case days == 1:
		return cat.Text("start.when.yesterday", nil)
	}
	return cat.Text("start.when.days", map[string]string{"n": strconv.Itoa(days)})
}

// startScoreBand is «7 · Exposed»: the score and its band, as the report's
// header and the Workspace write them; "" with no score.
func startScoreBand(cat catalog.Catalog, d startData) string {
	if d.score == nil {
		return ""
	}
	return cat.Text("start.score_band", map[string]string{"score": strconv.Itoa(*d.score), "band": cat.Text("band."+d.band, nil)})
}

// startProblems is the problems in red and in amber: the same two figures
// the Workspace and the report's header give.
func startProblems(cat catalog.Catalog, t report.ProblemTally) string {
	return joinPieces(
		cat.Plural("start.problems.red", t.Red, map[string]string{"n": strconv.Itoa(t.Red)}),
		cat.Plural("start.problems.yellow", t.Yellow, map[string]string{"n": strconv.Itoa(t.Yellow)}),
	)
}

// hasProblems reports whether the latest review has a problem to see.
func hasProblems(t report.ProblemTally) bool { return t.Red+t.Yellow > 0 }

// startNote is a line the idle states add after a review was cancelled.
type startNote int

const (
	noteNone startNote = iota
	noteCancelled
)

// idleView is states 1, 2 and 3: before the first review, and with a
// review, without or with a space. note adds the line after a cancelled
// review.
func idleView(cat catalog.Catalog, d startData, now time.Time, note startNote) startView {
	v := startView{Bar: -1}
	check := button(cat, startBtnCheck, "start.check", nil)
	v.Primary = &check
	if !d.hasRun {
		v.Title = cat.Text("start.title.first", nil)
		v.Lines = []string{cat.Text("start.first.text", nil)}
		if note == noteCancelled {
			v.Lines = append(v.Lines, cat.Text("start.cancelled.first", nil))
		}
		// Before the first review there is nothing to save to a space, so
		// «Connect to my space» waits for the result; a computer already
		// connected can open its space.
		if d.space {
			v.Secondary = []startButton{button(cat, startBtnSpaceOpen, "start.space.open", nil)}
		}
		return v
	}
	v.Title = cat.Text("start.title", nil)
	last := ""
	if !d.lastRun.IsZero() {
		last = cat.Text("start.last", map[string]string{"when": startWhen(cat, d.lastRun, now)})
	}
	if d.unreadable {
		v.Lines = append(v.Lines, last, cat.Text("start.unreadable", nil))
	} else {
		// The last review, then its score, band and problems.
		v.Lines = append(v.Lines, last, joinPieces(startScoreBand(cat, d), startProblems(cat, d.tally)))
		// With a Workspace the problems are seen there: the findings
		// window is only for a computer without one.
		if !d.space && hasProblems(d.tally) {
			v.Secondary = append(v.Secondary, button(cat, startBtnFindings, "start.problems.open", nil))
		}
	}
	if note == noteCancelled {
		v.Lines = append(v.Lines, cat.Text("console.run.cancelled", nil))
	}
	v.Lines = dropEmpty(v.Lines)
	if d.space {
		v.Secondary = append(v.Secondary, button(cat, startBtnSpaceOpen, "start.space.open", nil))
	} else {
		v.Secondary = append(v.Secondary, button(cat, startBtnConnect, "start.space.connect", nil))
	}
	// «Scan my network» opens its own window, which needs the latest
	// report: only once there is one that can be read.
	if !d.unreadable {
		v.Secondary = append(v.Secondary, button(cat, startBtnNetwork, "network.window.scan", nil))
	}
	return v
}

func dropEmpty(lines []string) []string {
	out := lines[:0]
	for _, l := range lines {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// The phases of a review, as the child reports them.
const (
	phaseDetecting = "detecting"
	phasePicker    = "picker"
	phaseAgents    = "agents"
	phaseRepos     = "repos"
	phaseReport    = "report"
)

// reviewProgress is state 4 as the child has reported it so far.
type reviewProgress struct {
	phase       string
	agents      []string // display names, in the order found
	done, total int
	hasTotal    bool
	reposStart  time.Time
	lastChange  time.Time
	writing     bool // the results are being written: no cancelling now
	cancelling  bool
}

// checkingView is state 4: the bar, the agents and repositories found, the
// phase, and «Cancel».
func checkingView(cat catalog.Catalog, p reviewProgress, now time.Time) startView {
	v := startView{Title: cat.Text("start.checking", nil), Bar: 0, BarName: cat.Text("start.checking.bar", nil)}
	found := joinPieces(startAgents(cat, p.agents), startRepos(cat, p))
	switch p.phase {
	case phaseDetecting:
		v.Lines = []string{cat.Text("console.first_run.detecting", nil)}
	case phasePicker:
		v.Lines = []string{cat.Text("console.first_run.none", nil)}
	case phaseRepos:
		if p.total > 0 {
			v.Bar = p.done * 100 / p.total
		}
		second := cat.Text("console.progress.repos", map[string]string{
			"done": strconv.Itoa(p.done), "total": strconv.Itoa(p.total), "elapsed": formatElapsed(now.Sub(p.reposStart)),
		})
		if p.total > 0 && p.done < p.total && now.Sub(p.lastChange) >= startReposSlowAfter {
			second = cat.Text("console.progress.repos_slow", nil)
		}
		v.Lines = []string{found, second}
	case phaseReport:
		v.Bar = 100
		v.Lines = []string{found, cat.Text("console.progress.report", nil)}
	default: // the agents, and before the child says anything
		v.Lines = []string{found, cat.Text("console.progress.agents", nil)}
	}
	v.Lines = dropEmpty(v.Lines)
	cancel := button(cat, startBtnCancel, "start.cancel", nil)
	switch {
	case p.cancelling:
		cancel.Text, cancel.Enabled = cat.Text("start.cancelling", nil), false
	case p.writing || p.phase == phaseReport:
		cancel.Enabled = false
	}
	v.Secondary = []startButton{cancel}
	return v
}

// startAgents is up to three agents' names, and «…» after them when the
// review found more.
func startAgents(cat catalog.Catalog, names []string) string {
	if len(names) <= 3 {
		return strings.Join(names, ", ")
	}
	return cat.Text("start.checking.agents", map[string]string{"agents": strings.Join(names[:3], ", ")})
}

func startRepos(cat catalog.Catalog, p reviewProgress) string {
	if !p.hasTotal {
		return ""
	}
	if p.total == 1 {
		return cat.Text("start.checking.projects.one", nil)
	}
	return cat.Text("start.checking.projects.other", map[string]string{"n": strconv.Itoa(p.total)})
}

// startResult is what only the review that just ended knows: how many of the
// findings have a fix recipe that removes them, how many findings are gone
// since the last review, whether its results reached the Workspace, and the
// report it wrote. It is not stored: a window opened later does not show it.
type startResult struct {
	Fixable int `json:"fixable"`
	Fixed   int `json:"fixed"`
	// Sent: the results reached the Workspace; Rejected: the Workspace
	// refused them. Neither, with a Workspace, is still pending.
	Sent     bool   `json:"sent,omitempty"`
	Rejected bool   `json:"rejected,omitempty"`
	Report   string `json:"report,omitempty"`
}

// resultView is state 5: the score and its band as the title, the problems
// under it, then the findings fixed since the previous review and the ones a
// fix removes. With a Workspace that has the results, «Open my Workspace»
// is the button and the report a secondary one; when the results did not
// reach it, the report is the button and the line says why. Without a
// Workspace, the report is the button. The report is never opened on its
// own. prev is when the previous review ran (zero for the first one).
func resultView(cat catalog.Catalog, d startData, r startResult, prev, now time.Time) startView {
	v := startView{Bar: -1, Title: startScoreBand(cat, d)}
	if v.Title == "" {
		v.Title = cat.Text("start.title", nil)
		if d.reason != "" {
			v.Lines = append(v.Lines, cat.Text("html.index.unavailable", map[string]string{"reason": cat.Text("html.index.reason."+d.reason, nil)}))
		}
	}
	v.Lines = append(v.Lines, startProblems(cat, d.tally))
	fixed := ""
	if r.Fixed > 0 && !prev.IsZero() {
		when := startWhen(cat, prev, now)
		if r.Fixed == 1 {
			fixed = cat.Text("start.fixed.one", map[string]string{"when": when})
		} else {
			fixed = cat.Text("start.fixed.other", map[string]string{"n": strconv.Itoa(r.Fixed), "when": when})
		}
	}
	fixable := ""
	switch {
	case r.Fixable == 1:
		fixable = cat.Text("guard.map.count.one", nil)
	case r.Fixable > 1:
		fixable = cat.Text("guard.map.count", map[string]string{"n": strconv.Itoa(r.Fixable)})
	}
	v.Lines = append(v.Lines, joinPieces(fixed, fixable))
	report := button(cat, startBtnReport, "start.report", nil)
	switch {
	case d.space && r.Sent:
		open := button(cat, startBtnSpaceOpen, "start.space.open", nil)
		v.Primary = &open
		if r.Report != "" {
			v.Secondary = []startButton{report}
		}
	case d.space:
		key := "report.space_pending"
		if r.Rejected {
			key = "report.space_rejected"
		}
		v.Lines = append(v.Lines, cat.Text(key, nil))
		if r.Report != "" {
			v.Primary = &report
		}
		v.Secondary = []startButton{button(cat, startBtnSpaceOpen, "start.space.open", nil)}
	default:
		if r.Report != "" {
			v.Primary = &report
		}
		if hasProblems(d.tally) {
			v.Secondary = append(v.Secondary, button(cat, startBtnFindings, "start.problems.open", nil))
		}
		v.Secondary = append(v.Secondary, button(cat, startBtnConnect, "connect.yes", nil))
	}
	v.Lines = dropEmpty(v.Lines)
	return v
}

// failedView is a review that could not finish.
func failedView(cat catalog.Catalog) startView {
	check := button(cat, startBtnCheck, "start.check", nil)
	return startView{
		Bar: -1, Title: cat.Text("start.failed", nil), Lines: []string{cat.Text("start.failed.text", nil)},
		Primary: &check, Secondary: []startButton{button(cat, startBtnClose, "network.window.close", nil)},
	}
}

// startUI is the window itself: it draws a view, hides and shows itself,
// comes to the front, and reports the buttons pressed («press <id>») and
// its closing («closed»). Its events channel is closed when the window is
// gone.
type startUI interface {
	render(v startView)
	hide()
	show()
	front()
	events() <-chan string
	close()
}

// startChild is a child process running a review, the findings window or
// the connect window. lines delivers what it reports and is closed when it
// ends; cancel asks it to stop as Ctrl+C would; wait is its exit code.
type startChild interface {
	lines() <-chan string
	cancel()
	wait() int
}

// The child's actions.
const (
	childReview   = "review"
	childFindings = "findings"
	childConnect  = "connect"
	childNetwork  = "network"
)

// startHost runs the start window. Everything it touches from outside is a
// field, so the tests run it with a fake window and fake children.
type startHost struct {
	cat       catalog.Catalog
	load      func() startData
	ui        startUI
	spawn     func(action string) (startChild, error)
	openSpace func()
	// openReport opens the report the last review wrote, in the browser.
	openReport func(path string)
	// report is that report's path, once a review in this window wrote it.
	report   string
	now      func() time.Time
	frontReq <-chan struct{} // another opening asks to bring the window forward
	tick     func() (<-chan time.Time, func())
	// reviewNow starts a review as soon as the window shows: «Check it
	// now» in the confirmation window.
	reviewNow bool
}

// run shows the window until the person closes it. It returns the exit code.
func (h *startHost) run() int {
	d := h.load()
	h.ui.render(idleView(h.cat, d, h.now(), noteNone))
	if h.reviewNow {
		var closed bool
		if d, closed = h.review(d); closed {
			return 0
		}
	}
	for {
		select {
		case <-h.frontReq:
			h.ui.front()
		case ev, ok := <-h.ui.events():
			if !ok || ev == "closed" {
				return 0
			}
			switch strings.TrimPrefix(ev, "press ") {
			case startBtnCheck:
				var closed bool
				if d, closed = h.review(d); closed {
					return 0
				}
			case startBtnFindings:
				d = h.aside(childFindings)
			case startBtnConnect:
				d = h.aside(childConnect)
			case startBtnNetwork:
				d = h.aside(childNetwork)
			case startBtnReport:
				if h.report != "" {
					h.openReport(h.report)
				}
			case startBtnSpaceOpen:
				h.openSpace()
			case startBtnClose:
				h.ui.close()
				return 0
			}
		}
	}
}

// aside runs the findings or the connect window in a child, with the start
// window hidden, and shows it again with its data read anew.
func (h *startHost) aside(action string) startData {
	h.ui.hide()
	if c, err := h.spawn(action); err != nil {
		slog.Info("start window: could not open", "action", action, "err", err)
	} else {
		for range c.lines() {
		}
		c.wait()
	}
	d := h.load()
	h.ui.render(idleView(h.cat, d, h.now(), noteNone))
	h.ui.show()
	return d
}

// review runs a review in a child and shows its progress, then its result.
// It reports closed when the person closed the window meanwhile (which
// cancels the review, as «Cancel» does).
func (h *startHost) review(before startData) (startData, bool) {
	c, err := h.spawn(childReview)
	if err != nil {
		slog.Info("start window: the review did not start", "err", err)
		h.ui.render(failedView(h.cat))
		return before, false
	}
	p := reviewProgress{}
	h.ui.render(checkingView(h.cat, p, h.now()))
	ticks, stop := h.tick()
	defer stop()
	var result *startResult
	cancelled := false
	lines := c.lines()
	for lines != nil {
		select {
		case <-h.frontReq:
			h.ui.front()
		case <-ticks:
			if p.phase == phaseRepos && !p.cancelling {
				h.ui.render(checkingView(h.cat, p, h.now()))
			}
		case ev, ok := <-h.ui.events():
			switch {
			case !ok || ev == "closed":
				// Closing while it reviews is «Cancel»: the child stops, or
				// ends the writes it began, and the program ends with it.
				c.cancel()
				for range lines {
				}
				c.wait()
				return before, true
			case strings.TrimPrefix(ev, "press ") == startBtnCancel && !p.writing && p.phase != phaseReport:
				p.cancelling, cancelled = true, true
				h.ui.render(checkingView(h.cat, p, h.now()))
				c.cancel()
			}
		case line, ok := <-lines:
			if !ok {
				lines = nil
				break
			}
			if r, isResult := p.apply(line, h.now()); isResult {
				result = r
			}
			if !p.cancelling {
				h.ui.render(checkingView(h.cat, p, h.now()))
			}
		}
	}
	code := c.wait()
	d := h.load()
	switch {
	case code == exitCancelled || (cancelled && result == nil):
		h.ui.render(idleView(h.cat, d, h.now(), noteCancelled))
	case code == 0 && result != nil:
		h.report = result.Report
		h.ui.render(resultView(h.cat, d, *result, before.lastRun, h.now()))
		h.ui.front()
	case code == 0:
		h.ui.render(idleView(h.cat, d, h.now(), noteNone))
	default:
		h.ui.render(failedView(h.cat))
		h.ui.front()
	}
	return d, false
}

// apply reads one line of the child's: a phase, the agents found, the start
// of the writes, or the result.
func (p *reviewProgress) apply(line string, now time.Time) (*startResult, bool) {
	kind, rest, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
	switch kind {
	case "phase":
		f := strings.Fields(rest)
		if len(f) == 0 {
			return nil, false
		}
		if f[0] == phaseRepos && len(f) == 3 {
			done, e1 := strconv.Atoi(f[1])
			total, e2 := strconv.Atoi(f[2])
			if e1 != nil || e2 != nil {
				return nil, false
			}
			if p.phase != phaseRepos {
				p.reposStart, p.lastChange = now, now
			}
			if done != p.done {
				p.lastChange = now
			}
			p.done, p.total, p.hasTotal = done, total, true
		}
		switch f[0] {
		case phaseDetecting, phasePicker, phaseAgents, phaseRepos, phaseReport:
			p.phase = f[0]
		}
	case "writing":
		p.writing = true
	case "agents":
		var names []string
		if raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rest)); err == nil && json.Unmarshal(raw, &names) == nil {
			p.agents = names
		}
	case "result":
		var r startResult
		if raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rest)); err == nil && json.Unmarshal(raw, &r) == nil {
			return &r, true
		}
	}
	return nil, false
}

// encodeLine is a line's JSON in base64, so no code page touches its text.
func encodeLine(v any) string {
	b, _ := json.Marshal(v)
	return base64.StdEncoding.EncodeToString(b)
}

// startEvents is the child's side of its lines to the start window. A nil
// *startEvents (any process but a start window's child) does nothing.
type startEvents struct {
	mu sync.Mutex
	w  *bufio.Writer
}

// startSink is the child's lines, set only in a start window's child.
var startSink *startEvents

func newStartEvents(w io.Writer) *startEvents { return &startEvents{w: bufio.NewWriter(w)} }

func (e *startEvents) send(line string) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	_, _ = e.w.WriteString(line + "\n")
	_ = e.w.Flush()
}

func (e *startEvents) phase(name string) { e.send("phase " + name) }

func (e *startEvents) repos(done, total int) {
	e.send("phase " + phaseRepos + " " + strconv.Itoa(done) + " " + strconv.Itoa(total))
}

func (e *startEvents) writing() { e.send("writing") }

func (e *startEvents) agents(names []string) { e.send("agents " + encodeLine(names)) }

func (e *startEvents) result(r startResult) { e.send("result " + encodeLine(r)) }

// progressPhase is the start window's phase for one of the console's
// progress lines.
func progressPhase(key string) string {
	switch key {
	case "console.progress.agents":
		return phaseAgents
	case "console.progress.report":
		return phaseReport
	}
	return ""
}
