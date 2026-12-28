package main

import (
	"bufio"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
)

// The «Scan my network» conversation. On Windows every step of it is shown
// in the one «Scan my network» window, from the first question to the end:
// the text that says what the scan does, whether the network is the
// person's, whether they run it, the scan itself, and what went wrong if it
// did. The scan starts only when the person presses «Scan my network» in
// that window. Where there is no window (macOS, Linux), or it cannot be
// shown, the same texts are asked in the console instead, as before.

// The answers a step can have: the button the person pressed, or what
// closing the window counts as.
const (
	netAnswerScan   = "scan"
	netAnswerNotNow = "notnow"
	netAnswerYes    = "yes"
	netAnswerNo     = "no"
	netAnswerClose  = "close"
	netAnswerStop   = "stop"
)

// netButton is one button of a step: its answer and its catalog text.
// Primary is the window's cobalt button; the others are outlined.
type netButton struct {
	ID      string
	Key     string
	Primary bool
}

// netStep is one step of the conversation: a catalog text and its buttons.
// Closed is the answer the X, Esc or ten minutes without an answer count
// as: never one that scans or confirms.
type netStep struct {
	Key     string
	P       map[string]string
	Buttons []netButton
	Closed  string
}

// netTell is a step that only says something: one button, «Close».
func netTell(key string, p map[string]string) netStep {
	return netStep{Key: key, P: p, Buttons: []netButton{{ID: netAnswerClose, Key: "network.window.close", Primary: true}}, Closed: netAnswerClose}
}

// netAskScan is the main question: «Scan my network» or «Not now».
func netAskScan() netStep {
	return netStep{Key: "network.scan.ask", Buttons: []netButton{
		{ID: netAnswerScan, Key: "network.window.scan", Primary: true},
		{ID: netAnswerNotNow, Key: "network.window.not_now"},
	}, Closed: netAnswerNotNow}
}

// netAskYesNo is a yes-or-no question: «Yes» or «No», closing is «No».
func netAskYesNo(key string, p map[string]string) netStep {
	return netStep{Key: key, P: p, Buttons: []netButton{
		{ID: netAnswerYes, Key: "network.window.yes", Primary: true},
		{ID: netAnswerNo, Key: "network.window.no"},
	}, Closed: netAnswerNo}
}

// netTalker is where the conversation happens.
type netTalker interface {
	// step shows s and returns its answer: a button's ID, or s.Closed.
	step(s netStep) string
	// running shows that the scan is running; stop is called when the
	// person stops it. end, called once the scan has ended, stops waiting.
	// ok is false when the person answered in the window and the window
	// cannot show that the scan is running: the scan must not start.
	running(stop func()) (end func(), ok bool)
	// inWindow reports whether the conversation is in the window: the
	// console then says nothing until the result.
	inWindow() bool
	// close ends the conversation: the window closes.
	close()
}

// consoleTalk is the conversation in the console: a question with two
// buttons is asked with its [y/N]; any other step is printed.
type consoleTalk struct {
	q   yesNo
	say func(key string, p map[string]string)
}

func (c consoleTalk) step(s netStep) string {
	if len(s.Buttons) < 2 {
		c.say(s.Key, s.P)
		return s.Closed
	}
	if c.q.ask(s.Key, s.P) {
		return s.Buttons[0].ID
	}
	return s.Closed
}

func (c consoleTalk) running(func()) (func(), bool) {
	// Ctrl+C stops the scan, as the text says.
	c.say("network.scan.running", nil)
	return func() {}, true
}

func (consoleTalk) inWindow() bool { return false }
func (consoleTalk) close()         {}

// nobodyTalk is the conversation when the window could not be shown and
// there is no console to ask in: it says so once, and every step is
// answered as closed, so nothing is scanned.
type nobodyTalk struct {
	say  func(key string, p map[string]string)
	said bool
}

func (n *nobodyTalk) step(s netStep) string {
	if !n.said {
		n.said = true
		n.say("network.no_console", nil)
	}
	return s.Closed
}

func (*nobodyTalk) running(func()) (func(), bool) { return func() {}, false }
func (*nobodyTalk) inWindow() bool                { return false }
func (*nobodyTalk) close()                        {}

// networkWindowTexts splits a signed text into the window's two parts: its
// first sentence, on top, and the rest under it, without the console's
// answer prompt. Both come from the one catalog text, so the window and the
// console always say the same. text is the catalog's text with its
// placeholders still in it: a value, such as a maker called «Acme Co. Ltd»,
// never moves where the text is split.
func networkWindowTexts(text string) (title, body string) {
	text = strings.TrimSpace(text)
	if i := strings.LastIndex(text, "\n"); i >= 0 && strings.HasPrefix(strings.TrimSpace(text[i+1:]), "[") {
		text = strings.TrimSpace(text[:i])
	}
	end := -1
	for _, stop := range []string{". ", "? ", "! ", "… "} {
		if i := strings.Index(text, stop); i >= 0 && (end < 0 || i < end) {
			end = i + len(stop) - 1
		}
	}
	if end < 0 {
		return text, ""
	}
	return strings.TrimSpace(text[:end]), strings.TrimSpace(text[end:])
}

// netWindowButton and netWindowStep are a step as the window gets it: the
// texts in the window's language, and the step's number, which every
// answer carries back so that an answer is never read for another step.
type netWindowButton struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Primary bool   `json:"primary"`
}

type netWindowStep struct {
	Seq       int               `json:"seq"`
	TitleText string            `json:"titletext"`
	Body      string            `json:"body"`
	Buttons   []netWindowButton `json:"buttons"`
}

// windowStep is step s, number seq, in the window's terms.
func windowStep(cat catalog.Catalog, s netStep, seq int) netWindowStep {
	title, body := networkWindowTexts(cat.Text(s.Key, nil))
	w := netWindowStep{Seq: seq, TitleText: catalog.Fill(title, s.P), Body: catalog.Fill(body, s.P)}
	for _, b := range s.Buttons {
		w.Buttons = append(w.Buttons, netWindowButton{ID: b.ID, Text: cat.Text(b.Key, nil), Primary: b.Primary})
	}
	return w
}

// netEvent is what the window wrote: SHOWN once it has painted, or the
// answer to a step ("<seq> <id>", id "closed" for the X or Esc).
type netEvent struct {
	shown bool
	seq   int
	id    string
}

// netAnswerClosed is the window's answer for the X or Esc.
const netAnswerClosed = "closed"

// readNetworkWindow reads the window's lines into events; the channel is
// closed when the window's output ends. Other lines (the self-test's
// layout) are ignored.
func readNetworkWindow(out io.Reader) <-chan netEvent {
	ev := make(chan netEvent, 4)
	go func() {
		defer close(ev)
		r := bufio.NewReader(out)
		shown := false
		for {
			line, err := r.ReadString('\n')
			t := strings.TrimRight(line, "\r\n")
			switch {
			case t == "SHOWN" && !shown:
				shown = true
				noteSelfTestShown(t, "network", networkSelfTestEnv)
				ev <- netEvent{shown: true}
			case shown:
				if seq, id, ok := strings.Cut(t, " "); ok {
					if n, err := strconv.Atoi(seq); err == nil && id != "" && !strings.Contains(id, " ") {
						ev <- netEvent{seq: n, id: id}
					}
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return ev
}

// networkSelfTestEnv is the window's self-test hook (the Windows CI job):
// with it set, the window reports its layout and answers by itself. A person
// never sets it.
const networkSelfTestEnv = "ROSMAROPS_NETWORK_WINDOW_SELFTEST"

// networkSelfTestAnswersEnv are the self-test's answers, one per step.
const networkSelfTestAnswersEnv = "ROSMAROPS_NETWORK_WINDOW_SELFTEST_ANSWERS"

// networkWindowEnv is the window's environment. Only a development build
// (developmentBuild) passes it the self-test variables; any build with a
// version number, a release, a prerelease, a test or a journeys build,
// drops them, so that the window never answers a step by itself on a
// person's computer, «Scan my network» and «Yes» included.
func networkWindowEnv(env []string) []string {
	return windowEnvFor(env, networkSelfTestEnv, networkSelfTestAnswersEnv)
}

// windowEnvFor is a window's environment: env as it is in a development
// build, and without the named self-test variables in any other.
func windowEnvFor(env []string, selfTest ...string) []string {
	if developmentBuild() {
		return env
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, n := range selfTest {
			drop = drop || strings.EqualFold(name, n)
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

// networkAnswerLimit: a step nobody answers counts as closed.
const networkAnswerLimit = 10 * time.Minute

// windowTalk is the conversation in the window. The window opens with the
// first step; if it cannot be shown, that step and all the next ones are
// asked in the console (fallback). After the window is closed, the steps
// left are not shown.
type windowTalk struct {
	cat      catalog.Catalog
	fallback netTalker
	start    func(first netWindowStep) (*netWindowProc, bool)
	after    func(time.Duration) <-chan time.Time
	// windowFailed notes in the problems notebook that the window failed,
	// as every window does; nil notes nothing.
	windowFailed func()

	proc    *netWindowProc
	ev      <-chan netEvent
	seq     int
	failed  bool // the window could not be shown: the console asks
	gone    bool // the window was closed or ended
	started bool
}

// netWindowProc is a running window: where its steps go, where its events
// come from, and how to end it.
type netWindowProc struct {
	send func(netWindowStep) error
	ev   <-chan netEvent
	end  func() // close its input and wait for it to end
	kill func()
}

func (w *windowTalk) step(s netStep) string {
	if w.failed {
		return w.fallback.step(s)
	}
	if w.gone {
		return s.Closed
	}
	w.seq++
	ws := windowStep(w.cat, s, w.seq)
	if !w.started {
		w.started = true
		p, ok := w.start(ws)
		if !ok {
			slog.Info("network window not shown; asking in the console")
			w.failed = true
			return w.fallback.step(s)
		}
		w.proc, w.ev = p, p.ev
	} else if err := w.proc.send(ws); err != nil {
		w.gone = true
		return s.Closed
	}
	return w.await(w.seq, s.Closed, true)
}

// await is the answer to step seq; closed when the window ends or, with
// limit, when nobody answers in ten minutes (the window is then ended).
func (w *windowTalk) await(seq int, closed string, limit bool) string {
	var timeout <-chan time.Time
	if limit {
		timeout = w.after(networkAnswerLimit)
	}
	for {
		select {
		case e, ok := <-w.ev:
			if !ok {
				w.gone = true
				return closed
			}
			if e.shown || e.seq != seq {
				continue
			}
			if e.id == netAnswerClosed {
				// The X or Esc: the window is closing, and shows nothing
				// more.
				w.gone = true
				return closed
			}
			return e.id
		case <-timeout:
			slog.Info("network window: no answer in 10 minutes")
			w.proc.kill()
			w.gone = true
			return closed
		}
	}
}

func (w *windowTalk) running(stop func()) (func(), bool) {
	if w.failed || !w.started {
		return w.fallback.running(stop)
	}
	// The person answered in the window: without the step that says the
	// scan is running, and how to stop it, there is no scan, and the
	// window's failure is noted as any window's is.
	if w.gone {
		w.noteFailure()
		return func() {}, false
	}
	w.seq++
	s := netStep{Key: "network.window.running", Buttons: []netButton{{ID: netAnswerStop, Key: "network.window.stop"}}, Closed: netAnswerStop}
	if err := w.proc.send(windowStep(w.cat, s, w.seq)); err != nil {
		w.gone = true
		slog.Warn("network window: the running step could not be shown; not scanning", "err", err)
		w.noteFailure()
		return func() {}, false
	}
	seq, done, ended := w.seq, make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		for {
			select {
			case <-done:
				return
			case e, ok := <-w.ev:
				if !ok {
					// Closing the window stops the scan, like «Stop now».
					w.gone = true
					stop()
					return
				}
				if e.shown || e.seq != seq {
					continue
				}
				if e.id == netAnswerClosed {
					w.gone = true
				}
				stop()
				return
			}
		}
	}()
	return func() {
		close(done)
		<-ended
	}, true
}

// noteFailure notes that the window failed.
func (w *windowTalk) noteFailure() {
	if w.windowFailed != nil {
		w.windowFailed()
	}
}

func (w *windowTalk) inWindow() bool { return w.started && !w.failed }

func (w *windowTalk) close() {
	if w.proc != nil {
		w.proc.end()
		w.proc = nil
	}
	w.gone = true
}
