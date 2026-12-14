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

// Usage statistics on by default, after a notice: the five cases of the
// decision, through afterReportUsage, the step after every review.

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

// No answer and no notice: the review with someone present shows the notice
// (in the console here, where there is no window), records it, and only then
// sends this review's summary.
func TestBV386NoAnswerNoticeThenSend(t *testing.T) {
	stPath, _ := usageTestHome(t, nil, "")
	cat, _ := catalog.Load("en")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stdout
	os.Stdout = w
	noticeBeforeSend, sends := false, 0
	sendUsageFn = func(_ context.Context, c spacenet.UsageConsent, _ []byte) (int, error) {
		sends++
		// The notice is already printed and recorded when the send happens.
		w.Sync()
		st, _ := state.LoadState(stPath)
		noticeBeforeSend = st.Usage != nil && st.Usage.NoticeShownAt != ""
		return 204, nil
	}
	reports := t.TempDir()
	afterReportUsage(reports, "en", true)
	w.Close()
	os.Stdout = prev
	b, _ := io.ReadAll(r)
	out := string(b)
	title := strings.Index(out, cat.Text("usage.notice.title", nil))
	on := strings.Index(out, cat.Text("usage.state.on", nil))
	if title < 0 || on < title || !strings.Contains(out, "rosmarops usage off") {
		t.Errorf("console: %q, want the notice and then the «on» line", out)
	}
	u := loadUsage(t, stPath)
	if u == nil || !u.Enabled || u.TextVersion != usage.TextVersion || u.NoticeShownAt != "2026-11-18T12:00:00Z" || u.InstallID == "" {
		t.Fatalf("recorded %+v, want on, text 3, the notice shown and an install id", u)
	}
	if sends != 1 || !noticeBeforeSend {
		t.Errorf("%d sends, notice recorded before the send: %v", sends, noticeBeforeSend)
	}
	if _, err := os.Stat(filepath.Join(report.DataDir(reports), usage.LastFileName)); err != nil {
		t.Errorf("no %s: %v", usage.LastFileName, err)
	}
}

// Without a console (a scheduled review, CI, a pipe), the notice is not shown
// and nothing is sent: the state stays without an answer, and the report's
// line says they are on but nothing is sent until the notice.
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

// «Turn off» in the notice: off, recorded with the notice shown, and nothing
// sent then or at the next review, scheduled or not.
func TestBV386TurnOffNoSend(t *testing.T) {
	stPath, sends := usageTestHome(t, nil, "")
	prevHook := usageWindowHook
	t.Cleanup(func() { usageWindowHook = prevHook })
	usageWindowHook = func(catalog.Catalog) (usageWindowAnswer, func()) { return usageWindowNo, nil }
	afterReportUsage(t.TempDir(), "en", true)
	u := loadUsage(t, stPath)
	if u == nil || u.Enabled || u.NoticeShownAt == "" || *sends != 0 {
		t.Fatalf("Turn off: usage %+v, %d sends", u, *sends)
	}
	afterReportUsage(t.TempDir(), "en", true)
	afterReportUsage(t.TempDir(), "en", false)
	if *sends != 0 {
		t.Errorf("after Turn off: %d sends", *sends)
	}
	if _, err := spacenet.UsageConsentFromState(stPath); !errors.Is(err, spacenet.ErrNoUsageConsent) {
		t.Errorf("consent after Turn off: %v, want ErrNoUsageConsent", err)
	}
}

// A build that is not a published version shows no notice and sends nothing,
// with no answer or with them on.
func TestBV386UnpublishedVersionNothing(t *testing.T) {
	on := &state.Usage{Enabled: true, DecidedAt: "2026-11-18T12:00:00Z", TextVersion: usage.TextVersion, InstallID: "3b2c1d4e-5f60-4a7b-8c9d-0e1f2a3b4c5d", NoticeShownAt: "2026-11-18T12:00:00Z"}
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

// The consent the network layer reads (invariant 1): on and the notice shown,
// or a «yes» to the earlier question, which showed the same list. On without
// the notice (a state nobody's program writes) is refused, and so is off.
func TestBV386ConsentNeedsTheNotice(t *testing.T) {
	id := "3b2c1d4e-5f60-4a7b-8c9d-0e1f2a3b4c5d"
	for _, tc := range []struct {
		name string
		u    *state.Usage
		ok   bool
	}{
		{"no answer", nil, false},
		{"notice shown, on", &state.Usage{Enabled: true, DecidedAt: "2026-12-15T10:00:00Z", TextVersion: 3, InstallID: id, NoticeShownAt: "2026-12-15T10:00:00Z"}, true},
		{"notice shown, off", &state.Usage{Enabled: false, DecidedAt: "2026-12-15T10:00:00Z", TextVersion: 3, InstallID: id, NoticeShownAt: "2026-12-15T10:00:00Z"}, false},
		{"on, text 3, no notice", &state.Usage{Enabled: true, DecidedAt: "2026-12-15T10:00:00Z", TextVersion: 3, InstallID: id}, false},
		{"yes to text 2", &state.Usage{Enabled: true, DecidedAt: "2026-11-23T10:00:00Z", TextVersion: 2, InstallID: id}, true},
		{"yes to text 1", &state.Usage{Enabled: true, DecidedAt: "2026-11-18T10:00:00Z", TextVersion: 1, InstallID: id}, true},
		{"no to text 2", &state.Usage{Enabled: false, DecidedAt: "2026-11-23T10:00:00Z", TextVersion: 2, InstallID: id}, false},
	} {
		stPath, _ := usageTestHome(t, tc.u, "")
		_, err := spacenet.UsageConsentFromState(stPath)
		if (err == nil) != tc.ok {
			t.Errorf("%s: consent error %v, want ok=%v", tc.name, err, tc.ok)
		}
	}
}

// The test computers' switch: with ROSMAROPS_USAGE_NOTICE_OFF=1 the notice,
// in the window or the console, counts as «Turn off»: shown, off, nothing sent.
func TestBV386NoticeOffSwitch(t *testing.T) {
	for _, ans := range []usageWindowAnswer{usageWindowYes, usageWindowLater, usageWindowNotShown} {
		stPath, sends := usageTestHome(t, nil, "")
		t.Setenv(usageNoticeOffEnv, "1")
		prevHook := usageWindowHook
		usageWindowHook = func(catalog.Catalog) (usageWindowAnswer, func()) { return ans, nil }
		captureStdout(t, func() { afterReportUsage(t.TempDir(), "en", true) })
		usageWindowHook = prevHook
		if u := loadUsage(t, stPath); u == nil || u.Enabled || u.NoticeShownAt == "" || *sends != 0 {
			t.Errorf("answer %v with the switch: usage %+v, %d sends", ans, u, *sends)
		}
	}
}
