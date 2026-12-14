package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/spacenet"
	"github.com/qtorb/rosmarops/internal/state"
	"github.com/qtorb/rosmarops/internal/usage"
)

// usageTestHome is a HOME with a state whose usage answer is u, a review for
// the usage package, and the send seam counting calls.
func usageTestHome(t *testing.T, u *state.Usage, input string) (stPath string, sends *int) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	stPath, err := state.StatePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(stPath), 0o700); err != nil {
		t.Fatal(err)
	}
	st, err := state.DefaultState("0.15.0")
	if err != nil {
		t.Fatal(err)
	}
	st.Usage = u
	if err := state.SaveState(stPath, st); err != nil {
		t.Fatal(err)
	}
	n := 0
	prevSend, prevIn, prevLast, prevNow, prevVersion := sendUsageFn, runInput, lastUsageInput, usageNow, version
	t.Cleanup(func() {
		sendUsageFn, runInput, lastUsageInput, usageNow, version = prevSend, prevIn, prevLast, prevNow, prevVersion
	})
	version = "0.15.0" // a published version: only these ask and send
	sendUsageFn = func(context.Context, spacenet.UsageConsent, []byte) (int, error) { n++; return 204, nil }
	runInput = strings.NewReader(input)
	usageNow = func() time.Time { return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) }
	lastUsageInput = &usage.Input{Version: "0.15.0", OS: "linux", Arch: "amd64", Channel: usage.ChannelOther, Status: "green"}
	return stPath, &n
}

func loadUsage(t *testing.T, stPath string) *state.Usage {
	t.Helper()
	st, err := state.LoadState(stPath)
	if err != nil {
		t.Fatal(err)
	}
	return st.Usage
}

// Without a console (or with --unattended, which the caller turns into
// canAskNow false), nothing is asked and nothing is sent.
func TestUsageNoConsoleNoQuestionNoSend(t *testing.T) {
	stPath, sends := usageTestHome(t, nil, "y\n")
	afterReportUsage(t.TempDir(), "en", false)
	if u := loadUsage(t, stPath); u != nil || *sends != 0 {
		t.Errorf("without a console: usage %+v, %d sends", u, *sends)
	}
}

// An answer to an earlier text stands (BV-386): a «no» to text 1 or 2 stays
// off and sees no notice; a «yes» stays on and sends, even from a scheduled
// review.
func TestUsageEarlierAnswerStands(t *testing.T) {
	for _, tv := range []int{1, 2} {
		no := &state.Usage{Enabled: false, DecidedAt: "2026-01-01T00:00:00Z", TextVersion: tv, InstallID: "3b2c1d4e-5f60-4a7b-8c9d-0e1f2a3b4c5d"}
		stPath, sends := usageTestHome(t, no, "")
		afterReportUsage(t.TempDir(), "en", true)
		if u := loadUsage(t, stPath); *u != *no || *sends != 0 {
			t.Errorf("no to text %d: usage %+v, %d sends", tv, u, *sends)
		}
		yes := &state.Usage{Enabled: true, DecidedAt: "2026-11-01T00:00:00Z", TextVersion: tv, InstallID: "3b2c1d4e-5f60-4a7b-8c9d-0e1f2a3b4c5d"}
		stPath, sends = usageTestHome(t, yes, "")
		afterReportUsage(t.TempDir(), "en", false)
		if u := loadUsage(t, stPath); *u != *yes || *sends != 1 {
			t.Errorf("yes to text %d, scheduled: usage %+v, %d sends", tv, u, *sends)
		}
	}
}

// A new install id when usage goes from off to on; the same one while
// it stays on or goes off.
func TestUsageInstallIDOffToOn(t *testing.T) {
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	var st state.State
	if err := decideUsage(&st, false, now); err != nil {
		t.Fatal(err)
	}
	offID := st.Usage.InstallID
	if err := decideUsage(&st, true, now); err != nil {
		t.Fatal(err)
	}
	onID := st.Usage.InstallID
	if onID == offID || onID == "" {
		t.Errorf("off to on kept the id %q", onID)
	}
	_ = decideUsage(&st, true, now)
	if st.Usage.InstallID != onID {
		t.Error("on to on changed the id")
	}
	_ = decideUsage(&st, false, now)
	if st.Usage.InstallID != onID {
		t.Error("on to off changed the id")
	}
	_ = decideUsage(&st, true, now)
	if st.Usage.InstallID == onID {
		t.Error("off to on again kept the id")
	}
}

// `rosmarops usage`, `usage on` and `usage off` print the state's line; `on`
// shows the notice first and records it as shown, `off` keeps when it was.
func TestUsageCommand(t *testing.T) {
	stPath, _ := usageTestHome(t, nil, "")
	cat, _ := catalog.Load("en")
	run := func(args ...string) string {
		r, w, _ := os.Pipe()
		prev := os.Stdout
		os.Stdout = w
		err := runUsage(cli.Invocation{Flags: map[string]string{"lang": "en"}, Args: args})
		w.Close()
		os.Stdout = prev
		b, _ := io.ReadAll(r)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return strings.TrimSpace(string(b))
	}
	if got := run(); got != cat.Text("usage.state.pending", nil) {
		t.Errorf("no argument: %q", got)
	}
	got := run("on")
	u := loadUsage(t, stPath)
	if !strings.HasSuffix(got, cat.Text("usage.state.on", nil)) || !strings.HasPrefix(got, cat.Text("usage.notice.title", nil)) || !u.Enabled || u.NoticeShownAt != "2026-11-18T12:00:00Z" {
		t.Errorf("on: %q, usage %+v", got, u)
	}
	if got := run("off"); got != cat.Text("usage.state.off", nil) || loadUsage(t, stPath).Enabled || loadUsage(t, stPath).NoticeShownAt != u.NoticeShownAt {
		t.Errorf("off: %q, usage %+v", got, loadUsage(t, stPath))
	}
}
