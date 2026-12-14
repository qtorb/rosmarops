package trust_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/state"
)

// The report does not say «nothing is sent until the notice» when the notice
// comes in this very review (BV-285, BV-386, as the problem list does). With
// someone at a terminal and no answer, the report has no usage line and the
// console shows the notice, which records it and turns usage statistics on;
// the send goes to the sandbox's dead proxy, so nothing leaves. A scheduled
// review cannot show it: its report says they are on but nothing is sent
// until the notice, and the state stays without an answer.
func TestUsageReportLineWhenAskedNow(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the pseudo-terminal is implemented for Linux")
	}
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	pending := cat.Text("usage.state.pending", nil)
	title := cat.Text("usage.notice.title", nil)
	bin := buildBin(t, "./cmd/rosmarops", publishedBuild)
	env := func(home string) []string {
		return append(os.Environ(), "HOME="+home, "USERPROFILE="+home,
			"HTTPS_PROXY="+sandboxDeadProxy, "https_proxy="+sandboxDeadProxy, "NO_PROXY=", "no_proxy=")
	}
	page := func(home string) string {
		raw, err := os.ReadFile(filepath.Join(report.DefaultReportDirIn(home), "report.en.html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	load := func(home string) *state.Usage {
		st, err := state.LoadState(filepath.Join(home, ".rosmarops", "state.json"))
		if err != nil {
			t.Fatal(err)
		}
		return st.Usage
	}

	// At a terminal: the notice now, so no «until the notice» line.
	home := usageHome(t, nil)
	out := runInPTY(t, &sandbox{work: home, env: env(home)}, []string{bin, "run", "--lang", "en"}, strings.Repeat("\n", 20))
	if !strings.Contains(out, title) || !strings.Contains(out, "rosmarops usage off") {
		t.Fatalf("the usage notice was not shown:\n%s", out)
	}
	if strings.Contains(page(home), pending) {
		t.Error("the report says nothing is sent until the notice while it shows it in this review")
	}
	if u := load(home); u == nil || !u.Enabled || u.NoticeShownAt == "" {
		t.Errorf("after the notice: %+v, want on with notice_shown_at", u)
	}

	// Scheduled: no notice, and the report says nothing is sent until it.
	home = usageHome(t, nil)
	cmd := exec.Command(bin, "run", "--unattended", "--lang", "en")
	cmd.Dir, cmd.Env = home, env(home)
	_ = cmd.Run()
	if !strings.Contains(page(home), pending) {
		t.Error("a scheduled review's report lacks the «nothing is sent until the notice» line")
	}
	if u := load(home); u != nil {
		t.Errorf("a scheduled review recorded %+v", u)
	}
}
