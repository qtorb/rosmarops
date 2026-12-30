package agentdirs

import (
	"os"
	"path/filepath"
	"testing"
)

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

// envOf is an environment with only vars set.
func envOf(vars map[string]string) Env {
	return func(k string) (string, bool) {
		v, ok := vars[k]
		return v, ok
	}
}

// detected maps each product detected to its configuration folder.
func detected(home string, env Env) map[string]string {
	out := map[string]string{}
	for _, p := range Detect(home, env) {
		out[p.Product] = p.ConfigDir
	}
	return out
}

// BV-88 N1: each agent is present only by its own markers.
func TestDetect(t *testing.T) {
	none := envOf(nil)
	for name, tc := range map[string]struct {
		setup func(t *testing.T, home string) Env
		want  map[string]string // product → configuration folder, relative to home
	}{
		"nothing": {func(*testing.T, string) Env { return none }, map[string]string{}},
		"codex config.toml": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, ".codex", "config.toml"))
			return none
		}, map[string]string{Codex: ".codex"}},
		"codex auth.json": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, ".codex", "auth.json"))
			return none
		}, map[string]string{Codex: ".codex"}},
		"codex folder alone": {func(t *testing.T, h string) Env {
			// CTO-16 §1 (BV-140): the .codex folder alone counts, even with no
			// config.toml or auth.json (the session may be in the OS keyring).
			touch(t, filepath.Join(h, ".codex", "history.jsonl"))
			return none
		}, map[string]string{Codex: ".codex"}},
		"CODEX_HOME": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, "ch", "config.toml"))
			touch(t, filepath.Join(h, ".codex", "config.toml")) // not Codex's folder any more
			return envOf(map[string]string{"CODEX_HOME": filepath.Join(h, "ch")})
		}, map[string]string{Codex: "ch"}},
		"CODEX_HOME not a folder": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, "ch"))
			touch(t, filepath.Join(h, ".codex", "auth.json"))
			return envOf(map[string]string{"CODEX_HOME": filepath.Join(h, "ch")})
		}, map[string]string{Codex: ".codex"}},
		"gemini CLI alone": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, ".gemini", "settings.json"))
			touch(t, filepath.Join(h, ".gemini", "GEMINI.md"))
			mkdir(t, filepath.Join(h, ".gemini", "config"))
			return none
		}, map[string]string{GeminiCLI: ".gemini"}}, // BV-193: a lone ~/.gemini is Gemini CLI's
		"antigravity-cli shared config": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, ".gemini", "config", "mcp_config.json"))
			return none
		}, map[string]string{AntigravityCLI: ".gemini"}},
		"antigravity-cli folder": {func(t *testing.T, h string) Env {
			mkdir(t, filepath.Join(h, ".gemini", "antigravity-cli"))
			return none
		}, map[string]string{AntigravityCLI: ".gemini"}},
		"antigravity app folder": {func(t *testing.T, h string) Env {
			mkdir(t, filepath.Join(h, ".gemini", "antigravity"))
			return none
		}, map[string]string{Antigravity: ".gemini"}},
		"copilot jetbrains": {func(t *testing.T, h string) Env {
			mkdir(t, filepath.Join(h, "local", "github-copilot", "intellij"))
			return envOf(map[string]string{"LOCALAPPDATA": filepath.Join(h, "local")})
		}, map[string]string{CopilotJetBrains: filepath.Join("local", "github-copilot")}},
		"antigravity a file, not a folder": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, ".gemini", "antigravity"))
			return none
		}, map[string]string{}},
		"antigravity IDE user folder": {func(t *testing.T, h string) Env {
			mkdir(t, filepath.Join(h, "roaming", "Antigravity", "User"))
			return envOf(map[string]string{"APPDATA": filepath.Join(h, "roaming")})
		}, map[string]string{Antigravity: ".gemini"}},
		"antigravity IDE folder without User": {func(t *testing.T, h string) Env {
			mkdir(t, filepath.Join(h, "roaming", "Antigravity"))
			return envOf(map[string]string{"APPDATA": filepath.Join(h, "roaming")})
		}, map[string]string{}},
		"hermes LOCALAPPDATA": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, "local", "hermes", "config.yaml"))
			return envOf(map[string]string{"LOCALAPPDATA": filepath.Join(h, "local")})
		}, map[string]string{Hermes: filepath.Join("local", "hermes")}},
		"hermes default local folder": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, "AppData", "Local", "hermes", "config.yaml"))
			return none
		}, map[string]string{Hermes: filepath.Join("AppData", "Local", "hermes")}},
		"hermes without config.yaml": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, "AppData", "Local", "hermes", ".env"))
			return none
		}, map[string]string{}},
		"HERMES_HOME": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, "hh", "config.yaml"))
			return envOf(map[string]string{"HERMES_HOME": filepath.Join(h, "hh")})
		}, map[string]string{Hermes: "hh"}},
		"HERMES_HOME not a folder": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, "hh"))
			touch(t, filepath.Join(h, "AppData", "Local", "hermes", "config.yaml"))
			return envOf(map[string]string{"HERMES_HOME": filepath.Join(h, "hh")})
		}, map[string]string{Hermes: filepath.Join("AppData", "Local", "hermes")}},
		"claude desktop": {func(t *testing.T, h string) Env {
			touch(t, filepath.Join(h, "roaming", "Claude", "claude_desktop_config.json"))
			return envOf(map[string]string{"APPDATA": filepath.Join(h, "roaming")})
		}, map[string]string{ClaudeDesktop: filepath.Join("roaming", "Claude")}},
		"claude desktop folder alone": {func(t *testing.T, h string) Env {
			mkdir(t, filepath.Join(h, "AppData", "Roaming", "Claude"))
			return none
		}, map[string]string{}},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			got := detected(home, tc.setup(t, home))
			if len(got) != len(tc.want) {
				t.Fatalf("detected %v, want %v", got, tc.want)
			}
			for product, rel := range tc.want {
				if got[product] != filepath.Join(home, rel) {
					t.Errorf("%s: folder %q, want %q", product, got[product], filepath.Join(home, rel))
				}
			}
		})
	}
	if Detect("", none) != nil {
		t.Error("no home: something detected")
	}
}

// BV-98 (decision 2026-10-28, macOS, M1a; LECTURA-101 §2): the macOS layout
// moves Hermes Agent to ~/.hermes and Claude Desktop, Antigravity's user
// folder, VS Code and Cline under ~/Library/Application Support; the
// variables are respected as on Windows, and %APPDATA% is not read.
func TestMacOSLayout(t *testing.T) {
	home := filepath.Join(t.TempDir(), "albert")
	lib := filepath.Join(home, "Library", "Application Support")
	env := envOf(map[string]string{"APPDATA": filepath.Join(home, "elsewhere"), "LOCALAPPDATA": filepath.Join(home, "elsewhere")})
	l := MacOSLayout
	for got, want := range map[string]string{
		l.HermesHome(home, env):         filepath.Join(home, ".hermes"),
		l.ClaudeDesktopDir(home, env):   filepath.Join(lib, "Claude"),
		l.AntigravityUserDir(home, env): filepath.Join(lib, "Antigravity", "User"),
		l.VSCodeUserDir(home, env):      filepath.Join(lib, "Code", "User"),
		l.ClineDir(home, env):           filepath.Join(lib, "Code", "User", "globalStorage", "saoudrizwan.claude-dev", "settings"),
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	custom := filepath.Join(home, "hh")
	mkdir(t, custom)
	if got := l.HermesHome(home, envOf(map[string]string{"HERMES_HOME": custom})); got != custom {
		t.Errorf("HERMES_HOME ignored: %q", got)
	}
	touch(t, filepath.Join(home, ".hermes", "config.yaml"))
	touch(t, filepath.Join(lib, "Claude", "claude_desktop_config.json"))
	mkdir(t, filepath.Join(lib, "Antigravity", "User"))
	got := detected(home, envOf(nil))
	if len(got) != 0 {
		t.Errorf("Windows layout detected %v in a macOS home", got)
	}
	mac := map[string]string{}
	for _, p := range l.Detect(home, env) {
		mac[p.Product] = p.ConfigDir
	}
	for product, want := range map[string]string{
		Hermes:        filepath.Join(home, ".hermes"),
		ClaudeDesktop: filepath.Join(lib, "Claude"),
		Antigravity:   filepath.Join(home, ".gemini"),
	} {
		if mac[product] != want {
			t.Errorf("%s = %q, want %q", product, mac[product], want)
		}
	}
	// The package-level functions keep the Windows layout.
	if HermesHome(home, env) != filepath.Join(home, "elsewhere", "hermes") {
		t.Errorf("HermesHome = %q, want the Windows layout", HermesHome(home, env))
	}
}

// Strix is detected by ~/.strix/bin/strix on every system; Shannon by
// ~/.shannon/config.toml on macOS and Linux only.
func TestDetectStrixShannon(t *testing.T) {
	for _, l := range []Layout{WindowsLayout, MacOSLayout, LinuxLayout} {
		home := t.TempDir()
		got := func() map[string]Present {
			out := map[string]Present{}
			for _, p := range l.Detect(home, func(string) (string, bool) { return "", false }) {
				out[p.Product] = p
			}
			return out
		}
		if d := got(); d[Strix].Product != "" || d[Shannon].Product != "" {
			t.Fatalf("%v: detected in an empty home: %+v", l, d)
		}
		for _, f := range []string{filepath.Join(".strix", "cli-config.json"), filepath.Join(".shannon", "config.toml"), filepath.Join(".strix", "bin", "strix")} {
			p := filepath.Join(home, f)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		d := got()
		if s := d[Strix]; s.ConfigDir != filepath.Join(home, ".strix") || s.Marker != filepath.Join(home, ".strix", "bin", "strix") {
			t.Errorf("%v: strix %+v", l, s)
		}
		if s, ok := d[Shannon]; ok == (l == WindowsLayout) || (ok && s.ConfigDir != filepath.Join(home, ".shannon")) {
			t.Errorf("%v: shannon %+v (present %v)", l, s, ok)
		}
		// strix.exe alone: present on Windows only.
		exe := t.TempDir()
		touch(t, filepath.Join(exe, ".strix", "bin", "strix.exe"))
		var found bool
		for _, p := range l.Detect(exe, func(string) (string, bool) { return "", false }) {
			if p.Product == Strix {
				found = p.Marker == filepath.Join(exe, ".strix", "bin", "strix.exe")
			}
		}
		if found != (l == WindowsLayout) {
			t.Errorf("%v: strix.exe detected %v", l, found)
		}
	}
}
