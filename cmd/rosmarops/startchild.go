package main

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/state"
)

// lastReviewV2 is the review that just ended, for the start window's
// result.
var lastReviewV2 *report.V2

// startChildCmd is the hidden command the start window runs its child with:
// «start-child review», «start-child findings» or «start-child connect». It
// does what the review, `rosmarops findings` and the connect offer do, with
// the same integrity check, and tells the window how it goes on its standard
// output. Closing its standard input cancels it, as Ctrl+C does.
const startChildCmd = "start-child"

// startChildArgs reports whether args run the start window's child, and
// which action.
func startChildArgs(args []string) (string, bool) {
	if len(args) != 2 || args[0] != startChildCmd {
		return "", false
	}
	switch args[1] {
	case childReview, childFindings, childConnect, childNetwork:
		return args[1], true
	}
	return "", false
}

// The console the child asks its questions in. It has none (the window's
// child starts with no console window), so the integrity question, the only
// one the start window leaves to a console, opens one when it is asked and
// closes it when it is answered. Lines written before a question wait for it
// and are shown with it; when nothing is asked they are not shown at all.
var (
	// questionWriter is where the questions are written; nil is the
	// standard output.
	questionWriter io.Writer
	// afterQuestions closes the console the questions opened, if any.
	afterQuestions = func() {}
)

// questionOut is where a command writes the questions it asks.
func questionOut() io.Writer {
	if questionWriter != nil {
		return questionWriter
	}
	return os.Stdout
}

// questionConsole is the console that opens only when a question is asked.
type questionConsole struct {
	mu      sync.Mutex
	pending bytes.Buffer
	in, out io.ReadWriteCloser
	open    func() (in, out io.ReadWriteCloser, ok bool)
	free    func()
}

func (q *questionConsole) Write(p []byte) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.out != nil {
		return q.out.Write(p)
	}
	return q.pending.Write(p)
}

// Read opens the console the first time, shows what was written for the
// question, and reads the answer. Without a console the answer is empty.
func (q *questionConsole) Read(p []byte) (int, error) {
	q.mu.Lock()
	if q.in == nil {
		in, out, ok := q.open()
		if !ok {
			q.mu.Unlock()
			return 0, io.EOF
		}
		q.in, q.out = in, out
		_, _ = q.out.Write(q.pending.Bytes())
		q.pending.Reset()
	}
	in := q.in
	q.mu.Unlock()
	return in.Read(p)
}

// release closes the console the questions opened, and forgets what was
// written and never asked.
func (q *questionConsole) release() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending.Reset()
	if q.in == nil {
		return
	}
	_ = q.in.Close()
	_ = q.out.Close()
	q.in, q.out = nil, nil
	q.free()
}

// startCancel is how the start window cancels its child: the end of the
// child's standard input. During the review it is the review's own
// cancellation (reviewCancel), which never cuts the writes in half; before
// the review it ends the child at once, except while the first use writes
// the configuration and the state, which it lets end first.
type startCancel struct {
	mu        sync.Mutex
	active    bool // this process is a start window's child
	rc        *reviewCancel
	held      bool
	requested bool
}

var childCancel = &startCancel{}

func (s *startCancel) attach(c *reviewCancel) {
	s.mu.Lock()
	if !s.active {
		s.mu.Unlock()
		return
	}
	s.rc = c
	req := s.requested
	s.mu.Unlock()
	if req {
		go c.cancel()
	}
}

func (s *startCancel) detach(c *reviewCancel) {
	s.mu.Lock()
	if s.rc == c {
		s.rc = nil
	}
	s.mu.Unlock()
}

func (s *startCancel) request() {
	s.mu.Lock()
	s.requested = true
	rc, held := s.rc, s.held
	s.mu.Unlock()
	switch {
	case rc != nil:
		rc.cancel()
	case held:
	default:
		cancelExit(exitCancelled)
	}
}

func (s *startCancel) hold() {
	s.mu.Lock()
	s.held = true
	s.mu.Unlock()
}

func (s *startCancel) release() {
	s.mu.Lock()
	s.held = false
	exit := s.requested && s.rc == nil
	s.mu.Unlock()
	if exit {
		cancelExit(exitCancelled)
	}
}

// runStartChild is the start window's child. Its standard output carries
// only its lines to the window; everything the commands print for a console
// is dropped, and a question opens its own console.
func runStartChild(action string) int {
	startSink = newStartEvents(os.Stdout)
	r, w, err := os.Pipe()
	if err == nil {
		go func() { _, _ = io.Copy(io.Discard, r) }()
		os.Stdout = w
	}
	q := &questionConsole{open: openQuestionConsole, free: freeQuestionConsole}
	questionWriter, runInput = q, q
	runCanAsk = func() bool { return questionConsoleAvailable }
	afterQuestions = q.release
	childCancel.active = true
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		childCancel.request()
	}()
	switch action {
	case childFindings:
		return childFindingsRun()
	case childNetwork:
		return childNetworkRun()
	case childConnect:
		return childConnectRun()
	}
	return childReviewRun()
}

// childReviewRun is «Review now»: what a double click did before the start
// window, from the first use to the problem list, except the connect offer
// and the findings window, which are the window's own buttons now. The
// result goes to the window.
func childReviewRun() int {
	log := &deferredLog{name: RunLogName}
	defer log.Close()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))
	lang := systemLang()
	cat, err := catalog.Load(lang)
	if err != nil {
		cat, _ = catalog.Load(catalog.DefaultLang)
	}
	moveOldReports(os.Stdout, cat)
	fail := func(err error) int {
		slog.Error("run failed", "err", err)
		if dir, dirErr := report.DefaultReportDir(); dirErr == nil {
			_ = log.attach(dir)
		}
		return 1
	}
	cfgPath, err := config.HomeConfigPath()
	if err != nil {
		return fail(err)
	}
	stPath, err := state.StatePath()
	if err != nil {
		return fail(err)
	}
	if !fileExists(cfgPath) && !fileExists(stPath) {
		// Reports already in the folder mean the configuration and the state
		// were lost: the red page, as before (it never returns).
		if reportDir, dirErr := report.DefaultReportDir(); dirErr == nil && priorReportsExist(reportDir) {
			slog.Warn("start window: reports present but no config or state — treating as state lost (J1)")
			abortIntegrity("binary_hash_changed", abortState, abortOptions{lang: lang, stateLost: true, window: true})
			return exitIntegrity
		}
		repos := firstRunRepos(cat)
		childCancel.hold()
		_, _, err := initialize(cfgPath, repos)
		childCancel.release()
		if err != nil {
			return fail(err)
		}
	}
	lastUsageInput, lastReviewV2 = nil, nil
	htmlPath, err := runWith(lang, runMode{window: true, log: log})
	if err != nil {
		abortRun(abortOptions{lang: lang, window: true}, err)
		return exitRunFailed
	}
	// The report is not opened on its own: the window shows the result,
	// with a button for the report, and with a Workspace the Workspace is
	// where the result is seen.
	// The usage statistics question and the problem list come before the
	// window shows the result, in the same order as before.
	reportDir := filepath.Dir(absPath(htmlPath))
	if firstReviewThisRun {
		offerProblemsAfterReport(reportDir, lang, true)
		afterReportUsage(reportDir, lang, runCanAsk())
	} else {
		afterReportUsage(reportDir, lang, runCanAsk())
		offerProblemsAfterReport(reportDir, lang, true)
	}
	r := reviewResult(cat)
	r.Report = absPath(htmlPath)
	startSink.result(r)
	return 0
}

// reviewResult is what only this review knows: the findings with a fix
// recipe, and the findings gone since the previous review.
func reviewResult(cat catalog.Catalog) startResult {
	if lastReviewV2 == nil {
		return startResult{}
	}
	v := *lastReviewV2
	home, _ := os.UserHomeDir()
	fix := newFixOffer(cat, v, home)
	r := startResult{Fixed: len(v.Memory.Resolved), Sent: v.SpaceSentDate != "", Rejected: v.SpaceRejected}
	for _, f := range v.Findings {
		// Only a fix that removes the finding counts as fixable: a change
		// that lowers the exposure leaves it there.
		if _, ok := fix.plans[f.ID]; ok && fix.kind(f.ID) == guard.OfferFix {
			r.Fixable++
		}
	}
	return r
}

// childFindingsRun is «See findings»: `rosmarops findings`, with its
// integrity check.
func childFindingsRun() int {
	if err := integrityCheck([]string{"findings"}); err != nil {
		return 1
	}
	afterQuestions()
	if err := runFindings(cli.Invocation{Path: []string{"findings"}, Flags: map[string]string{"lang": systemLang()}}); err != nil {
		return 1
	}
	return 0
}

// childNetworkRun is «Scan my network»: the «Scan my network» window, as
// the report's link opens it, with the latest report's code and the
// integrity check that command has. Opening it scans nothing: the scan
// still needs «Scan my network» in that window.
func childNetworkRun() int {
	if err := integrityCheck([]string{"network", "scan"}); err != nil {
		return 1
	}
	afterQuestions()
	code, ok := latestReportCodeHook()
	if !ok {
		return 0
	}
	if err := runNetworkScan(cli.Invocation{Path: []string{"network", "scan"}, Flags: map[string]string{"lang": systemLang(), linkScanFlag: code}}); err != nil {
		return 1
	}
	return 0
}

// childConnectRun is «Connect to my space» and «Save to my space»: the
// connect window, with the integrity check every command has. Connecting
// sends the latest review, as the offer after a review did. Closing the
// window records nothing: the start window offers it again whenever it
// shows the button.
func childConnectRun() int {
	if err := integrityCheck([]string{"connect"}); err != nil {
		return 1
	}
	afterQuestions()
	cat, err := catalog.Load(systemLang())
	if err != nil {
		cat, _ = catalog.Load(catalog.DefaultLang)
	}
	paths, err := resolveSpacePaths()
	if err != nil {
		return 1
	}
	if isSpaceConnected(paths) {
		return 0
	}
	if connectOfferHook(paths, cat) == connectConnected {
		sendAfterConnect(paths, cat, time.Now())
	}
	return 0
}

// reviewAgents tells the start window the agents the review found: the
// products whose settings it read, by their display names, in the order
// found. Each name is said once: the scanner gives one product more than one
// label (Claude Code's own settings and a repository's), and the person sees
// the product.
func reviewAgents(sources []platform.MCPSource) {
	if startSink == nil {
		return
	}
	seen := map[string]bool{}
	var names []string
	for _, s := range sources {
		if s.Status != platform.MCPSourceRead || s.Platform == "" {
			continue
		}
		name := graph.ClientDisplayName(s.Platform)
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	if len(names) > 0 {
		startSink.agents(names)
	}
}
