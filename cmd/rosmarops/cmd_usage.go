package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/spacenet"
	"github.com/qtorb/rosmarops/internal/state"
	"github.com/qtorb/rosmarops/internal/usage"
	"github.com/qtorb/rosmarops/internal/winpkg"
)

// Usage statistics, program side. They are on by default, after a notice: an
// installation that never answered sees, at the end of each review with
// someone present, what is sent and how to turn it off, until the person
// chooses «OK» (on) or «Turn off» (off). Only that choice is recorded; closing
// the notice records nothing and sends nothing. A «no» or a «yes» given to the
// earlier question stands. spacenet.SendUsage sends only under the consent
// read from the state (enabled), so nothing is sent before «OK»; every attempt
// is noted in
// rosmarops-sends.log, and the last package sent or tried is kept as it is in
// data/rosmarops-usage-last.json.

// sendUsageFn is the network seam for the usage send: production is
// spacenet.SendUsage (host-pinned to app.rosmarops.com:443, POST /api/v1/usage,
// 3 seconds, no retries); tests replace it.
var sendUsageFn = spacenet.SendUsage

// usageNow is the clock of the usage answer and package; tests replace it.
var usageNow = time.Now

// usageTextVersion is the version of the text the program shows, recorded
// with an answer. A variable for the tests.
var usageTextVersion = usage.TextVersion

// firstReviewThisRun is whether this run's review is the installation's
// first (no last_run and no earlier reports, as the report's PriorRuns): set
// by runWith before it writes either, read by the steps after the report
// (BV-286). Reset at the start of every review.
var firstReviewThisRun bool

// usageWindowHook is the seam for the usage statistics window (BV-286, the
// notice since BV-386):
// production is askUsageWindow, a window on Windows and nothing elsewhere;
// the tests replace it, and TestMain neutralizes it so the test suite never
// opens a real window.
var usageWindowHook = askUsageWindow

// usageWindowAnswer is what the usage statistics window got.
type usageWindowAnswer int

const (
	// usageWindowNotShown: there is no window here (macOS, Linux) or it could
	// not be shown; the notice is shown in the console instead.
	usageWindowNotShown usageWindowAnswer = iota
	// usageWindowYes: «OK». Usage statistics are on.
	usageWindowYes
	// usageWindowNo: «Turn off». Usage statistics are off, as with
	// `rosmarops usage off`, and the notice does not come back.
	usageWindowNo
	// usageWindowLater: closed with the X or Esc, or left untouched for
	// usageAnswerLimit. No answer: nothing is recorded or sent, and the notice
	// comes back at the next review with someone present.
	usageWindowLater
)

// lastUsageInput is this run's review, as the usage package needs it: set by
// runWith once the report is written, read by the after-report step. nil when
// no review finished this run.
var lastUsageInput *usage.Input

// newUsageCmd is `rosmarops usage [on|off]`.
func newUsageCmd() *cli.Command {
	return &cli.Command{
		Name: "usage", Short: "usage.help", Args: cli.AnyArgs,
		Flags:  []cli.Flag{{Name: "lang", Default: systemLang(), Usage: "cli.flag.lang"}},
		Before: integrityCheck,
		Run:    runUsage,
	}
}

// runUsage turns usage statistics on or off, or prints whether they are on.
func runUsage(inv cli.Invocation) error {
	cat, err := catalog.Load(inv.Flags["lang"])
	if err != nil {
		return fmt.Errorf("load catalog: %w", err)
	}
	stPath, err := state.StatePath()
	if err != nil {
		return fmt.Errorf("resolve state path: %w", err)
	}
	st, err := state.LoadState(stPath)
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}
	if len(inv.Args) > 0 && inv.Args[0] == "team" {
		return runUsageTeam(inv.Args[1:], stPath, st, cat)
	}
	if len(inv.Args) > 1 {
		return fmt.Errorf("usage: one argument at most: on or off")
	}
	if len(inv.Args) == 1 {
		switch inv.Args[0] {
		case "on", "off":
			on := inv.Args[0] == "on"
			if on {
				// Turning them on shows what is sent first.
				showUsageNotice(os.Stdout, cat)
			}
			if err := decideUsage(&st, on, usageNow()); err != nil {
				return err
			}
			if err := state.SaveState(stPath, st); err != nil {
				return fmt.Errorf("save state: %w", err)
			}
		default:
			return fmt.Errorf("usage: unknown argument %q: on or off", inv.Args[0])
		}
	}
	fmt.Println(cat.Text(usageStateKey(st.Usage), nil))
	return nil
}

// runUsageTeam is `rosmarops usage team on|off`: it marks this installation
// as the RosmarOps team's, or no longer, so its usage packages carry the
// channel "internal" and the team's own runs are counted apart. It never
// changes the person's answer about usage statistics: with them off or
// unanswered, nothing is sent either way. It is for the team, so the general
// help does not mention it.
func runUsageTeam(args []string, stPath string, st state.State, cat catalog.Catalog) error {
	if len(args) != 1 || (args[0] != "on" && args[0] != "off") {
		return fmt.Errorf("usage team: one argument: on or off")
	}
	st.UsageTeam = args[0] == "on"
	if err := state.SaveState(stPath, st); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	key := "console.usage_team_off"
	if st.UsageTeam {
		key = "console.usage_team_on"
	}
	fmt.Println(cat.Text(key, nil))
	return nil
}

// publishedVersion is the form of a published version: three numbers and
// nothing else. A build without one (go build or go test without
// -ldflags -X main.version, which says 0.1.0-dev) or with a prerelease part
// (the journeys' X.Y.Z-journeys.N) is not a copy a person installed.
var publishedVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// usageBuildMaySend reports whether this build may ask about usage statistics
// and send them. Only a published version may: a development or test build
// never asks and never sends, whatever the state records, so that no test run
// is ever counted as a person's installation.
func usageBuildMaySend() bool {
	return publishedVersion.MatchString(version)
}

// usageStateKey is the line that says whether usage statistics are on. A
// build that never sends says so, whatever the answer.
func usageStateKey(u *state.Usage) string {
	switch {
	case !usageBuildMaySend():
		// A build that never sends says so (ADR 0032).
		return "usage.state.dev_build"
	case u == nil:
		return "usage.state.pending"
	case u.Enabled:
		return "usage.state.on"
	}
	return "usage.state.off"
}

// decideUsage records the person's answer: «OK» or «Turn off» on the notice,
// or `rosmarops usage on|off`. Turning them on from off (or from no answer)
// draws a new install id; the text version is the current one.
func decideUsage(st *state.State, on bool, now time.Time) error {
	prev := st.Usage
	u := state.Usage{Enabled: on, DecidedAt: now.UTC().Format(time.RFC3339), TextVersion: usageTextVersion}
	if prev != nil && prev.InstallID != "" && (prev.Enabled || !on) {
		u.InstallID = prev.InstallID
	} else {
		id, err := usage.NewInstallID()
		if err != nil {
			return err
		}
		u.InstallID = id
	}
	st.Usage = &u
	return nil
}

// usageNeedsNotice reports whether the notice is still to be shown: the
// state has no answer. An answer to an earlier text stands (a «no» is never
// asked again), so the text version does not matter here.
func usageNeedsNotice(u *state.Usage) bool {
	return u == nil
}

// usageNoticeKeys are the notice's texts in the console, in their order: the
// window's title, what is sent, and what is never sent with how to turn it
// off. The answer (usage.notice.prompt) follows when there is one to read.
var usageNoticeKeys = []string{"usage.notice.title", "usage.notice.body", "usage.notice.never"}

// showUsageNotice prints the notice in a console.
func showUsageNotice(out io.Writer, cat catalog.Catalog) {
	fmt.Fprintln(out)
	for _, k := range usageNoticeKeys {
		fmt.Fprintln(out, cat.Text(k, nil))
	}
}

// askUsageNotice shows the notice in a console and reads the answer: «ok»
// (any case) is «OK», «off» is «Turn off». Enter alone, anything else after a
// second try, or the input ending is no answer: nothing is recorded, nothing
// is sent, and the notice comes back at the next review with someone present.
// Enter is never «OK».
func askUsageNotice(in io.Reader, out io.Writer, cat catalog.Catalog) (on, answered bool) {
	showUsageNotice(out, cat)
	r := bufio.NewReader(in)
	for try := 0; try < 2; try++ {
		fmt.Fprint(out, cat.Text("usage.notice.prompt", nil)+" ")
		line, err := r.ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "":
			return false, false
		case "ok":
			return true, true
		case "off":
			return false, true
		}
		if err != nil {
			return false, false
		}
	}
	return false, false
}

// usageWillAsk reports whether this review's after-report step will show the
// usage notice: a published version, no answer yet, and
// someone at a console (never in a scheduled review). The report then shows
// no usage line, so it does not say «at the end of the next scan» while the
// program is about to show it now.
func usageWillAsk(u *state.Usage, unattended bool) bool {
	return usageBuildMaySend() && usageNeedsNotice(u) && !unattended && runCanAsk()
}

// afterReportUsage is the usage step after a review's report:
// with someone at a console and no answer yet, it shows the notice and records
// «OK» or «Turn off»; then, with usage statistics on, it sends this review's
// package. Nothing is sent before «OK». It never fails the run and never changes the report. A build that is not a
// published version does neither (usageBuildMaySend).
func afterReportUsage(reportDir, lang string, canAskNow bool) {
	if !usageBuildMaySend() {
		return
	}
	stPath, err := state.StatePath()
	if err != nil {
		return
	}
	st, err := state.LoadState(stPath)
	if err != nil {
		return
	}
	if usageNeedsNotice(st.Usage) {
		if !canAskNow {
			return
		}
		cat, err := catalog.Load(lang)
		if err != nil {
			return
		}
		// On Windows the notice is the usage window, with «OK» and «Turn off»;
		// where there is none, or it could not be shown, it is shown in the
		// console, which reads «ok» or «off».
		var on, answered bool
		ans, finish := usageWindowHook(cat)
		if finish != nil {
			defer finish()
		}
		switch ans {
		case usageWindowYes:
			on, answered = true, true
		case usageWindowNo:
			on, answered = false, true
		case usageWindowLater:
			on, answered = false, false
		default:
			on, answered = askUsageNotice(runInput, os.Stdout, cat)
		}
		if !answered {
			// Closed or left without an answer: nothing recorded, nothing sent.
			fmt.Println(cat.Text(usageStateKey(st.Usage), nil))
			return
		}
		if err := decideUsage(&st, on, usageNow()); err != nil {
			slog.Warn("usage: answer", "err", err)
			return
		}
		if err := state.SaveState(stPath, st); err != nil {
			slog.Warn("usage: save answer", "err", err)
			return
		}
		fmt.Println(cat.Text(usageStateKey(st.Usage), nil))
	}
	if st.Usage == nil || !st.Usage.Enabled || lastUsageInput == nil {
		return
	}
	consent, err := spacenet.UsageConsentFromState(stPath)
	if err != nil {
		return
	}
	in := *lastUsageInput
	in.InstallID, in.Now = st.Usage.InstallID, usageNow()
	in.Channel = sendChannel(st, in.Channel)
	sendUsage(context.Background(), consent, report.DataDir(reportDir), in)
}

// sendUsage builds this review's package, keeps it in rosmarops-usage-last.json
// and sends it once, noting the result in the sends log. A package that does
// not build is not sent: the log says «failed».
func sendUsage(ctx context.Context, consent spacenet.UsageConsent, dataDir string, in usage.Input) string {
	logPath := filepath.Join(dataDir, SendsLogName)
	p, err := usage.Build(in)
	if err != nil {
		slog.Warn("usage: package not built; not sent", "err", err)
		appendSendLog(logPath, in.Now, usage.SendsLabel, 0, sendFailed)
		return sendFailed
	}
	body, err := usage.Marshal(p)
	if err != nil {
		appendSendLog(logPath, in.Now, usage.SendsLabel, 0, sendFailed)
		return sendFailed
	}
	writeUsageLast(dataDir, body)
	status, sendErr := sendUsageFn(ctx, consent, body)
	result := usageResultFor(status, sendErr)
	appendSendLog(logPath, in.Now, usage.SendsLabel, len(body), result)
	return result
}

// writeUsageLast keeps the package as it was sent (or tried), overwriting the
// previous one, in the reports' data folder (invariant 2).
func writeUsageLast(dataDir string, body []byte) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		slog.Warn("usage: data dir", "err", err)
		return
	}
	path := filepath.Join(dataDir, usage.LastFileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(body, '\n'), 0o600); err != nil {
		slog.Warn("usage: write last package", "err", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		slog.Warn("usage: write last package", "err", err)
	}
}

// usageResultFor maps the endpoint's status (0 on a network error) to a
// sends-log result. 204 is the app's success; nothing is retried.
func usageResultFor(status int, err error) string {
	switch {
	case err != nil:
		return sendDeferred
	case status == 204 || status == 200 || status == 201:
		return sendSent
	case status == 400:
		return sendBadRequest
	case status == 413:
		return sendTooLarge
	case status == 429 || status >= 500:
		return sendDeferred
	}
	return sendError
}

// usageInputOf is what a finished review gives the usage package; the install
// id and the day are added when it is sent.
func usageInputOf(v2 report.V2, spaceConnected bool, settings *platform.ClaudeSettingsScan, exe string) usage.Input {
	in := usage.Input{
		Version: version, OS: runtime.GOOS, Arch: runtime.GOARCH,
		Channel: usageChannel(exe), Status: v2.Status, Findings: map[string]int{},
		SpaceConnected: spaceConnected, PluginInstalled: ownPluginEnabled(settings),
	}
	for _, o := range v2.AgentsOverview {
		in.Agents = append(in.Agents, o.Product)
	}
	if s := v2.Index.Machine.Value; s != nil {
		n := *s
		in.Score = &n
	}
	if l := v2.Index.Machine.Letter; l != nil && l.Class != nil {
		in.Class = *l.Class
	}
	for _, f := range v2.Findings {
		in.Findings[f.Rule]++
	}
	return in
}

// usageChannel is how this copy was installed: the Microsoft Store's
// own package (winpkg.IdentityIsOwn, the same check the integrity uses), a Homebrew keg (brewCellar), or other.
func usageChannel(exe string) string {
	if runtime.GOOS == "windows" {
		if real, err := currentExe(); err == nil && winpkg.IdentityIsOwn(currentPackage(), real, os.Getenv("LOCALAPPDATA")) {
			return usage.ChannelStore
		}
		return usage.ChannelOther
	}
	if real, err := currentExe(); err == nil && brewCellar.MatchString(real) {
		return usage.ChannelHomebrew
	}
	if brewCellar.MatchString(exe) {
		return usage.ChannelHomebrew
	}
	return usage.ChannelOther
}

// sendChannel is the channel a package carries: "internal" on an
// installation marked as the RosmarOps team's, the real one otherwise.
func sendChannel(st state.State, real string) string {
	if st.UsageTeam {
		return usage.ChannelInternal
	}
	return real
}

// ownPluginEnabled reports RosmarOps's own Claude Code plugin enabled in the
// user or managed settings (OwnPluginEnabled).
func ownPluginEnabled(s *platform.ClaudeSettingsScan) bool {
	if s == nil {
		return false
	}
	files := append([]platform.ClaudeSettingsFile{}, s.Files...)
	for _, m := range s.Managed {
		files = append(files, m.Files...)
	}
	for _, f := range files {
		if f.OwnPluginEnabled {
			return true
		}
	}
	return false
}
