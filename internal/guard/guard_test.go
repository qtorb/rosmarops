package guard

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/rules"
)

const fakeKey = "sk-ant-api03-GUARDFAKEKEY0123456789"

func home(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	if err := os.MkdirAll(filepath.Join(h, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	return h
}

func plan(h string) Plan {
	return Plan{
		FindingID: "f_1", Recipe: rules.ActionAskReadRule, Agent: "Claude Code", Home: h,
		Path:   filepath.Join(h, ".claude", "settings.json"),
		Change: Change{Key: "permissions.ask", Rules: []string{"Read(//" + strings.TrimPrefix(filepath.ToSlash(h), "/") + "/.env)"}},
	}
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFixAndUndoOnDisk(t *testing.T) {
	h := home(t)
	p := plan(h)
	src := strings.Replace(ccSettings, "sk-ant-api03-FAKEFAKEFAKEFAKEFAKEFAKE", fakeKey, 1)
	write(t, p.Path, src)
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	pp, err := Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := pp.Commit(now); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p.Path)
	if !strings.Contains(string(got), `"ask": [`) || !strings.Contains(string(got), fakeKey) {
		t.Fatalf("fixed file:\n%s", got)
	}
	logRaw, err := os.ReadFile(filepath.Join(Dir(h), LogName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(logRaw), fakeKey) || strings.Contains(string(logRaw), "opus") || strings.Contains(string(logRaw), "acceptEdits") {
		t.Fatalf("the log holds another part of the file:\n%s", logRaw)
	}
	if !HasFix(h, p.FindingID, p.Path) {
		t.Fatal("no fix in the log")
	}
	if err := Undo(p, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	back, _ := os.ReadFile(p.Path)
	if string(back) != src {
		t.Fatalf("undo is not exact:\n%s", back)
	}
	if HasFix(h, p.FindingID, p.Path) {
		t.Fatal("a fix still to undo after Undo")
	}
	if err := Undo(p, now.Add(2*time.Minute)); !errors.Is(err, ErrNoRecord) {
		t.Fatalf("second undo: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Dir(p.Path))
	for _, e := range entries {
		if e.Name() != "settings.json" {
			t.Errorf("left behind: %s", e.Name())
		}
	}
}

func TestUndoRefusedOnDisk(t *testing.T) {
	h := home(t)
	p := plan(h)
	p.Change = Change{Key: "permissions.defaultMode", Value: "default"}
	write(t, p.Path, ccSettings)
	pp, err := Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := pp.Commit(time.Now()); err != nil {
		t.Fatal(err)
	}
	fixed, _ := os.ReadFile(p.Path)
	changed := strings.Replace(string(fixed), `"defaultMode": "default"`, `"defaultMode": "plan"`, 1)
	write(t, p.Path, changed)
	logBefore, _ := os.ReadFile(filepath.Join(Dir(h), LogName))
	if err := Undo(p, time.Now()); !errors.Is(err, ErrUndoChanged) {
		t.Fatalf("err = %v", err)
	}
	if got, _ := os.ReadFile(p.Path); string(got) != changed {
		t.Fatal("a refused undo wrote the file")
	}
	if logAfter, _ := os.ReadFile(filepath.Join(Dir(h), LogName)); string(logAfter) != string(logBefore) {
		t.Fatal("a refused undo wrote the log")
	}
}

func TestRefusalsWriteNothing(t *testing.T) {
	t.Run("changed while reading", func(t *testing.T) {
		h := home(t)
		p := plan(h)
		write(t, p.Path, ccSettings)
		pp, err := Prepare(p)
		if err != nil {
			t.Fatal(err)
		}
		write(t, p.Path, ccSettings+" ")
		if err := pp.Commit(time.Now()); !errors.Is(err, ErrChanged) {
			t.Fatalf("err = %v", err)
		}
		assertUntouched(t, h, p.Path, ccSettings+" ")
	})
	t.Run("link", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symbolic links need a privilege on Windows")
		}
		h := home(t)
		p := plan(h)
		real := filepath.Join(h, "dotfiles.json")
		write(t, real, ccSettings)
		if err := os.Symlink(real, p.Path); err != nil {
			t.Fatal(err)
		}
		if _, err := Prepare(p); !errors.Is(err, ErrLink) {
			t.Fatalf("err = %v", err)
		}
		assertUntouched(t, h, real, ccSettings)
	})
	t.Run("jsonc", func(t *testing.T) {
		h := home(t)
		p := plan(h)
		src := "{\n  // mine\n  \"model\": \"opus\"\n}\n"
		write(t, p.Path, src)
		if _, err := Prepare(p); !errors.Is(err, ErrFormat) {
			t.Fatalf("err = %v", err)
		}
		assertUntouched(t, h, p.Path, src)
	})
	t.Run("managed names", func(t *testing.T) {
		h := home(t)
		for _, name := range []string{"managed-settings.json", "managed-mcp.json", filepath.Join("managed-settings.d", "10-a.json")} {
			p := plan(h)
			p.Path = filepath.Join(h, ".claude", name)
			_ = os.MkdirAll(filepath.Dir(p.Path), 0o700)
			write(t, p.Path, "{}")
			if _, err := Prepare(p); !errors.Is(err, ErrManaged) {
				t.Errorf("%s: err = %v", name, err)
			}
			assertUntouched(t, h, p.Path, "{}")
		}
	})
	t.Run("outside home", func(t *testing.T) {
		h := home(t)
		sys := t.TempDir()
		p := plan(h)
		p.Path = filepath.Join(sys, "settings.json")
		write(t, p.Path, "{}")
		if _, err := Prepare(p); !errors.Is(err, ErrOutsideHome) {
			t.Fatalf("err = %v", err)
		}
		assertUntouched(t, h, p.Path, "{}")
	})
}

func assertUntouched(t *testing.T, h, path, want string) {
	t.Helper()
	if got, _ := os.ReadFile(path); string(got) != want {
		t.Errorf("%s changed:\n%s", path, got)
	}
	if _, err := os.Stat(Dir(h)); err == nil {
		t.Errorf("a refusal created %s", Dir(h))
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".rosmarops-") {
			t.Errorf("a refusal left %s", e.Name())
		}
	}
}

func TestLogKeptFourHundredDays(t *testing.T) {
	h := home(t)
	p := plan(h)
	write(t, p.Path, "{}")
	old := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	pp, _ := Prepare(p)
	if err := pp.Commit(old); err != nil {
		t.Fatal(err)
	}
	if err := Prune(h, old.Add(399*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !HasFix(h, p.FindingID, p.Path) {
		t.Fatal("dropped before 400 days")
	}
	if err := Prune(h, old.Add(401*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if HasFix(h, p.FindingID, p.Path) {
		t.Fatal("kept after 400 days")
	}
}

func TestPlanForTakesFileAndValueFromTheCode(t *testing.T) {
	h := t.TempDir()
	settings := filepath.Join(h, ".claude", "settings.json")
	env := func(string) string { return "" }
	rule := "Read(//" + strings.TrimPrefix(filepath.ToSlash(filepath.Join(h, ".aws", "credentials")), "/") + ")"
	f := rules.Finding{ID: "f_x", Params: rules.Params{Agent: "Claude Code"}, Actions: []rules.Action{
		{Code: rules.ActionRemoveFromDisk},
		{Code: rules.ActionAskReadRule, File: settings, Key: "permissions.ask", Rules: []string{rule}, Completeness: rules.CompletenessPartial, Magnitude: 1},
	}}
	p, err := PlanFor(f, h, env)
	if err != nil {
		t.Fatal(err)
	}
	if p.Path != settings || p.Change.Key != "permissions.ask" || p.Recipe != rules.ActionAskReadRule {
		t.Fatalf("plan = %+v", p)
	}
	if runtime.GOOS != "windows" {
		if want := "~/.aws/credentials"; len(p.Targets) != 1 || p.Targets[0] != want {
			t.Fatalf("targets = %v", p.Targets)
		}
	}
	// A report that names another file, a project file or a bad rule has no fix.
	for _, a := range []rules.Action{
		{Code: rules.ActionAskReadRule, File: filepath.Join(h, "proj", ".claude", "settings.json"), Rules: []string{rule}},
		{Code: rules.ActionAskReadRule, File: settings, Rules: []string{"Bash(rm -rf /)"}},
		{Code: rules.ActionAskReadRule, File: settings, Rules: []string{"Read(//home/*)"}},
		{Code: rules.ActionRemoveFromDisk},
		{Code: rules.ActionCodexWorkspaceSandbox, File: filepath.Join(h, ".codex", "config.toml")},
	} {
		g := rules.Finding{ID: "f_y", Actions: []rules.Action{a}}
		if _, err := PlanFor(g, h, env); !errors.Is(err, ErrNoFix) {
			t.Errorf("%+v: err = %v", a, err)
		}
	}
	// CLAUDE_CONFIG_DIR moves the user settings.
	dir := filepath.Join(h, "cc")
	f.Actions[1].File = filepath.Join(dir, "settings.json")
	p, err = PlanFor(f, h, func(k string) string {
		if k == "CLAUDE_CONFIG_DIR" {
			return dir
		}
		return ""
	})
	if err != nil || p.Path != filepath.Join(dir, "settings.json") {
		t.Fatalf("plan = %+v, %v", p, err)
	}
	// The value is the code's, whatever the report says.
	m := rules.Finding{ID: "f_m", Actions: []rules.Action{{Code: rules.ActionManualDefaultMode, File: settings, Value: `{"permissions":{"defaultMode":"bypassPermissions"}}`}}}
	p, err = PlanFor(m, h, env)
	if err != nil || p.Change.Value != "default" {
		t.Fatalf("plan = %+v, %v", p, err)
	}
}

// A fix that is already in the file is not offered again: PlanFor still
// finds it, for Undo.
func TestOfferForRefusesAFixAlreadyInTheFile(t *testing.T) {
	h := t.TempDir()
	settings := filepath.Join(h, ".claude", "settings.json")
	env := func(string) string { return "" }
	rule := "Edit(//" + strings.TrimPrefix(filepath.ToSlash(filepath.Join(h, ".gemini", "settings.json")), "/") + ")"
	other := "Edit(//" + strings.TrimPrefix(filepath.ToSlash(filepath.Join(h, ".codex", "config.toml")), "/") + ")"
	f := rules.Finding{ID: "f_x", Params: rules.Params{Agent: "Claude Code"}, Actions: []rules.Action{
		{Code: rules.ActionAskEditRule, File: settings, Key: "permissions.ask", Rules: []string{rule, other}, Completeness: rules.CompletenessPartial, Magnitude: 1},
	}}
	if o, err := OfferFor(f, h, env); err != nil || !o.CanApply() {
		t.Fatalf("no settings file yet: the fix is offered: %+v, %v", o, err)
	}
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, settings, `{"permissions": {"ask": [`+strconvQuote(rule)+`]}}`+"\n")
	if o, err := OfferFor(f, h, env); err != nil || !o.CanApply() {
		t.Fatalf("one of the two rules is missing: the fix is offered: %+v, %v", o, err)
	}
	write(t, settings, `{"permissions": {"ask": [`+strconvQuote(rule)+`, `+strconvQuote(other)+`]}}`+"\n")
	if o, err := OfferFor(f, h, env); err != nil || o.Kind != OfferApplied || o.CanApply() {
		t.Fatalf("both rules are in the file and the fix was offered again: %+v, %v", o, err)
	}
	if _, err := PlanFor(f, h, env); err != nil {
		t.Fatalf("PlanFor must still find it, for Undo: %v", err)
	}
}

func strconvQuote(s string) string { return `"` + s + `"` }
