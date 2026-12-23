package trust_test

// Trust test (CLAUDE.md invariant 2, «Fix with one click») for the recipe
// that writes Codex's user config.toml: the real binary reviews a computer
// where that file removes Codex's sandbox, the person fixes the finding in a
// pseudo-terminal, and the test fails if the question does not say the file
// and the change; if a «no» writes anything; if a «yes» writes anything other
// than that file and ~/.rosmarops/guard/; if any byte of the file changes
// other than the one value; if the log holds another part of the file or the
// fake secret planted in it; if Undo is not exact; or if the next review still
// offers the fix or still shows the finding.

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

const guardCodexSecret = "tok-GUARDCODEXFAKE0123456789abcdef"

// guardCodexConfig is the person's Codex settings before the fix: a comment,
// other keys, a server with a fake token and a profile with a key of the
// same name, none of which the fix may touch.
const guardCodexConfig = `# Codex, as I like it.
model = "gpt-5.5"
sandbox_mode = "danger-full-access"   # for the migration, put back later

[mcp_servers.docs]
command = "npx"
args = ["-y", "docs-server"]
env = { DOCS_TOKEN = "` + guardCodexSecret + `" }

[profiles.fast]
sandbox_mode = "danger-full-access"
`

// codexFixFinding is a finding of the last review whose fix is the Codex
// recipe, or false.
func codexFixFinding(t *testing.T, home string) (rules.Finding, bool) {
	t.Helper()
	v, err := report.ReadV2(report.DataDir(report.DefaultReportDirIn(home)), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range v.Findings {
		if p, err := guard.PlanFor(f, home, func(string) string { return "" }); err == nil && p.Recipe == rules.ActionCodexWorkspaceSandbox {
			return f, true
		}
	}
	return rules.Finding{}, false
}

func TestGuardFixCodexSandbox(t *testing.T) {
	s := newSandbox(t)
	config := filepath.Join(s.home, ".codex", "config.toml")
	mustWrite(t, config, guardCodexConfig)
	s.runAll(t, nil)
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	g := &guardSandbox{sandbox: s, cat: cat}
	f, ok := codexFixFinding(t, s.home)
	if !ok {
		t.Fatal("the review offers no fix for Codex's sandbox")
	}
	logPath := filepath.Join(g.guardDir(), guard.LogName)
	question := "Change ~/.codex/config.toml so that Codex will " + cat.Text("guard.recipe."+rules.ActionCodexWorkspaceSandbox, nil)

	before := snapshot(t, s.root)
	out := g.fix(t, nil, "n\n", nil, f.ID)
	if !strings.Contains(strings.Join(strings.Fields(out), " "), question) {
		t.Errorf("the question does not say the file and the change (%q):\n%s", question, out)
	}
	if changes := changedPaths(before, snapshot(t, s.root)); len(changes) > 0 {
		t.Fatalf("a «no» wrote:\n%s", strings.Join(changes, "\n"))
	}

	out = g.fix(t, nil, "y\n", nil, f.ID)
	onlyChanged(t, before, snapshot(t, s.root), config, g.guardDir(), logPath)
	fixed := readFile(t, config)
	if want := strings.Replace(guardCodexConfig, "danger-full-access", "workspace-write", 1); fixed != want {
		t.Fatalf("the fix changed more than the one value:\n%s\noutput:\n%s", fixed, out)
	}
	log := readFile(t, logPath)
	for _, leak := range []string{guardCodexSecret, "docs-server", "gpt-5.5", "migration"} {
		if strings.Contains(log, leak) {
			t.Errorf("the log holds another part of the file (%s):\n%s", leak, log)
		}
	}

	g.fix(t, nil, "", nil, "--undo", f.ID)
	if back := readFile(t, config); back != guardCodexConfig {
		t.Fatalf("undo not exact:\n%s", back)
	}

	// Fixed again, the next review reads the narrower sandbox: the fix is
	// not offered again.
	g.fix(t, nil, "y\n", nil, f.ID)
	if again := readFile(t, config); again != fixed {
		t.Fatalf("the second fix is not the first:\n%s", again)
	}
	rerun := exec.Command(s.binary, "run")
	rerun.Dir, rerun.Env = s.work, s.env
	_, _ = rerun.CombinedOutput() // a yellow or red review exits non-zero
	if again, ok := codexFixFinding(t, s.home); ok {
		t.Errorf("the next review still offers the fix (finding %s)", again.ID)
	}
	v, err := report.ReadV2(report.DataDir(report.DefaultReportDirIn(s.home)), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range v.Findings {
		if g.ID == f.ID {
			t.Errorf("the fixed finding (%s) is still in the next review", g.Rule)
		}
	}
}
