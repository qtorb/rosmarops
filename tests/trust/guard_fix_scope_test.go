package trust_test

// Trust test (CLAUDE.md invariant 2, «Fix with one click»): the real binary
// runs `rosmarops fix <finding>` in a pseudo-terminal and the person answers.
// It fails if anything is written when the answer is no; if a yes writes
// anything other than the recipe's settings file and ~/.rosmarops/guard/; if
// the write is not a new file in the same folder followed by a rename; if the
// log holds any other part of the file or the fake secret planted in its env;
// if a refusal (a link, a file changed while the person read the question, a
// managed or system file, JSONC) writes anything; or if Undo is not exact, or
// writes when the key changed after the fix.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

const guardFakeSecret = "sk-ant-api03-GUARDTRUSTFAKE0123456789abcdef"

// guardSettings is the person's Claude Code settings before any fix, with a
// fake key in env that must never reach ~/.rosmarops/guard/.
const guardSettings = `{
  "env": {
    "ANTHROPIC_API_KEY": "` + guardFakeSecret + `"
  },
  "permissions": {
    "allow": [
      "Bash(npm run test:*)"
    ]
  },
  "model": "opus"
}
`

// guardSandbox is a sandbox after a review, with the finding whose fix is an
// ask rule in ~/.claude/settings.json.
type guardSandbox struct {
	*sandbox
	settings string
	finding  rules.Finding
	recipe   string
	cat      catalog.Catalog
}

func newGuardSandbox(t *testing.T) *guardSandbox {
	t.Helper()
	s := newSandbox(t)
	settings := filepath.Join(s.home, ".claude", "settings.json")
	mustWrite(t, settings, guardSettings)
	s.runAll(t, nil)
	g := &guardSandbox{sandbox: s, settings: settings}
	g.finding, g.recipe = g.recipeFinding(t, nil)
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	g.cat = cat
	return g
}

// claudeRecipes are the recipes of Claude Code's user settings. Which one a
// finding's fix is depends on a tie between actions of equal weight, broken
// by the action's id, which holds the sandbox's random path: any of them.
var claudeRecipes = map[string]bool{
	rules.ActionAskEditRule: true, rules.ActionAskReadRule: true,
	rules.ActionBlockReadsOutside: true, rules.ActionManualDefaultMode: true,
}

// recipeFinding is a finding of the last review whose fix is a recipe of
// Claude Code's user settings, and the recipe.
func (g *guardSandbox) recipeFinding(t *testing.T, env guard.Env) (rules.Finding, string) {
	t.Helper()
	v, err := report.ReadV2(report.DataDir(report.DefaultReportDirIn(g.home)), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if env == nil {
		env = func(string) string { return "" }
	}
	for _, f := range v.Findings {
		if p, err := guard.PlanFor(f, g.home, env); err == nil && claudeRecipes[p.Recipe] {
			return f, p.Recipe
		}
	}
	t.Fatal("no finding with a recipe of Claude Code's settings in the review")
	return rules.Finding{}, ""
}

// changeKey changes, by hand, the key the recipe set: after it, Undo must
// refuse.
func changeKey(t *testing.T, recipe, fixed string) string {
	t.Helper()
	var out string
	switch recipe {
	case rules.ActionAskEditRule, rules.ActionAskReadRule:
		out = strings.Replace(fixed, `"ask": [`, `"ask": [`+"\n      \"Edit(//elsewhere)\",", 1)
	case rules.ActionBlockReadsOutside:
		out = strings.Replace(fixed, `"blockReadsOutsideWorkingDirectories": true`, `"blockReadsOutsideWorkingDirectories": false`, 1)
	case rules.ActionManualDefaultMode:
		out = strings.Replace(fixed, `"defaultMode": "default"`, `"defaultMode": "plan"`, 1)
	}
	if out == fixed {
		t.Fatalf("the %s key is not in the fixed file:\n%s", recipe, fixed)
	}
	return out
}

// fix runs `rosmarops fix` with args in a pseudo-terminal. When answer is not
// empty it waits for the question, calls beforeAnswer (if any) and types it.
func (g *guardSandbox) fix(t *testing.T, env []string, answer string, beforeAnswer func(), args ...string) string {
	t.Helper()
	master, slave, err := openPTY()
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	defer master.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, g.binary, append([]string{"fix", "--lang", "en"}, args...)...)
	cmd.Dir = g.work
	cmd.Env = append(append([]string{}, g.env...), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	if err := cmd.Start(); err != nil {
		slave.Close()
		t.Fatal(err)
	}
	slave.Close()
	var buf bytes.Buffer
	mu := make(chan struct{}, 1)
	mu <- struct{}{}
	done := make(chan struct{})
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := master.Read(b)
			if n > 0 {
				<-mu
				buf.Write(b[:n])
				mu <- struct{}{}
			}
			if err != nil {
				close(done)
				return
			}
		}
	}()
	read := func() string {
		<-mu
		defer func() { mu <- struct{}{} }()
		return buf.String()
	}
	if answer != "" {
		deadline := time.Now().Add(time.Minute)
		for !strings.Contains(read(), "[y/N]") {
			if time.Now().After(deadline) {
				t.Fatalf("no question; output:\n%s", read())
			}
			time.Sleep(20 * time.Millisecond)
		}
		if beforeAnswer != nil {
			beforeAnswer()
		}
		if _, err := master.Write([]byte(answer)); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmd.Wait(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("rosmarops fix: %v\n%s", err, read())
		}
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
	}
	return read()
}

func (g *guardSandbox) guardDir() string { return guard.Dir(g.home) }

// onlyChanged fails unless the paths changed between two snapshots are
// exactly want (the temporary file of an atomic write never remains).
func onlyChanged(t *testing.T, before, after map[string]entry, want ...string) {
	t.Helper()
	allowed := map[string]bool{}
	for _, w := range want {
		allowed[w] = true
	}
	seen := map[string]bool{}
	for _, change := range changedPaths(before, after) {
		_, path, _ := strings.Cut(change, ": ")
		if !allowed[path] {
			t.Errorf("unexpected write: %s", change)
		}
		seen[path] = true
	}
	for _, w := range want {
		if !seen[w] {
			t.Errorf("not written: %s", w)
		}
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestGuardFixScope(t *testing.T) {
	g := newGuardSandbox(t)
	id := g.finding.ID
	logPath := filepath.Join(g.guardDir(), guard.LogName)

	t.Run("no writes nothing", func(t *testing.T) {
		before := snapshot(t, g.root)
		out := g.fix(t, nil, "n\n", nil, id)
		want := "Change ~/.claude/settings.json so that Claude Code will " + strings.SplitN(g.cat.Text("guard.recipe."+g.recipe, nil), "{", 2)[0]
		if !strings.Contains(out, want) {
			t.Errorf("question not shown with the recipe's text:\n%s", out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("a «no» wrote:\n%s", strings.Join(changes, "\n"))
		}
	})

	t.Run("an unknown finding writes nothing", func(t *testing.T) {
		before := snapshot(t, g.root)
		out := g.fix(t, nil, "", nil, "f_0000000000000000")
		if want := g.cat.Text("guard.link.not_found", nil); !strings.Contains(out, want) {
			t.Errorf("no text %q:\n%s", want, out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("an unknown finding wrote:\n%s", strings.Join(changes, "\n"))
		}
	})

	t.Run("undo before any fix writes nothing", func(t *testing.T) {
		before := snapshot(t, g.root)
		out := g.fix(t, nil, "", nil, "--undo", id)
		if want := g.cat.Text("guard.undo.nothing", map[string]string{"id": id}); !strings.Contains(out, want) {
			t.Errorf("no text %q:\n%s", want, out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("an undo with nothing to undo wrote:\n%s", strings.Join(changes, "\n"))
		}
	})

	t.Run("yes writes only the recipe's file and the log, atomically", func(t *testing.T) {
		before := snapshot(t, g.root)
		trace, wrap := straceWrap(t)
		out := g.fixTraced(t, wrap, id)
		// This recipe keeps reads inside the project: it lowers the exposure
		// and the finding stays, so the answer is «Applied», never «Done».
		if !strings.Contains(out, g.cat.Text("guard.reduce.done.plain", nil)) {
			t.Errorf("no applied text:\n%s", out)
		}
		if strings.Contains(out, g.cat.Text("guard.fix.done", map[string]string{"agent": "Claude Code"})) {
			t.Errorf("«Done» for a change that does not remove the finding:\n%s", out)
		}
		// The first fix also creates the Guard folder.
		onlyChanged(t, before, snapshot(t, g.root), g.settings, logPath, g.guardDir())
		got := readFile(t, g.settings)
		if got == guardSettings || !strings.Contains(got, guardFakeSecret) || !strings.Contains(got, `"model": "opus"`) {
			t.Errorf("fixed settings:\n%s", got)
		}
		if trace != "" {
			checkAtomicWrite(t, trace, g.settings)
			checkTempMode(t, trace, g.settings, "0600")
		}
		// The log keeps no other part of the file, and never the key.
		log := readFile(t, logPath)
		for _, leak := range []string{guardFakeSecret, "opus", "npm run test"} {
			if strings.Contains(log, leak) {
				t.Errorf("the log holds %q:\n%s", leak, log)
			}
		}
		assertNoSecretUnder(t, g.guardDir(), guardFakeSecret)
	})

	t.Run("undo is exact", func(t *testing.T) {
		before := snapshot(t, g.root)
		out := g.fix(t, nil, "", nil, "--undo", id)
		if !strings.Contains(out, g.cat.Text("guard.fix.undone", nil)) {
			t.Errorf("no undone text:\n%s", out)
		}
		if got := readFile(t, g.settings); got != guardSettings {
			t.Errorf("undo is not exact:\n%s", got)
		}
		onlyChanged(t, before, snapshot(t, g.root), g.settings, logPath)
		assertNoSecretUnder(t, g.guardDir(), guardFakeSecret)
	})

	t.Run("undo refused when the key changed", func(t *testing.T) {
		g.fix(t, nil, "y\n", nil, id)
		changed := changeKey(t, g.recipe, readFile(t, g.settings))
		mustWrite(t, g.settings, changed)
		before := snapshot(t, g.root)
		out := g.fix(t, nil, "", nil, "--undo", id)
		if !strings.Contains(out, g.cat.Text("guard.undo.refused", nil)) {
			t.Errorf("no refusal text:\n%s", out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("a refused undo wrote:\n%s", strings.Join(changes, "\n"))
		}
		mustWrite(t, g.settings, guardSettings)
	})

	file := "~/.claude/settings.json"
	refusal := func(key string) string { return g.cat.Text(key, map[string]string{"file": file}) }

	t.Run("file changed while the question was shown", func(t *testing.T) {
		var before map[string]entry
		out := g.fix(t, nil, "y\n", func() {
			mustWrite(t, g.settings, guardSettings+"\n")
			before = snapshot(t, g.root)
		}, id)
		if !strings.Contains(out, refusal("guard.fix.refused.changed")) {
			t.Errorf("no refusal text:\n%s", out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("a refusal wrote:\n%s", strings.Join(changes, "\n"))
		}
		mustWrite(t, g.settings, guardSettings)
	})

	t.Run("jsonc", func(t *testing.T) {
		jsonc := strings.Replace(guardSettings, "{\n", "{\n  // mine\n", 1)
		mustWrite(t, g.settings, jsonc)
		before := snapshot(t, g.root)
		out := g.fix(t, nil, "", nil, id)
		if !strings.Contains(out, refusal("guard.fix.refused.format")) {
			t.Errorf("no refusal text:\n%s", out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("a refusal wrote:\n%s", strings.Join(changes, "\n"))
		}
		mustWrite(t, g.settings, guardSettings)
	})

	t.Run("link", func(t *testing.T) {
		real := filepath.Join(g.home, "dotfiles", "claude-settings.json")
		mustMkdir(t, filepath.Dir(real))
		mustWrite(t, real, guardSettings)
		if err := os.Remove(g.settings); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, g.settings); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t, g.root)
		out := g.fix(t, nil, "", nil, id)
		if !strings.Contains(out, refusal("guard.fix.refused.link")) {
			t.Errorf("no refusal text:\n%s", out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("a refusal wrote:\n%s", strings.Join(changes, "\n"))
		}
		if err := os.Remove(g.settings); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, g.settings, guardSettings)
	})

	t.Run("managed or system settings", func(t *testing.T) {
		// Claude Code's configuration folder outside the person's own folder,
		// as a system or company folder would be: the review names its
		// settings, and the fix refuses to touch them.
		sys := filepath.Join(g.root, "etc", "claude-code")
		mustMkdir(t, sys)
		sysSettings := filepath.Join(sys, "settings.json")
		mustWrite(t, sysSettings, guardSettings)
		env := []string{"CLAUDE_CONFIG_DIR=" + sys}
		run := exec.Command(g.binary, "run")
		run.Dir, run.Env = g.work, append(append([]string{}, g.env...), env...)
		if out, err := run.CombinedOutput(); err != nil {
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) {
				t.Fatalf("run: %v\n%s", err, out)
			}
		}
		f, _ := g.recipeFinding(t, func(k string) string {
			if k == "CLAUDE_CONFIG_DIR" {
				return sys
			}
			return ""
		})
		before := snapshot(t, g.root)
		out := g.fix(t, env, "", nil, f.ID)
		want := g.cat.Text("guard.fix.refused.outside_home", map[string]string{"file": guard.DisplayFile(sysSettings, g.home)})
		if !strings.Contains(out, want) {
			t.Errorf("no refusal text %q:\n%s", want, out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("a refusal wrote:\n%s", strings.Join(changes, "\n"))
		}
		if got := readFile(t, sysSettings); got != guardSettings {
			t.Errorf("system settings changed:\n%s", got)
		}
	})
}

// fixTraced is `rosmarops fix id` answered yes, under strace when wrap is set.
func (g *guardSandbox) fixTraced(t *testing.T, wrap []string, id string) string {
	t.Helper()
	if wrap == nil {
		return g.fix(t, nil, "y\n", nil, id)
	}
	orig := g.binary
	script := filepath.Join(t.TempDir(), "traced")
	mustWrite(t, script, "#!/bin/sh\nexec "+strings.Join(append(wrap, orig), " ")+` "$@"`+"\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	g.binary = script
	defer func() { g.binary = orig }()
	return g.fix(t, nil, "y\n", nil, id)
}

// straceWrap is the strace prefix that records file opens and renames, and
// the trace's path; both empty without strace (the atomic check is skipped).
func straceWrap(t *testing.T) (string, []string) {
	t.Helper()
	strace, err := exec.LookPath("strace")
	if err != nil {
		t.Log("strace not available: the atomic-write check is not executed")
		return "", nil
	}
	out := filepath.Join(t.TempDir(), "fix.strace")
	return out, []string{strace, "-f", "-qq", "-e", "trace=open,openat,creat,rename,renameat,renameat2,unlink,unlinkat,chmod,fchmodat", "-o", out}
}

// checkAtomicWrite fails if the settings file was opened for writing in place,
// or not replaced by a rename of a new file in its own folder.
func checkAtomicWrite(t *testing.T, trace, settings string) {
	t.Helper()
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	renamed := false
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, `"`+settings+`"`) && strings.Contains(line, "open") &&
			(strings.Contains(line, "O_WRONLY") || strings.Contains(line, "O_RDWR") || strings.Contains(line, "O_TRUNC")) {
			t.Errorf("settings opened for writing in place: %s", line)
		}
		if strings.Contains(line, "rename") && strings.HasSuffix(strings.SplitN(line, ", ", 4)[len(strings.SplitN(line, ", ", 4))-1], `"`+settings+`") = 0`) {
			if !strings.Contains(line, `"`+filepath.Dir(settings)+`/.settings.json.rosmarops-`) {
				t.Errorf("renamed from another folder: %s", line)
			}
			t.Logf("atomic write: %s", line)
			renamed = true
		}
	}
	if !renamed {
		t.Errorf("no rename onto %s in the trace:\n%s", settings, raw)
	}
}

// checkTempMode fails unless the temporary file of the atomic write was
// created, in the same openat, exclusively and with the original's mode
// (mode, as strace prints it), and never had its mode changed by name
// afterwards: the settings can hold keys, and the temporary file must never
// be readable by more accounts than the original, not even for an instant.
func checkTempMode(t *testing.T, trace, settings, mode string) {
	t.Helper()
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	prefix := `"` + filepath.Dir(settings) + `/.settings.json.rosmarops-`
	created := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.Contains(line, prefix) {
			continue
		}
		if strings.Contains(line, "chmod") {
			t.Errorf("the temporary file's mode was changed after it was created: %s", line)
		}
		if strings.Contains(line, "open") && strings.Contains(line, "O_CREAT") {
			created++
			if !strings.Contains(line, "O_EXCL") || !strings.Contains(line, ", "+mode+")") {
				t.Errorf("the temporary file was not created exclusively with mode %s: %s", mode, line)
			} else {
				t.Logf("temporary file: %s", line)
			}
		}
	}
	if created == 0 {
		t.Errorf("no creation of the temporary file in the trace:\n%s", raw)
	}
}

// assertNoSecretUnder fails if secret appears in any file under dir.
func assertNoSecretUnder(t *testing.T, dir, secret string) {
	t.Helper()
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		if bytes.Contains(b, []byte(secret)) {
			t.Errorf("%s holds the fake secret", p)
		}
		return nil
	})
}

// A review (console, scheduled, double click), session-check and statusline
// never write an agent's settings file or ~/.rosmarops/guard/: a fix runs only
// from `rosmarops fix` or the findings window. The existing
// no_writes_out_of_scope test keeps proving they write nothing outside the
// five destinations of invariant 2.
func TestGuardNeverFromReview(t *testing.T) {
	g := newGuardSandbox(t) // init, baseline, run, unattended, double click, session-check, statusline
	if _, err := os.Stat(g.guardDir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the review created %s (%v)", g.guardDir(), err)
	}
	if got := readFile(t, g.settings); got != guardSettings {
		t.Errorf("the review changed the agent's settings:\n%s", got)
	}
}
