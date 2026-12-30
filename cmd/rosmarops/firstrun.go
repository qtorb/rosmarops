package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/firstrun"
	"github.com/qtorb/rosmarops/internal/kit"
	"github.com/qtorb/rosmarops/internal/notify"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/problems"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/state"
)

// A double click on rosmarops.exe, no arguments (decision 2026-10-27,
// primer uso con un solo .exe, U1–U5): on first use, an init with the
// projects found (or chosen in the folder picker); then a run; then the
// report opens. The window shows the progress; the log goes to the reports
// directory.

// The double click's seams; tests replace them.
var (
	detectProjects = func() firstrun.Result { return firstrun.Detect(firstrun.EnvFromOS()) }
	pickFolder     = firstrun.Pick
	openReportFile = notify.OpenReport
	closeDelay     = 3 * time.Second // the window closes by itself after a run that opened the report
)

// runNoArgs is the double click; it returns the exit code.
func runNoArgs() int {
	// BV-215: the log goes to the deferred run log before anything logs, so
	// systemLang's line (macOS: display language not applicable) is in the
	// log, never on the console.
	log := &deferredLog{name: RunLogName}
	defer log.Close()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))
	lang := systemLang()
	cat, err := catalog.Load(lang)
	if err != nil {
		cat, _ = catalog.Load(catalog.DefaultLang)
	}
	// On Linux the reports move to ~/RosmarOps before the folder is looked at.
	moveOldReports(os.Stdout, cat)
	// BV-211 §2: a double click gets its own console; turn off QuickEdit so a
	// click does not freeze the run in «Select» mode, and restore the original
	// mode on exit. A console inherited from PowerShell or cmd is left untouched.
	defer disableQuickEdit()()
	fail := func(err error) int {
		slog.Error("run failed", "err", err)
		dir, dirErr := report.DefaultReportDir()
		if dirErr == nil {
			_ = log.attach(dir) // a failure before the reports directory was known
		}
		fmt.Fprintln(os.Stdout, "error:", err)
		if dirErr == nil {
			fmt.Fprintln(os.Stdout, filepath.Join(dir, RunLogName))
		}
		pressEnter(cat)
		return 1
	}

	// U1: first use when neither the configuration nor the state exists.
	// One of the two alone is not a first use: J1 applies, as in run.
	cfgPath, err := config.HomeConfigPath()
	if err != nil {
		return fail(fmt.Errorf("resolve config path: %w", err))
	}
	stPath, err := state.StatePath()
	if err != nil {
		return fail(fmt.Errorf("resolve state path: %w", err))
	}
	if !fileExists(cfgPath) && !fileExists(stPath) {
		// B3 (BV-93): reports already in the folder mean this is not a first
		// use — the configuration and the state were lost or removed. Never
		// reinitialize in silence: treat it as J1, state lost, with the red
		// page (it never returns). Only a truly empty reports folder is a
		// first use.
		if reportDir, dirErr := report.DefaultReportDir(); dirErr == nil && priorReportsExist(reportDir) {
			slog.Warn("double click: reports present but no config or state — treating as state lost (J1)")
			abortIntegrity("binary_hash_changed", abortState,
				abortOptions{lang: lang, stateLost: true, window: true})
			return exitIntegrity
		}
		if _, _, err := initialize(cfgPath, firstRunRepos(cat)); err != nil {
			return fail(err)
		}
	}

	// The «checking this computer» line is printed by runWith once the number
	// of projects, and so the time limit, is known (BV-155).
	lastUsageInput = nil
	htmlPath, err := runWith(lang, runMode{window: true, log: log})
	if err != nil {
		// B3 (BV-93): a double click never fails in silence — the red
		// "could not finish" page, opened. The run's log was already flushed
		// by runWith's failure path. Never returns.
		abortRun(abortOptions{lang: lang, window: true}, err)
		return exitRunFailed
	}

	reportOpened := openReport(htmlPath)
	if reportOpened {
		printReportOpened(os.Stdout, cat, htmlPath)
	} else {
		fmt.Println(cat.Text("console.report_not_opened", map[string]string{"path": absPath(htmlPath)}))
		// BV-210: the report could not be opened for the person (§1). The HTML
		// pages live in the reports root, so the notebook is in its data dir.
		recordProblems(report.DataDir(filepath.Dir(absPath(htmlPath))), problems.Entry{Code: problems.ReportNotOpened, Step: problems.StepNotify, Day: today(time.Now())})
	}

	reportDir := filepath.Dir(absPath(htmlPath))
	// BV-286: the installation's first review shows only the usage statistics
	// question, after the problem list if something failed: no connect offer
	// and no «No me afecta» window until the next review. The following
	// reviews ask about usage statistics first, while there is no answer, and
	// then go on as before. The usage step also sends this review's summary
	// while usage statistics are on.
	if firstReviewThisRun {
		offerProblemsAfterReport(reportDir, lang, true)
		afterReportUsage(reportDir, lang, runCanAsk())
	} else {
		afterReportUsage(reportDir, lang, runCanAsk())

		// BV-158 part 4 (decision A): after the report opens, offer to connect
		// when this computer is not connected and the offer was not declined in
		// the last 7 days. This is the double click, never --unattended and
		// never `run`. A connection failure changes nothing here (the report
		// and exit code stand).
		offerConnect(stPath)

		// BV-184 point 3: after the connect window, offer to dismiss findings
		// when at least one is new. Double click uses the home configuration
		// (U2), like the run. A failure to show or save changes nothing here.
		offerDismissAfterReport(lang, cfgPath, stPath, true, time.Now())

		// BV-210 §2 A / CTO-32 C3: the problems step (Window A, or the untick
		// box after an automatic send) runs after the report has opened, so an
		// unanswered window never delays the report.
		offerProblemsAfterReport(reportDir, lang, true)
	}

	if reportOpened {
		if isTerminal(os.Stdout) {
			time.Sleep(closeDelay)
		}
		return 0
	}
	pressEnter(cat)
	return 0
}

// offerConnect shows the end-of-double-click connect offer for the state at
// stPath. It resolves the kit store and the reports directory and defers to
// offerConnectAfterReport; a missing kit path just means no offer.
func offerConnect(stPath string) {
	storePath, err := kit.StorePath()
	if err != nil {
		return
	}
	reportDir, err := report.DefaultReportDir()
	if err != nil {
		return
	}
	cat, err := catalog.Load(systemLang())
	if err != nil {
		cat, _ = catalog.Load(catalog.DefaultLang)
	}
	offerConnectAfterReport(spacePaths{store: storePath, state: stPath, reports: report.DataDir(reportDir)}, cat, stPath, time.Now())
}

// firstRunRepos is the first configuration's repo_roots (CTO-38 §2.3): empty
// when the project search finds a repository (every review searches again);
// when it finds none, U4's folder picker, and the folder chosen is a root.
// Every decision goes to the log.
func firstRunRepos(cat catalog.Catalog) []string {
	fmt.Println(cat.Text("console.first_run.detecting", nil))
	startSink.phase(phaseDetecting)
	res := detectProjects()
	logDecisions(res)
	if len(res.Repos) > 0 {
		return []string{}
	}
	fmt.Println(cat.Text("console.first_run.none", nil))
	startSink.phase(phasePicker)
	dir, err := pickFolder(cat.Text("console.first_run.picker_title", nil))
	switch {
	case errors.Is(err, platform.ErrNotApplicable):
		slog.Info("first run: folder picker not opened; treated as cancelled", "err", err)
	case err != nil:
		slog.Warn("first run: folder picker not opened; treated as cancelled", "err", err)
	}
	if dir == "" {
		slog.Info("first run: no folder chosen; checking only the agents")
		fmt.Println(cat.Text("console.first_run.agents_only", nil))
		return []string{}
	}
	// The chosen folder is a root the search walks in every review.
	slog.Info("first run: folder chosen", "path", dir)
	return []string{dir}
}

// logDecisions writes each first-run decision, and the repositories left
// out by the limit, to the log.
func logDecisions(res firstrun.Result) {
	for _, d := range res.Decisions {
		slog.Info("first run: candidate", "source", d.Source, "rule", d.Rule, "path", d.Path)
	}
	if res.Over > 0 {
		slog.Warn("first run: repositories over the limit left out", "count", res.Over, "limit", firstrun.MaxRepos)
	}
}

// openReport opens the report in the default browser (U5, as J9's plan
// B); false when it could not.
func openReport(path string) bool {
	switch err := openReportFile(absPath(path)); {
	case errors.Is(err, platform.ErrNotApplicable):
		slog.Info("report not opened", "err", err)
		return false
	case err != nil:
		slog.Warn("report not opened", "err", err)
		return false
	}
	slog.Info("report opened", "path", path)
	return true
}

// printReportOpened prints console.report_opened and, when the default
// browser is a snap (Linux only) and the report is inside a hidden folder,
// which a snap browser cannot read, console.report_snap_hint with the report's
// absolute path (BV-219 B4).
func printReportOpened(w io.Writer, cat catalog.Catalog, htmlPath string) {
	fmt.Fprintln(w, cat.Text("console.report_opened", nil))
	if inHiddenFolder(absPath(htmlPath)) && browserIsSnap() {
		fmt.Fprintln(w, cat.Text("console.report_snap_hint", map[string]string{"path": absPath(htmlPath)}))
	}
}

// inHiddenFolder reports whether a folder in path's chain (not the file
// itself) has a name that starts with a dot.
func inHiddenFolder(path string) bool {
	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(path)), "/") {
		if strings.HasPrefix(part, ".") && part != "." && part != ".." {
			return true
		}
	}
	return false
}

// priorReportsExist reports whether the reports directory already holds a
// report from an earlier run. The visual report stays in the reports root;
// the Markdown and v2 JSON moved to data/ (BV-183). Used to tell a true first
// use (an empty folder) from a lost state (BV-93, B3).
func priorReportsExist(dir string) bool {
	if fileExists(filepath.Join(dir, report.HTMLFileName)) {
		return true
	}
	data := report.DataDir(dir)
	if fileExists(filepath.Join(data, report.MarkdownFileName)) || fileExists(filepath.Join(data, report.V2FileName)) {
		return true
	}
	// A directory migrated from an older layout keeps its dated reports in
	// data/archive/.
	matches, _ := filepath.Glob(filepath.Join(data, "archive", "report-*.md"))
	return len(matches) > 0
}

// pressEnter asks to press Enter and waits for it on a console (U5).
func pressEnter(cat catalog.Catalog) {
	fmt.Println(cat.Text("console.press_enter", nil))
	if isTerminal(os.Stdin) {
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
}
