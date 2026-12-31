package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
)

func startCat(t *testing.T, lang string) catalog.Catalog {
	t.Helper()
	cat, err := catalog.Load(lang)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func intp(n int) *int { return &n }

// The start window's texts are the catalog's, for each state of the window.
func TestStartWindowViews(t *testing.T) {
	cat := startCat(t, "es")
	now := time.Date(2026, 12, 30, 18, 0, 0, 0, time.Local)
	ids := func(v startView) []string {
		var out []string
		if v.Primary != nil {
			out = append(out, "P:"+v.Primary.ID)
		}
		for _, b := range v.Secondary {
			out = append(out, b.ID)
		}
		return out
	}
	cases := []struct {
		name  string
		view  startView
		title string
		lines []string
		btns  []string
	}{
		{
			"1 first time", idleView(cat, startData{}, now, noteNone),
			"Aún no has revisado este ordenador",
			[]string{"Mira qué pueden tocar tus agentes de IA. Esta revisión no envía nada."},
			[]string{"P:check"},
		},
		{
			"1 connected, never reviewed", idleView(cat, startData{space: true}, now, noteNone),
			"Aún no has revisado este ordenador",
			[]string{"Mira qué pueden tocar tus agentes de IA. Esta revisión no envía nada."},
			[]string{"P:check", "space-open"},
		},
		{
			"1 after cancelling the first", idleView(cat, startData{}, now, noteCancelled),
			"Aún no has revisado este ordenador",
			[]string{"Mira qué pueden tocar tus agentes de IA. Esta revisión no envía nada.", "Revisión cancelada."},
			[]string{"P:check"},
		},
		{
			"2 without a space", idleView(cat, startData{hasRun: true, lastRun: now.Add(-24 * time.Hour), reds: 3, score: intp(72), band: "open_gaps", tally: report.ProblemTally{Red: 3, Yellow: 2}}, now, noteNone),
			"Este ordenador",
			[]string{"Última revisión: ayer", "72 · Huecos abiertos · 3 problemas en rojo · 2 en ámbar"},
			[]string{"P:check", "findings", "connect", "network"},
		},
		{
			"3 with a space", idleView(cat, startData{hasRun: true, lastRun: now.Add(-3 * 24 * time.Hour), reds: 1073, score: intp(7), band: "exposed", tally: report.ProblemTally{Red: 22, Yellow: 20}, space: true}, now, noteNone),
			"Este ordenador",
			[]string{"Última revisión: hace 3 días", "7 · Expuesto · 22 problemas en rojo · 20 en ámbar"},
			[]string{"P:check", "space-open", "network"},
		},
		{
			"2 without a score, no problems", idleView(cat, startData{hasRun: true, lastRun: now, reds: 0}, now, noteNone),
			"Este ordenador",
			[]string{"Última revisión: hoy", "0 problemas en rojo · 0 en ámbar"},
			[]string{"P:check", "connect", "network"},
		},
		{
			"2 after cancelling", idleView(cat, startData{hasRun: true, lastRun: now, reds: 2, score: intp(60), band: "open_gaps", tally: report.ProblemTally{Red: 1, Yellow: 0}}, now, noteCancelled),
			"Este ordenador",
			[]string{"Última revisión: hoy", "60 · Huecos abiertos · 1 problema en rojo · 0 en ámbar", "Revisión cancelada. El informe anterior no ha cambiado."},
			[]string{"P:check", "findings", "connect", "network"},
		},
		{
			"2 unreadable", idleView(cat, startData{hasRun: true, lastRun: now, unreadable: true, tally: report.ProblemTally{Red: 4, Yellow: 0}}, now, noteNone),
			"Este ordenador",
			[]string{"Última revisión: hoy", "No se puede leer el último resultado."},
			[]string{"P:check", "connect"},
		},
		{"failed", failedView(cat), "La revisión no ha podido terminar", []string{"Puedes volver a intentarlo."}, []string{"P:check", "close"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.view.Title != c.title || !reflect.DeepEqual(c.view.Lines, c.lines) || !reflect.DeepEqual(ids(c.view), c.btns) || c.view.Bar != -1 {
				t.Errorf("got %q %q %v bar %d, want %q %q %v", c.view.Title, c.view.Lines, ids(c.view), c.view.Bar, c.title, c.lines, c.btns)
			}
			for _, b := range append(c.view.Secondary, derefButton(c.view.Primary)...) {
				if b.Text == "" || !b.Enabled {
					t.Errorf("button %s: text %q enabled %v", b.ID, b.Text, b.Enabled)
				}
			}
		})
	}
	// The button texts.
	v := idleView(cat, startData{hasRun: true, lastRun: now, reds: 3, tally: report.ProblemTally{Red: 3, Yellow: 0}}, now, noteNone)
	if got := []string{v.Primary.Text, v.Secondary[0].Text, v.Secondary[1].Text, v.Secondary[2].Text}; !reflect.DeepEqual(got, []string{"Revisar ahora", "Ver los problemas", "Conectar a mi Workspace", "Escanear mi red"}) {
		t.Errorf("buttons %q", got)
	}
	if got := idleView(cat, startData{hasRun: true, lastRun: now, space: true}, now, noteNone).Secondary[0].Text; got != "Abrir mi Workspace" {
		t.Errorf("open my Workspace: %q", got)
	}
}

func derefButton(b *startButton) []startButton {
	if b == nil {
		return nil
	}
	return []startButton{*b}
}

// State 4: the bar, the agents and repositories found, the phase, and
// «Cancel», disabled while the results are written.
func TestStartWindowChecking(t *testing.T) {
	cat := startCat(t, "es")
	now := time.Date(2026, 12, 30, 18, 0, 0, 0, time.UTC)
	p := reviewProgress{}
	v := checkingView(cat, p, now)
	if v.Title != "Revisando tus agentes…" || v.Bar != 0 || v.BarName != "Progreso de la revisión" ||
		!reflect.DeepEqual(v.Lines, []string{cat.Text("console.progress.agents", nil)}) {
		t.Errorf("before anything: %+v", v)
	}
	if len(v.Secondary) != 1 || v.Secondary[0].Text != "Cancelar" || !v.Secondary[0].Enabled || v.Primary != nil {
		t.Errorf("cancel: %+v", v.Secondary)
	}
	p.apply("phase detecting", now)
	if v := checkingView(cat, p, now); !reflect.DeepEqual(v.Lines, []string{cat.Text("console.first_run.detecting", nil)}) {
		t.Errorf("detecting: %q", v.Lines)
	}
	p.apply("agents "+encodeLine([]string{"Claude Code", "Cursor", "Codex", "Gemini CLI"}), now)
	p.apply("phase repos 1 4", now)
	v = checkingView(cat, p, now.Add(10*time.Second))
	want := []string{"Claude Code, Cursor, Codex… · 4 repositorios", cat.Text("console.progress.repos", map[string]string{"done": "1", "total": "4", "elapsed": "0:10"})}
	if v.Bar != 25 || !reflect.DeepEqual(v.Lines, want) {
		t.Errorf("repos: bar %d %q, want %q", v.Bar, v.Lines, want)
	}
	// One repository takes long: the slow note, until the count moves.
	if v := checkingView(cat, p, now.Add(startReposSlowAfter)); v.Lines[1] != cat.Text("console.progress.repos_slow", nil) {
		t.Errorf("slow: %q", v.Lines)
	}
	p.apply("phase repos 2 4", now.Add(20*time.Second))
	if v := checkingView(cat, p, now.Add(21*time.Second)); v.Lines[1] == cat.Text("console.progress.repos_slow", nil) {
		t.Errorf("the slow note stays after the count moved")
	}
	p.agents = []string{"Claude Code"}
	p.apply("phase repos 1 1", now)
	if v := checkingView(cat, p, now); v.Lines[0] != "Claude Code · 1 repositorio" {
		t.Errorf("one: %q", v.Lines[0])
	}
	p.apply("writing", now)
	if v := checkingView(cat, p, now); v.Secondary[0].Enabled {
		t.Error("Cancel enabled while the results are written")
	}
	p.apply("phase report", now)
	if v := checkingView(cat, p, now); v.Bar != 100 || v.Lines[1] != cat.Text("console.progress.report", nil) || v.Secondary[0].Enabled {
		t.Errorf("report: %+v", v)
	}
	p.cancelling = true
	if v := checkingView(cat, p, now); v.Secondary[0].Text != "Cancelando…" || v.Secondary[0].Enabled {
		t.Errorf("cancelling: %+v", v.Secondary[0])
	}
}

// State 5: the score and its band, the problems, what was fixed since the
// last review and what a fix removes, and the buttons: with a Workspace
// that has the results, «Open my Workspace» and the report; when they did
// not reach it, the report and why; without one, the report, the problems
// and «Save to my Workspace». The report is never opened on its own.
func TestStartWindowResult(t *testing.T) {
	cat := startCat(t, "es")
	now := time.Date(2026, 12, 30, 18, 0, 0, 0, time.Local)
	prev := now.Add(-24 * time.Hour)
	ids := func(v startView) []string {
		var out []string
		if v.Primary != nil {
			out = append(out, "P:"+v.Primary.ID)
		}
		for _, b := range v.Secondary {
			out = append(out, b.ID)
		}
		return out
	}
	d := startData{hasRun: true, reds: 2, score: intp(7), band: "exposed", tally: report.ProblemTally{Red: 22, Yellow: 20}}
	v := resultView(cat, d, startResult{Fixable: 3, Fixed: 4, Report: "/r/report.html"}, prev, now)
	if v.Title != "7 · Expuesto" || !reflect.DeepEqual(v.Lines, []string{"22 problemas en rojo · 20 en ámbar", "4 arreglados desde ayer · 3 arreglables"}) {
		t.Errorf("5: %q %q", v.Title, v.Lines)
	}
	if got := ids(v); !reflect.DeepEqual(got, []string{"P:report", "findings", "connect"}) || v.Primary.Text != "Abrir el informe" || v.Secondary[0].Text != "Ver los problemas" || v.Secondary[1].Text != cat.Text("connect.yes", nil) {
		t.Errorf("5 without a Workspace: %v %+v", got, v)
	}
	d.space = true
	v = resultView(cat, d, startResult{Fixed: 1, Fixable: 1, Sent: true, Report: "/r/report.html"}, prev, now)
	if got := ids(v); !reflect.DeepEqual(got, []string{"P:space-open", "report"}) || v.Lines[1] != "1 arreglado desde ayer · 1 arreglable" {
		t.Errorf("5 with a Workspace: %v %+v", got, v)
	}
	for _, c := range []struct {
		r    startResult
		line string
	}{
		{startResult{Rejected: true, Report: "/r/report.html"}, cat.Text("report.space_rejected", nil)},
		{startResult{Report: "/r/report.html"}, cat.Text("report.space_pending", nil)},
	} {
		v = resultView(cat, d, c.r, prev, now)
		if got := ids(v); !reflect.DeepEqual(got, []string{"P:report", "space-open"}) || v.Lines[len(v.Lines)-1] != c.line {
			t.Errorf("5, not sent: %v %q", got, v.Lines)
		}
	}
	// The first review: nothing fixed «since» anything.
	if v := resultView(cat, d, startResult{Fixed: 2, Sent: true}, time.Time{}, now); len(v.Lines) != 1 {
		t.Errorf("first review: %q", v.Lines)
	}
	// No score: its reason.
	d = startData{hasRun: true, reds: 2, reason: "coverage", tally: report.ProblemTally{Red: 1}}
	v = resultView(cat, d, startResult{Fixable: 2}, prev, now)
	if v.Title != "Este ordenador" || len(v.Lines) != 3 || !strings.Contains(v.Lines[0], cat.Text("html.index.reason.coverage", nil)) {
		t.Errorf("no score: %q %q", v.Title, v.Lines)
	}
	// No problems: no «See the problems».
	d = startData{hasRun: true, reds: 0, score: intp(100), band: "contained"}
	v = resultView(cat, d, startResult{Report: "/r/report.html"}, prev, now)
	if got := ids(v); !reflect.DeepEqual(got, []string{"P:report", "connect"}) {
		t.Errorf("no problems: %v", got)
	}
}

// startWhen counts local calendar days, not 24-hour periods.
func TestStartWhen(t *testing.T) {
	cat := startCat(t, "en")
	now := time.Date(2026, 12, 30, 0, 30, 0, 0, time.Local)
	for _, c := range []struct {
		t    time.Time
		want string
	}{
		{now.Add(-10 * time.Minute), "today"},
		{now.Add(-time.Hour), "yesterday"},
		{now.Add(-25 * time.Hour), "2 days ago"},
		{now.Add(-128 * 24 * time.Hour), "128 days ago"},
		{now.Add(time.Hour), "today"},
	} {
		if got := startWhen(cat, c.t, now); got != c.want {
			t.Errorf("%v: %q, want %q", c.t, got, c.want)
		}
	}
}

// fakeUI is the window: it records what was drawn, and the test presses.
type fakeUI struct {
	mu    sync.Mutex
	views []startView
	calls []string
	ev    chan string
	drawn chan startView
}

func newFakeUI() *fakeUI {
	return &fakeUI{ev: make(chan string, 16), drawn: make(chan startView, 64)}
}

func (u *fakeUI) render(v startView) {
	u.mu.Lock()
	u.views = append(u.views, v)
	u.calls = append(u.calls, "render")
	u.mu.Unlock()
	u.drawn <- v
}
func (u *fakeUI) note(s string)         { u.mu.Lock(); u.calls = append(u.calls, s); u.mu.Unlock() }
func (u *fakeUI) hide()                 { u.note("hide") }
func (u *fakeUI) show()                 { u.note("show") }
func (u *fakeUI) front()                { u.note("front") }
func (u *fakeUI) events() <-chan string { return u.ev }
func (u *fakeUI) close()                { u.note("close") }

func (u *fakeUI) has(s string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, c := range u.calls {
		if c == s {
			return true
		}
	}
	return false
}

// waitCall waits until the host has called the window with s.
func (u *fakeUI) waitCall(t *testing.T, s string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !u.has(s) {
		if time.Now().After(deadline) {
			t.Fatalf("the window was never called with %q", s)
		}
		time.Sleep(time.Millisecond)
	}
}

// waitView waits for a view drawn that matches.
func (u *fakeUI) waitView(t *testing.T, match func(startView) bool) startView {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case v := <-u.drawn:
			if match(v) {
				return v
			}
		case <-timeout:
			t.Fatal("the view never came")
		}
	}
}

// fakeChild is a child the test drives.
type fakeChild struct {
	out       chan string
	cancelled chan struct{}
	once      sync.Once
	code      int
	done      chan struct{}
}

func newFakeChild() *fakeChild {
	return &fakeChild{out: make(chan string, 16), cancelled: make(chan struct{}), done: make(chan struct{})}
}
func (c *fakeChild) lines() <-chan string { return c.out }
func (c *fakeChild) cancel()              { c.once.Do(func() { close(c.cancelled) }) }
func (c *fakeChild) finish(code int)      { c.code = code; close(c.out); close(c.done) }
func (c *fakeChild) wait() int            { <-c.done; return c.code }

type spawnLog struct {
	mu      sync.Mutex
	actions []string
	child   chan *fakeChild
}

func (s *spawnLog) spawn(action string) (startChild, error) {
	s.mu.Lock()
	s.actions = append(s.actions, action)
	s.mu.Unlock()
	c := newFakeChild()
	s.child <- c
	return c, nil
}

func (s *spawnLog) count() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.actions) }

func testHost(t *testing.T, d startData) (*startHost, *fakeUI, *spawnLog, chan struct{}, *int) {
	t.Helper()
	ui := newFakeUI()
	sp := &spawnLog{child: make(chan *fakeChild, 4)}
	front := make(chan struct{}, 1)
	opened := 0
	h := &startHost{
		cat: startCat(t, "es"), load: func() startData { return d }, ui: ui, spawn: sp.spawn,
		openSpace: func() { opened++ }, now: time.Now, frontReq: front,
		openReport: func(string) {},
		tick:       func() (<-chan time.Time, func()) { return make(chan time.Time), func() {} },
	}
	return h, ui, sp, front, &opened
}

func runHost(h *startHost) chan int {
	done := make(chan int, 1)
	go func() { done <- h.run() }()
	return done
}

func waitCode(t *testing.T, done chan int) int {
	t.Helper()
	select {
	case c := <-done:
		return c
	case <-time.After(5 * time.Second):
		t.Fatal("the window did not end")
		return -1
	}
}

// Opening the start window and closing it starts no review: only «Review
// now» does.
func TestStartWindowNoReviewWithoutPress(t *testing.T) {
	for _, d := range []startData{{}, {hasRun: true, lastRun: time.Now(), tally: report.ProblemTally{Red: 2}}, {hasRun: true, space: true}} {
		h, ui, sp, front, opened := testHost(t, d)
		done := runHost(h)
		ui.waitView(t, func(startView) bool { return true })
		front <- struct{}{} // another opening only brings it forward
		// The window waits for a second opening and for its own events at
		// once, and takes whichever is ready first: the press is sent once the
		// window has come to the front, or it could close before it does.
		ui.waitCall(t, "front")
		ui.ev <- "press " + startBtnSpaceOpen
		ui.ev <- "closed"
		if code := waitCode(t, done); code != 0 {
			t.Errorf("exit %d", code)
		}
		if sp.count() != 0 {
			t.Errorf("a child ran without «Review now»: %v", sp.actions)
		}
		if !ui.has("front") || *opened != 1 {
			t.Errorf("front %v, space opened %d", ui.has("front"), *opened)
		}
	}
	// The window ending (its process gone) is closing it too.
	h, ui, sp, _, _ := testHost(t, startData{})
	done := runHost(h)
	ui.waitView(t, func(startView) bool { return true })
	close(ui.ev)
	if waitCode(t, done) != 0 || sp.count() != 0 {
		t.Error("a window that ended started something")
	}
}

// «Review now» runs the review in a child, shows its progress, and then
// its result, in front.
func TestStartWindowReview(t *testing.T) {
	prev := time.Now().Add(-48 * time.Hour)
	h, ui, sp, _, _ := testHost(t, startData{hasRun: true, lastRun: prev, reds: 2, score: intp(70), band: "open_gaps", tally: report.ProblemTally{Red: 2, Yellow: 1}})
	reports := make(chan string, 2)
	h.openReport = func(p string) { reports <- p }
	done := runHost(h)
	ui.waitView(t, func(startView) bool { return true })
	ui.ev <- "press " + startBtnCheck
	c := <-sp.child
	ui.waitView(t, func(v startView) bool { return v.Bar == 0 && v.Title == "Revisando tus agentes…" })
	c.out <- "phase agents"
	c.out <- "agents " + encodeLine([]string{"Claude Code"})
	c.out <- "phase repos 2 4"
	ui.waitView(t, func(v startView) bool { return v.Bar == 50 })
	c.out <- "writing"
	ui.waitView(t, func(v startView) bool { return len(v.Secondary) == 1 && !v.Secondary[0].Enabled })
	c.out <- "phase report"
	c.out <- "result " + encodeLine(startResult{Fixable: 1, Fixed: 2, Report: "/r/report.html"})
	c.finish(0)
	v := ui.waitView(t, func(v startView) bool { return v.Primary != nil && v.Primary.ID == startBtnReport })
	if v.Title != "70 · Huecos abiertos" || v.Lines[1] != "2 arreglados desde hace 2 días · 1 arreglable" {
		t.Errorf("result: %q %q", v.Title, v.Lines)
	}
	// The report opens only when the person presses its button.
	select {
	case p := <-reports:
		t.Errorf("the report opened on its own: %s", p)
	default:
	}
	ui.ev <- "press " + startBtnReport
	select {
	case p := <-reports:
		if p != "/r/report.html" {
			t.Errorf("opened %s", p)
		}
	case <-time.After(5 * time.Second):
		t.Error("«Open the report» did not open it")
	}
	if !ui.has("front") {
		t.Error("the result did not come to the front")
	}
	if sp.actions[0] != childReview {
		t.Errorf("spawned %v", sp.actions)
	}
	ui.ev <- "closed"
	if waitCode(t, done) != 0 {
		t.Error("exit")
	}
}

// «Cancel» stops the review, and the window goes back to how it was, saying
// the previous report did not change.
func TestStartWindowCancel(t *testing.T) {
	h, ui, sp, _, _ := testHost(t, startData{hasRun: true, lastRun: time.Now(), reds: 1, tally: report.ProblemTally{Red: 1}})
	done := runHost(h)
	ui.waitView(t, func(startView) bool { return true })
	ui.ev <- "press " + startBtnCheck
	c := <-sp.child
	c.out <- "phase repos 0 3"
	ui.waitView(t, func(v startView) bool { return v.Bar == 0 && len(v.Lines) == 2 })
	ui.ev <- "press " + startBtnCancel
	ui.waitView(t, func(v startView) bool { return v.Secondary[0].Text == "Cancelando…" && !v.Secondary[0].Enabled })
	select {
	case <-c.cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the child was not cancelled")
	}
	c.finish(exitCancelled)
	v := ui.waitView(t, func(v startView) bool { return v.Primary != nil && v.Primary.ID == startBtnCheck })
	if v.Lines[len(v.Lines)-1] != "Revisión cancelada. El informe anterior no ha cambiado." {
		t.Errorf("after cancelling: %q", v.Lines)
	}
	ui.ev <- "closed"
	waitCode(t, done)
}

// «Cancel» does nothing once the results are being written.
func TestStartWindowNoCancelWhileWriting(t *testing.T) {
	h, ui, sp, _, _ := testHost(t, startData{})
	done := runHost(h)
	ui.waitView(t, func(startView) bool { return true })
	ui.ev <- "press " + startBtnCheck
	c := <-sp.child
	c.out <- "writing"
	ui.waitView(t, func(v startView) bool { return !v.Secondary[0].Enabled })
	ui.ev <- "press " + startBtnCancel
	c.out <- "phase report"
	ui.waitView(t, func(v startView) bool { return v.Bar == 100 })
	select {
	case <-c.cancelled:
		t.Error("cancelled while writing")
	default:
	}
	c.out <- "result " + encodeLine(startResult{})
	c.finish(0)
	ui.waitView(t, func(v startView) bool { return v.Bar == -1 })
	ui.ev <- "closed"
	waitCode(t, done)
}

// Closing the window while it reviews is «Cancel», and the program ends.
func TestStartWindowCloseWhileReviewing(t *testing.T) {
	h, ui, sp, _, _ := testHost(t, startData{})
	done := runHost(h)
	ui.waitView(t, func(startView) bool { return true })
	ui.ev <- "press " + startBtnCheck
	c := <-sp.child
	ui.waitView(t, func(v startView) bool { return v.Bar == 0 })
	ui.ev <- "closed"
	<-c.cancelled
	c.finish(exitCancelled)
	if waitCode(t, done) != 0 {
		t.Error("exit")
	}
}

// A review that fails says so, and offers to try again.
func TestStartWindowFailed(t *testing.T) {
	h, ui, sp, _, _ := testHost(t, startData{})
	done := runHost(h)
	ui.waitView(t, func(startView) bool { return true })
	ui.ev <- "press " + startBtnCheck
	c := <-sp.child
	c.finish(exitRunFailed)
	ui.waitView(t, func(v startView) bool { return v.Title == "La revisión no ha podido terminar" })
	ui.ev <- "press " + startBtnClose
	if waitCode(t, done) != 0 || !ui.has("close") {
		t.Error("close")
	}
	// A child that cannot start is a review that could not finish.
	h, ui, _, _, _ = testHost(t, startData{})
	h.spawn = func(string) (startChild, error) { return nil, errors.New("no") }
	done = runHost(h)
	ui.waitView(t, func(startView) bool { return true })
	ui.ev <- "press " + startBtnCheck
	ui.waitView(t, func(v startView) bool { return v.Title == "La revisión no ha podido terminar" })
	ui.ev <- "closed"
	waitCode(t, done)
}

// «See findings» and «Connect» hide the start window while their window is
// open, and show it again with its data read anew.
func TestStartWindowAside(t *testing.T) {
	for _, btn := range []string{startBtnFindings, startBtnConnect, startBtnNetwork} {
		h, ui, sp, _, _ := testHost(t, startData{hasRun: true, tally: report.ProblemTally{Red: 1}})
		loads := 0
		load := h.load
		h.load = func() startData { loads++; return load() }
		done := runHost(h)
		ui.waitView(t, func(startView) bool { return true })
		ui.ev <- "press " + btn
		c := <-sp.child
		c.finish(0)
		ui.waitView(t, func(startView) bool { return true })
		ui.ev <- "closed"
		waitCode(t, done)
		want := map[string]string{startBtnFindings: childFindings, startBtnConnect: childConnect, startBtnNetwork: childNetwork}[btn]
		if !reflect.DeepEqual(sp.actions, []string{want}) || !ui.has("hide") || !ui.has("show") || loads != 2 {
			t.Errorf("%s: spawned %v, calls %v, loads %d", btn, sp.actions, ui.calls, loads)
		}
	}
}

// Only the bare rosmarops://run link, or no arguments, opens the start
// window; rosmarops://run with anything after it does not.
func TestStartWindowLaunch(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"rosmarops://run"}, true},
		{[]string{"rosmarops://run/"}, false},
		{[]string{"rosmarops://run?x=1"}, false},
		{[]string{"rosmarops://run/0123456789abcdef"}, false},
		{[]string{"rosmarops://run", "run"}, false},
		{[]string{"run"}, false},
		{[]string{"rosmarops://fix/abc"}, false},
	} {
		if got := startWindowLaunch(c.args); got != c.want {
			t.Errorf("%q: %v", c.args, got)
		}
	}
	for _, c := range []struct {
		args   []string
		action string
		ok     bool
	}{
		{[]string{"start-child", "review"}, "review", true},
		{[]string{"start-child", "findings"}, "findings", true},
		{[]string{"start-child", "connect"}, "connect", true},
		{[]string{"start-child", "fix"}, "", false},
		{[]string{"start-child"}, "", false},
		{[]string{"start-child", "review", "x"}, "", false},
	} {
		if a, ok := startChildArgs(c.args); a != c.action || ok != c.ok {
			t.Errorf("%q: %q %v", c.args, a, ok)
		}
	}
}

// The question console shows nothing unless a question is read, and then
// shows what was written for it.
func TestQuestionConsole(t *testing.T) {
	opened, freed := 0, 0
	var shown strings.Builder
	q := &questionConsole{
		open: func() (io.ReadWriteCloser, io.ReadWriteCloser, bool) {
			opened++
			return nopRWC{strings.NewReader("s\n"), nil}, nopRWC{nil, &shown}, true
		},
		free: func() { freed++ },
	}
	_, _ = io.WriteString(q, "an info line\n")
	q.release()
	if opened != 0 || freed != 0 || shown.Len() != 0 {
		t.Errorf("a line with no question opened a console: %d %d %q", opened, freed, shown.String())
	}
	_, _ = io.WriteString(q, "RosmarOps changed. Accept? ")
	buf := make([]byte, 8)
	n, _ := q.Read(buf)
	if opened != 1 || string(buf[:n]) != "s\n" || shown.String() != "RosmarOps changed. Accept? " {
		t.Errorf("opened %d read %q shown %q", opened, buf[:n], shown.String())
	}
	q.release()
	if freed != 1 {
		t.Errorf("freed %d", freed)
	}
	// Without a console a question reads nothing.
	none := &questionConsole{open: func() (io.ReadWriteCloser, io.ReadWriteCloser, bool) { return nil, nil, false }, free: func() {}}
	if _, err := none.Read(buf); err != io.EOF {
		t.Errorf("no console: %v", err)
	}
}

type nopRWC struct {
	r io.Reader
	w io.Writer
}

func (n nopRWC) Read(p []byte) (int, error)  { return n.r.Read(p) }
func (n nopRWC) Write(p []byte) (int, error) { return n.w.Write(p) }
func (n nopRWC) Close() error                { return nil }

// The child's cancellation: at once before the review, after the first
// use's writes when they are running, and the review's own during it.
func TestStartCancel(t *testing.T) {
	exits := 0
	prev := cancelExit
	t.Cleanup(func() { cancelExit = prev })
	cancelExit = func(int) { exits++ }
	s := &startCancel{active: true}
	s.request()
	if exits != 1 {
		t.Errorf("before the review: exits %d", exits)
	}
	s = &startCancel{active: true}
	s.hold()
	s.request()
	if exits != 1 {
		t.Error("exited while the first use writes")
	}
	s.release()
	if exits != 2 {
		t.Error("did not exit after the first use's writes")
	}
	// A process that is not a start window's child never registers.
	s = &startCancel{}
	s.attach(&reviewCancel{})
	if s.rc != nil {
		t.Error("attached outside a child")
	}
}

// reviewAgents names the products whose settings were read, once each.
func TestReviewAgents(t *testing.T) {
	var out strings.Builder
	prev := startSink
	t.Cleanup(func() { startSink = prev })
	startSink = newStartEvents(&out)
	reviewAgents([]platform.MCPSource{
		{Platform: "claude-code", Status: platform.MCPSourceRead},
		{Platform: "claude-code-project", Status: platform.MCPSourceRead},
		{Platform: "claude-code", Status: platform.MCPSourceRead},
		{Platform: "cursor", Status: platform.MCPSourceMissing},
		{Platform: "claude-code-project", Status: platform.MCPSourceRead},
		{Platform: "codex", Status: platform.MCPSourceRead},
		{Platform: "cline", Status: platform.MCPSourceRead},
	})
	var p reviewProgress
	p.apply(strings.TrimSpace(out.String()), time.Now())
	// Claude Code once, whichever label its settings came under; Cursor's
	// source was not read.
	want := []string{"Claude Code", "Codex", "Cline"}
	if strings.Join(p.agents, "|") != strings.Join(want, "|") {
		t.Errorf("agents %q, want %q", p.agents, want)
	}
	// No sink, nothing: every other command.
	startSink = nil
	reviewAgents([]platform.MCPSource{{Platform: "codex", Status: platform.MCPSourceRead}})
}

// The start window writes nothing: on a computer never reviewed, and with
// a real review's state and report, opening it, reading its data and
// closing it changes no file.
func TestStartWindowWritesNothing(t *testing.T) {
	empty := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, empty)
	}
	if d := loadStartData(); d.hasRun || d.space {
		t.Errorf("a home never reviewed: %+v", d)
	}
	if got := startTree(t, empty); len(got) != 1 {
		t.Errorf("reading the data of a home never reviewed wrote %v", got)
	}
	_, _ = bv286Home(t, nil, false, usageWindowLater)
	if code := runNoArgs(); code != 0 { // a review, to have a report to read
		t.Fatalf("review: %d", code)
	}
	home, _ := os.UserHomeDir()
	root := filepath.Dir(home)
	before := startTree(t, root)
	d := loadStartData()
	if !d.hasRun || d.unreadable || d.lastRun.IsZero() {
		t.Errorf("data %+v", d)
	}
	h, ui, sp, _, _ := testHost(t, d)
	h.load = loadStartData
	done := runHost(h)
	ui.waitView(t, func(startView) bool { return true })
	ui.ev <- "closed"
	waitCode(t, done)
	if sp.count() != 0 {
		t.Error("a child ran")
	}
	if after := startTree(t, root); !reflect.DeepEqual(before, after) {
		t.Errorf("the start window changed files:\nbefore %v\nafter  %v", before, after)
	}
}

func startTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		// A folder counts by being there: NTFS updates the time it lists for
		// a folder lazily, after the files in it were written, so that time
		// can move with nothing written. A file counts by its time, mode
		// and content.
		out[p] = info.Mode().String()
		if !d.IsDir() {
			out[p] += " " + info.ModTime().String()
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out[p] += " " + string(raw)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// «Open my space» opens the space's own address, with nothing added.
func TestStartWindowSpaceURL(t *testing.T) {
	if spaceURL != "https://app.rosmarops.com" {
		t.Errorf("space URL %q", spaceURL)
	}
}
