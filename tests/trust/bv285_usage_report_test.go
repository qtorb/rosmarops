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

// The report does not say «nothing is sent until you choose OK» when the
// notice comes in this very review (as the problem list does). With someone at
// a terminal and no answer, the report has no usage line and the console shows
// the notice; Enter alone is no answer, so nothing is recorded or sent. A
// scheduled review cannot show it: its report says nothing is sent until OK,
// and the state stays without an answer.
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

	// At a terminal: the notice now, so no «until you choose OK» line. Enter
	// alone is no answer: nothing is recorded, and the notice comes back.
	home := usageHome(t, nil)
	out := runInPTY(t, &sandbox{work: home, env: env(home)}, []string{bin, "run", "--lang", "en"}, strings.Repeat("\n", 20))
	if !strings.Contains(out, title) || !strings.Contains(out, "rosmarops usage off") {
		t.Fatalf("the usage notice was not shown:\n%s", out)
	}
	if strings.Contains(page(home), pending) {
		t.Error("the report says nothing is sent until OK while it shows the notice in this review")
	}
	if u := load(home); u != nil {
		t.Errorf("Enter alone recorded %+v, want no answer", u)
	}

	// Scheduled: no notice, and the report says nothing is sent until OK.
	home = usageHome(t, nil)
	cmd := exec.Command(bin, "run", "--unattended", "--lang", "en")
	cmd.Dir, cmd.Env = home, env(home)
	_ = cmd.Run()
	if !strings.Contains(page(home), pending) {
		t.Error("a scheduled review's report lacks the «nothing is sent until OK» line")
	}
	if u := load(home); u != nil {
		t.Errorf("a scheduled review recorded %+v", u)
	}
}
