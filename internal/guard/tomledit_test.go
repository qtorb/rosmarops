package guard

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/rules"
)

// A config.toml as a person keeps it: comments, other keys, tables, a key of
// the same name inside a table, and Windows line endings in one variant.
const codexToml = `# My Codex settings. Do not lose this comment.
model = "gpt-5.5"   # the model
approval_policy = "on-request"

sandbox_mode = "danger-full-access"  # I was in a hurry

[sandbox_workspace_write]
network_access = false

[projects."/home/me/web"]
trust_level = "trusted"

[mcp_servers.docs]
command = "npx"
args = ["-y", "docs-server"]
env = { DOCS_TOKEN = "tok-GUARDFAKE0123456789" }

[profiles.fast]
sandbox_mode = "danger-full-access"
`

func codexPlan(h string) Plan {
	c, _ := tomlChange(rules.ActionCodexWorkspaceSandbox)
	return Plan{
		FindingID: "f_cx", Recipe: rules.ActionCodexWorkspaceSandbox, Agent: "Codex", Home: h,
		Path: filepath.Join(h, ".codex", "config.toml"), Change: c,
	}
}

func codexHome(t *testing.T, content string) (string, Plan) {
	t.Helper()
	h := t.TempDir()
	if err := os.MkdirAll(filepath.Join(h, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	p := codexPlan(h)
	if content != "" {
		write(t, p.Path, content)
	}
	return h, p
}

// The fix changes the one value and nothing else, byte for byte; the log
// keeps only that key's previous value; Undo puts the file back exactly.
func TestCodexFixChangesOnlyTheSandboxValue(t *testing.T) {
	for name, src := range map[string]string{
		"unix":    codexToml,
		"windows": strings.ReplaceAll(codexToml, "\n", "\r\n"),
		"literal": strings.Replace(codexToml, `sandbox_mode = "danger-full-access"  #`, `sandbox_mode = 'danger-full-access'  #`, 1),
		"tight":   strings.Replace(codexToml, `sandbox_mode = "danger-full-access"  # I was in a hurry`, `sandbox_mode="danger-full-access"`, 1),
	} {
		h, p := codexHome(t, src)
		now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
		pp, err := Prepare(p)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := pp.Commit(now); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, _ := os.ReadFile(p.Path)
		want := strings.Replace(src, "danger-full-access", "workspace-write", 1)
		if string(got) != want {
			t.Fatalf("%s: fixed file:\n%s\nwant:\n%s", name, got, want)
		}
		if !strings.Contains(string(got), "[profiles.fast]") || strings.Count(string(got), "danger-full-access") != 1 {
			t.Fatalf("%s: the key of the same name inside a table was touched:\n%s", name, got)
		}
		logRaw, err := os.ReadFile(filepath.Join(Dir(h), LogName))
		if err != nil {
			t.Fatal(err)
		}
		for _, leak := range []string{"tok-GUARDFAKE", "gpt-5.5", "docs-server", "trust_level", "hurry"} {
			if strings.Contains(string(logRaw), leak) {
				t.Fatalf("%s: the log holds another part of the file (%s):\n%s", name, leak, logRaw)
			}
		}
		if !strings.Contains(string(logRaw), `"key":"sandbox_mode"`) || !strings.Contains(string(logRaw), `"value":"danger-full-access"`) {
			t.Fatalf("%s: log:\n%s", name, logRaw)
		}
		// A second fix has nothing to do.
		again, err := Prepare(p)
		if err != nil || !again.none {
			t.Fatalf("%s: second fix: %+v, %v", name, again, err)
		}
		if err := Undo(p, now.Add(time.Minute)); err != nil {
			t.Fatalf("%s: undo: %v", name, err)
		}
		if back, _ := os.ReadFile(p.Path); string(back) != src {
			t.Fatalf("%s: undo not exact:\n%s", name, back)
		}
	}
}

// The fix never widens and never guesses: a value that is no longer the wide
// one, a missing key or file, and a file it cannot read back exactly are all
// left as they are.
func TestCodexFixRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      error
		none      bool
	}{
		{"already narrow", strings.Replace(codexToml, "danger-full-access\"  #", "workspace-write\"  #", 1), nil, true},
		{"narrower than the fix", strings.Replace(codexToml, "danger-full-access\"  #", "read-only\"  #", 1), ErrChanged, false},
		{"the key is gone", strings.Replace(codexToml, "sandbox_mode = \"danger-full-access\"  # I was in a hurry\n", "", 1), ErrChanged, false},
		{"no file", "", ErrChanged, false},
		{"a quoted key", strings.Replace(codexToml, "\nsandbox_mode = ", "\n\"sandbox_mode\" = ", 1), ErrFormat, false},
		{"not the TOML RosmarOps reads", codexToml + "\nnotes = \"\"\"\nlong\n\"\"\"\n", ErrFormat, false},
		{"not a string", strings.Replace(codexToml, "\"danger-full-access\"  #", "3  #", 1), ErrFormat, false},
		{"the key twice", "sandbox_mode = \"danger-full-access\"\n" + codexToml, ErrFormat, false},
	} {
		h, p := codexHome(t, tc.src)
		pp, err := Prepare(p)
		switch {
		case tc.none:
			if err != nil || !pp.none {
				t.Errorf("%s: %+v, %v", tc.name, pp, err)
			}
		case !errors.Is(err, tc.want):
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
		if got, rerr := os.ReadFile(p.Path); tc.src != "" && (rerr != nil || string(got) != tc.src) {
			t.Errorf("%s: the file changed", tc.name)
		}
		if _, err := os.Stat(Dir(h)); err == nil {
			t.Errorf("%s: a refusal wrote the log", tc.name)
		}
	}
}

// Undo only puts the wide value back while the key holds what the fix left,
// and only if the log's previous value is the one the recipe replaces.
func TestCodexUndoRefused(t *testing.T) {
	h, p := codexHome(t, codexToml)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	pp, err := Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := pp.Commit(now); err != nil {
		t.Fatal(err)
	}
	fixed, _ := os.ReadFile(p.Path)
	changed := strings.Replace(string(fixed), `"workspace-write"`, `"read-only"`, 1)
	write(t, p.Path, changed)
	if err := Undo(p, now.Add(time.Minute)); !errors.Is(err, ErrUndoChanged) {
		t.Fatalf("undo after a change: %v", err)
	}
	if got, _ := os.ReadFile(p.Path); string(got) != changed {
		t.Fatal("a refused undo changed the file")
	}
	// A log edited by hand cannot make Undo write another value.
	write(t, p.Path, string(fixed))
	logPath := filepath.Join(Dir(h), LogName)
	raw, _ := os.ReadFile(logPath)
	write(t, logPath, strings.Replace(string(raw), `"value":"danger-full-access"`, `"value":"anything"`, 1))
	if err := Undo(p, now.Add(time.Minute)); !errors.Is(err, ErrFormat) {
		t.Fatalf("undo with an edited log: %v", err)
	}
	if got, _ := os.ReadFile(p.Path); string(got) != string(fixed) {
		t.Fatal("a refused undo changed the file")
	}
}

// The plan takes the file, the key and both values from the code. The report
// only says that Codex's user file sets the wide value, by naming the key.
func TestCodexPlanFor(t *testing.T) {
	h := t.TempDir()
	user := filepath.Join(h, ".codex", "config.toml")
	env := func(string) string { return "" }
	f := rules.Finding{ID: "f_cx", Actions: []rules.Action{{Code: rules.ActionCodexWorkspaceSandbox, File: user, Key: "sandbox_mode"}}}
	f.Params.Agent = "Codex"
	p, err := PlanFor(f, h, env)
	if err != nil {
		t.Fatal(err)
	}
	if p.Path != user || p.Change.Key != "sandbox_mode" || p.Change.Value != "workspace-write" || p.Change.From != "danger-full-access" || p.Recipe != rules.ActionCodexWorkspaceSandbox {
		t.Fatalf("plan = %+v", p)
	}
	for name, a := range map[string]rules.Action{
		"told in words only":    {Code: rules.ActionCodexWorkspaceSandbox, File: user},
		"a project's file":      {Code: rules.ActionCodexWorkspaceSandbox, File: filepath.Join(h, "web", ".codex", "config.toml"), Key: "sandbox_mode"},
		"another key":           {Code: rules.ActionCodexWorkspaceSandbox, File: user, Key: "approval_policy"},
		"a profile of the user": {Code: rules.ActionCodexWorkspaceSandbox, File: filepath.Join(h, ".codex", "fast.config.toml"), Key: "sandbox_mode"},
	} {
		g := rules.Finding{ID: "f_y", Actions: []rules.Action{a}}
		if _, err := PlanFor(g, h, env); !errors.Is(err, ErrNoFix) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// CODEX_HOME moves the user settings.
	moved := filepath.Join(h, "cx")
	f.Actions[0].File = filepath.Join(moved, "config.toml")
	p, err = PlanFor(f, h, func(k string) string {
		if k == "CODEX_HOME" {
			return moved
		}
		return ""
	})
	if err != nil || p.Path != filepath.Join(moved, "config.toml") {
		t.Fatalf("CODEX_HOME: %+v, %v", p, err)
	}
}
