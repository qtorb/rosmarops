package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/spacenet"
	"github.com/qtorb/rosmarops/internal/state"
	"github.com/qtorb/rosmarops/internal/usage"
)

// Usage statistics on by default, after a notice: only «OK» sends. The cases
// of the decision, through afterReportUsage, the step after every review.

// captureStdout runs f with os.Stdout going to a pipe and returns what it
// printed.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = prev }()
	f()
	w.Close()
	b, _ := io.ReadAll(r)
	return string(b)
}

// No answer: the review with someone present shows the notice (in the
// console here, where there is no window); «OK» records usage statistics on,
// and only then is this review's summary sent.
func TestBV386NoAnswerNoticeThenOKSends(t *testing.T) {
	stPath, _ := usageTestHome(t, nil, "ok\n")
	cat, _ := catalog.Load("en")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stdout
	os.Stdout = w
	okBeforeSend, sends := false, 0
	sendUsageFn = func(_ context.Context, c spacenet.UsageConsent, _ []byte) (int, error) {
		sends++
		st, _ := state.LoadState(stPath)
		okBeforeSend = st.Usage != nil && st.Usage.Enabled
		return 204, nil
	}
	reports := t.TempDir()
	afterReportUsage(reports, "en", true)
	w.Close()
	os.Stdout = prev
	b, _ := io.ReadAll(r)
	out := string(b)
	title := strings.Index(out, cat.Text("usage.notice.title", nil))
	prompt := strings.Index(out, cat.Text("usage.notice.prompt", nil))
	on := strings.Index(out, cat.Text("usage.state.on", nil))
	if title < 0 || prompt < title || on < prompt || !strings.Contains(out, "rosmarops usage off") {
		t.Errorf("console: %q, want the notice, the prompt and then the «on» line", out)
	}
	u := loadUsage(t, stPath)
	if u == nil || !u.Enabled || u.TextVersion != usage.TextVersion || u.DecidedAt != "2026-11-18T12:00:00Z" || u.InstallID == "" {
		t.Fatalf("recorded %+v, want on, text 3, decided now and an install id", u)
	}
	if sends != 1 || !okBeforeSend {
		t.Errorf("%d sends, «OK» recorded before the send: %v", sends, okBeforeSend)
	}
	if _, err := os.Stat(filepath.Join(report.DataDir(reports), usage.LastFileName)); err != nil {
		t.Errorf("no %s: %v", usage.LastFileName, err)
	}
}

// The notice closed without an answer (the X, Esc, 10 minutes untouched, or
// Enter alone in the console): nothing is recorded, nothing is sent, and the
// notice comes back at the next review with someone present.
func TestBV386ClosedWithoutAnswerNoSend(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ans   usageWindowAnswer
		input string
	}{
		{"window closed", usageWindowLater, ""},
		{"console Enter", usageWindowNotShown, "\n"},
		{"console other", usageWindowNotShown, "yes\nsure\n"},
		{"console input ended", usageWindowNotShown, ""},
	} {
		stPath, sends := usageTestHome(t, nil, tc.input)
		opened := 0
		prevHook := usageWindowHook
		usageWindowHook = func(catalog.Catalog) (usageWindowAnswer, func()) { opened++; return tc.ans, nil }
		cat, _ := catalog.Load("en")
		out := captureStdout(t, func() { afterReportUsage(t.TempDir(), "en", true) })
		if u := loadUsage(t, stPath); u != nil || *sends != 0 || !strings.HasSuffix(strings.TrimSpace(out), cat.Text("usage.state.pending", nil)) {
			t.Errorf("%s: usage %+v, %d sends, printed %q", tc.name, u, *sends, out)
		}
		// The next review with someone present asks again.
		runInput = strings.NewReader(tc.input)
		captureStdout(t, func() { afterReportUsage(t.TempDir(), "en", true) })
		usageWindowHook = prevHook
		if opened != 2 || *sends != 0 {
			t.Errorf("%s: window asked %d times over two reviews, %d sends", tc.name, opened, *sends)
		}
		if _, err := spacenet.UsageConsentFromState(stPath); !errors.Is(err, spacenet.ErrNoUsageConsent) {
			t.Errorf("%s: consent %v, want ErrNoUsageConsent", tc.name, err)
		}
	}
}

// Without a console (a scheduled review, CI, a pipe), the notice is not shown
// and nothing is sent: the state stays without an answer, and the report's
// line says nothing is sent until «OK».
func TestBV386NoConsoleNoNoticeNoSend(t *testing.T) {
	stPath, sends := usageTestHome(t, nil, "")
	opened := 0
	prevHook := usageWindowHook
	t.Cleanup(func() { usageWindowHook = prevHook })
	usageWindowHook = func(catalog.Catalog) (usageWindowAnswer, func()) { opened++; return usageWindowYes, nil }
	out := captureStdout(t, func() { afterReportUsage(t.TempDir(), "en", false) })
	if u := loadUsage(t, stPath); u != nil || *sends != 0 || opened != 0 || out != "" {
		t.Errorf("without a console: usage %+v, %d sends, window opened %d times, printed %q", u, *sends, opened, out)
	}
	if got := usageStateKey(nil); got != "usage.state.pending" {
		t.Errorf("report line with no notice yet: %s, want usage.state.pending", got)
	}
	if usageWillAsk(nil, true) {
		t.Error("a scheduled review would show the notice")
	}
}

// A «no» given before stays off: no notice, no window, no send, the state
// untouched.
func TestBV386EarlierNoNoNoticeNoSend(t *testing.T) {
	for _, tv := range []int{1, 2, 3} {
		no := &state.Usage{Enabled: false, DecidedAt: "2026-11-23T10:00:00Z", TextVersion: tv, InstallID: "3b2c1d4e-5f60-4a7b-8c9d-0e1f2a3b4c5d"}
		stPath, sends := usageTestHome(t, no, "")
		opened := 0
		prevHook := usageWindowHook
		usageWindowHook = func(catalog.Catalog) (usageWindowAnswer, func()) { opened++; return usageWindowYes, nil }
		out := captureStdout(t, func() { afterReportUsage(t.TempDir(), "en", true) })
		usageWindowHook = prevHook
		if u := loadUsage(t, stPath); *u != *no || *sends != 0 || opened != 0 || out != "" {
			t.Errorf("no to text %d: usage %+v, %d sends, window %d, printed %q", tv, u, *sends, opened, out)
		}
	}
}

// «Turn off» in the notice: off, recorded, never asked again, and nothing
// sent then or at the next review, scheduled or not.
func TestBV386TurnOffNoSend(t *testing.T) {
	stPath, sends := usageTestHome(t, nil, "")
	prevHook := usageWindowHook
	t.Cleanup(func() { usageWindowHook = prevHook })
	usageWindowHook = func(catalog.Catalog) (usageWindowAnswer, func()) { return usageWindowNo, nil }
	afterReportUsage(t.TempDir(), "en", true)
	u := loadUsage(t, stPath)
	if u == nil || u.Enabled || u.DecidedAt == "" || u.TextVersion != usage.TextVersion || *sends != 0 {
		t.Fatalf("Turn off: usage %+v, %d sends", u, *sends)
	}
	opened := 0
	usageWindowHook = func(catalog.Catalog) (usageWindowAnswer, func()) { opened++; return usageWindowYes, nil }
	afterReportUsage(t.TempDir(), "en", true)
	afterReportUsage(t.TempDir(), "en", false)
	if *sends != 0 || opened != 0 {
		t.Errorf("after Turn off: %d sends, asked again %d times", *sends, opened)
	}
	if _, err := spacenet.UsageConsentFromState(stPath); !errors.Is(err, spacenet.ErrNoUsageConsent) {
		t.Errorf("consent after Turn off: %v, want ErrNoUsageConsent", err)
	}
}

// A build that is not a published version shows no notice and sends nothing,
// with no answer or with them on.
func TestBV386UnpublishedVersionNothing(t *testing.T) {
	on := &state.Usage{Enabled: true, DecidedAt: "2026-11-18T12:00:00Z", TextVersion: usage.TextVersion, InstallID: "3b2c1d4e-5f60-4a7b-8c9d-0e1f2a3b4c5d"}
	for _, u := range []*state.Usage{nil, on} {
		for _, v := range []string{"0.1.0-dev", "0.24.0-journeys.1"} {
			stPath, sends := usageTestHome(t, u, "")
			version = v
			opened := 0
			prevHook := usageWindowHook
			usageWindowHook = func(catalog.Catalog) (usageWindowAnswer, func()) { opened++; return usageWindowYes, nil }
			out := captureStdout(t, func() { afterReportUsage(t.TempDir(), "en", true) })
			usageWindowHook = prevHook
			if got := loadUsage(t, stPath); (u == nil) != (got == nil) || *sends != 0 || opened != 0 || out != "" {
				t.Errorf("%s, usage %+v: now %+v, %d sends, window %d, printed %q", v, u, got, *sends, opened, out)
			}
		}
	}
}
