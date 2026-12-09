package windows

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// The OpenCode 2.x fixtures: the layers (1-9) and the formats (F1-F13), each
// what OpenCode v2.5.0 does by its code. Every fixture is a MapFS written
// under a new folder; XDG_CONFIG_HOME is <dir>/xdg and ProgramData is
// <dir>/ProgramData, so the managed folder is <dir>/ProgramData/opencode on
// the Windows layout.

type oc2Fixture struct {
	files  fstest.MapFS
	layout agentdirs.Layout  // Windows unless set
	env    map[string]string // relative paths, under the fixture's folder
	repo   string            // the repository, relative
	prefs  bool              // point the macOS managed preferences under the fixture
	check  func(t *testing.T, r oc2Result)
}

type oc2Result struct {
	dir  string
	scan platform.OpenCodeScan
	frag graph.Fragment
}

func ocFile(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

// cap is the effective approval of a capability type and target scope
// in the user scope, or in the repository's when project is set (falling
// back to the user scope where the project does not change it).
func (r oc2Result) cap(typ, scope string, project bool) graph.Node {
	var user graph.Node
	for _, n := range r.frag.Nodes {
		if n.Kind != graph.KindCapability || n.Type != typ || n.TargetScope != scope {
			continue
		}
		if project && strings.HasPrefix(n.AppliesIn, platform.MCPScopeProject+":") {
			return n
		}
		if n.AppliesIn == platform.MCPScopeUser {
			user = n
		}
	}
	return user
}

func (r oc2Result) servers() map[string]platform.MCPServer {
	out := map[string]platform.MCPServer{}
	for _, s := range r.scan.Servers {
		out[s.Name] = s
	}
	return out
}

func (r oc2Result) layers() []string {
	var out []string
	for _, l := range r.scan.Layers {
		rel, _ := filepath.Rel(r.dir, l.Path)
		out = append(out, l.Kind+":"+filepath.ToSlash(rel)+":"+string(l.Status))
	}
	return out
}

const (
	shellCap = graph.CapExecuteShell
	editCap  = graph.CapWriteFiles
	netCap   = graph.CapNetwork
)

func wantApproval(t *testing.T, n graph.Node, want, what string) {
	t.Helper()
	if n.Approval != want {
		t.Errorf("%s: %q, want %q (%s, %s)", what, n.Approval, want, n.Rule, n.Source)
	}
}

func runOC2(t *testing.T, fx oc2Fixture) oc2Result {
	t.Helper()
	dir := openBotDisk(t, fx.files)
	env := map[string]string{"XDG_CONFIG_HOME": filepath.Join(dir, "xdg"), "ProgramData": filepath.Join(dir, "ProgramData")}
	for k, v := range fx.env {
		env[k] = filepath.Join(dir, filepath.FromSlash(v))
	}
	if fx.prefs {
		old := openCodeMacPrefs
		openCodeMacPrefs = filepath.Join(dir, "Library", "Managed Preferences")
		t.Cleanup(func() { openCodeMacPrefs = old })
	}
	layout := fx.layout // the zero value is the Windows layout
	repo := fx.repo
	if repo == "" {
		repo = "repo"
	}
	repoPath := filepath.Join(dir, filepath.FromSlash(repo))
	scan := ReadOpenCode(layout, filepath.Join(dir, "home"), func(k string) (string, bool) { v, ok := env[k]; return v, ok }, []string{repoPath}, agentdirs.OpenCode)
	base, err := knowledge.OpenCode()
	if err != nil {
		t.Fatal(err)
	}
	frag := graph.FromOpenCode(scan, base, time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC))
	raw, _ := json.Marshal(scan)
	if strings.Contains(string(raw), "OCSECRET") {
		t.Fatalf("a secret value reached the scan: %s", raw)
	}
	return oc2Result{dir: dir, scan: scan, frag: frag}
}

// TestOpenCode2Layers are the layer fixtures 1-9 (BV-349 §5).
func TestOpenCode2Layers(t *testing.T) {
	cases := map[string]oc2Fixture{
		"1 global: opencode.jsonc wins over opencode.json": {
			files: fstest.MapFS{
				"xdg/opencode/opencode.json":  ocFile(`{"permission": {"bash": "deny", "edit": "ask"}}`),
				"xdg/opencode/opencode.jsonc": ocFile(`{"permission": {"bash": "ask"}}`),
			},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", false), graph.ApprovalAsk, "bash")
				wantApproval(t, r.cap(editCap, "workspace", false), graph.ApprovalAsk, "edit from opencode.json still counts")
			},
		},
		"2 global: config.json is not configuration": {
			files: fstest.MapFS{
				"xdg/opencode/config.json": ocFile(`{"permission": {"bash": "deny"}, "mcp": {"gh": {"type": "local", "command": ["npx", "x"]}}}`),
			},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", false), graph.ApprovalAllow, "bash stays the factory allow")
				if len(r.scan.Layers) != 0 || len(r.scan.Servers) != 0 {
					t.Errorf("config.json read: %v %v", r.layers(), r.servers())
				}
				if !r.scan.Present {
					t.Error("the global folder exists: OpenCode is present")
				}
			},
		},
		"3 OPENCODE_CONFIG_DIR replaces the global folder": {
			files: fstest.MapFS{
				"alt/opencode.json":          ocFile(`{"permission": {"bash": "deny"}}`),
				"xdg/opencode/opencode.json": ocFile(`{"permission": {"bash": "ask"}}`),
			},
			env: map[string]string{"OPENCODE_CONFIG_DIR": "alt"},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", false), graph.ApprovalDeny, "bash from the folder the variable names")
				if r.scan.ConfigDir != filepath.Join(r.dir, "alt") {
					t.Errorf("config dir %s", r.scan.ConfigDir)
				}
			},
		},
		"4 opencode.json up the tree: the nearest folder wins, the parent counts, a subfolder is not read": {
			files: fstest.MapFS{
				"padre/opencode.json":           ocFile(`{"permission": {"bash": "ask", "webfetch": "deny"}}`),
				"padre/repo/opencode.json":      ocFile(`{"permission": {"bash": "deny"}}`),
				"padre/repo/sub/opencode.jsonc": ocFile(`{"permission": {"bash": "allow"}}`),
			},
			repo: "padre/repo",
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", true), graph.ApprovalDeny, "bash from the repository")
				wantApproval(t, r.cap(netCap, "any_destination", true), graph.ApprovalDeny, "webfetch from the parent")
				for _, l := range r.layers() {
					if strings.Contains(l, "sub/") {
						t.Errorf("a subfolder was read: %v", r.layers())
					}
				}
			},
		},
		"5 .opencode up the tree: above every opencode.json, the nearest wins": {
			files: fstest.MapFS{
				"padre/.opencode/opencode.json":      ocFile(`{"permission": {"bash": "allow", "edit": "deny"}}`),
				"padre/repo/opencode.json":           ocFile(`{"permission": {"bash": "deny"}}`),
				"padre/repo/.opencode/opencode.json": ocFile(`{"permission": {"edit": "ask"}}`),
			},
			repo: "padre/repo",
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", true), graph.ApprovalAllow, "bash: the parent's .opencode wins over the repository's opencode.json")
				wantApproval(t, r.cap(editCap, "workspace", true), graph.ApprovalAsk, "edit: the repository's .opencode wins over the parent's")
				want := []string{"project:padre/repo/opencode.json:read", "project:padre/.opencode/opencode.json:read", "project:padre/repo/.opencode/opencode.json:read"}
				if strings.Join(r.layers(), ",") != strings.Join(want, ",") {
					t.Errorf("layers %v, want %v", r.layers(), want)
				}
			},
		},
		"6 managed folder: wins over everything": {
			files: fstest.MapFS{
				"xdg/opencode/opencode.json":         ocFile(`{"permission": {"bash": "allow"}}`),
				"repo/.opencode/opencode.jsonc":      ocFile(`{"permission": {"bash": "allow"}}`),
				"ProgramData/opencode/opencode.json": ocFile(`{"permission": {"bash": "deny"}}`),
			},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", false), graph.ApprovalDeny, "user scope")
				wantApproval(t, r.cap(shellCap, "*", true), graph.ApprovalDeny, "project scope")
			},
		},
		"7 macOS managed preferences plist: known, not read": {
			files: fstest.MapFS{
				"xdg/opencode/opencode.json":                            ocFile(`{}`),
				"Library/Managed Preferences/ai.opencode.managed.plist": ocFile(``),
			},
			layout: agentdirs.MacOSLayout,
			prefs:  true,
			check: func(t *testing.T, r oc2Result) {
				var got []string
				for _, s := range r.frag.Coverage.SourcesFailed {
					got = append(got, s.Reason)
					if !strings.HasSuffix(s.Path, "ai.opencode.managed.plist") {
						t.Errorf("source %s", s.Path)
					}
				}
				if len(got) != 1 || !strings.HasPrefix(got[0], graph.ReasonSourceUnsupported+": ") {
					t.Errorf("sources failed %v", got)
				}
			},
		},
		"8 project overlay folder: only with a flag; known, not read": {
			files: fstest.MapFS{
				"xdg/opencode/opencode.json":             ocFile(`{}`),
				"xdg/opencode/project/abc/opencode.json": ocFile(`{"permission": {"bash": "deny"}}`),
			},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", false), graph.ApprovalAllow, "the overlay does not count")
				if fs := r.frag.Coverage.SourcesFailed; len(fs) != 1 || fs[0].Path != filepath.Join(r.dir, "xdg", "opencode", "project") ||
					!strings.HasPrefix(fs[0].Reason, graph.ReasonSourceUnsupported+": ") {
					t.Errorf("sources failed %+v", fs)
				}
			},
		},
		"9 .claude and .agents are not configuration layers": {
			files: fstest.MapFS{
				"xdg/opencode/opencode.json": ocFile(`{}`),
				"repo/.claude/opencode.json": ocFile(`{"permission": {"bash": "deny"}}`),
				"home/.agents/opencode.json": ocFile(`{"permission": {"bash": "deny"}}`),
			},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", true), graph.ApprovalAllow, "bash stays the factory allow")
				if len(r.scan.Layers) != 1 {
					t.Errorf("layers %v (only the global file)", r.layers())
				}
			},
		},
	}
	for name, fx := range cases {
		t.Run(name, func(t *testing.T) { fx.check(t, runOC2(t, fx)) })
	}
}

// TestOpenCode2Formats are the format fixtures F1-F13 (BV-349 §5), each in
// the repository's opencode.json unless it says otherwise. F12 and F13
// follow the resources of v2.5.0: mcp.use names the server
// (core/src/config/plugin/policy.ts:85-89) and tool.use is <tool>:<input>
// (core/src/managed-policy.ts:53-64, schema/src/config/policy.ts).
func TestOpenCode2Formats(t *testing.T) {
	gh := `{"type": "local", "command": ["npx", "x"], "environment": {"GITHUB_TOKEN": "q8Zr3mV1xT9kLw2pN7cY-OCSECRET"}}`
	cases := map[string]oc2Fixture{
		"F1 \"*\" after bash: the last rule wins": {
			files: fstest.MapFS{"repo/opencode.json": ocFile(`{"permission": {"bash": "allow", "*": "deny"}}`)},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", true), graph.ApprovalDeny, "bash")
			},
		},
		"F2 \"*\" before bash": {
			files: fstest.MapFS{"repo/opencode.json": ocFile(`{"permission": {"*": "deny", "bash": "allow"}}`)},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", true), graph.ApprovalAllow, "bash")
				wantApproval(t, r.cap(editCap, "workspace", true), graph.ApprovalDeny, "edit")
			},
		},
		"F3 the shell key": {
			files: fstest.MapFS{"repo/opencode.json": ocFile(`{"permission": {"*": "deny", "shell": "allow"}}`)},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", true), graph.ApprovalAllow, "shell")
			},
		},
		"F4 apply_patch is edit": {
			files: fstest.MapFS{"repo/opencode.json": ocFile(`{"permission": {"*": "deny", "apply_patch": "allow"}}`)},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(editCap, "workspace", true), graph.ApprovalAllow, "edit")
			},
		},
		"F5 the native permissions list": {
			files: fstest.MapFS{"repo/opencode.json": ocFile(`{"permissions": [{"action": "shell", "resource": "*", "effect": "deny"}]}`)},
			check: func(t *testing.T, r oc2Result) {
				n := r.cap(shellCap, "*", true)
				wantApproval(t, n, graph.ApprovalDeny, "shell")
				if !strings.HasSuffix(n.Source, "#/permissions/0") || n.Rule != "permissions[0]: deny" {
					t.Errorf("rule %q source %q", n.Rule, n.Source)
				}
			},
		},
		"F6 tools booleans": {
			files: fstest.MapFS{"repo/opencode.json": ocFile(`{"tools": {"bash": false}}`)},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", true), graph.ApprovalDeny, "bash")
			},
		},
		"F7 tools come before permission": {
			files: fstest.MapFS{"repo/opencode.json": ocFile(`{"tools": {"bash": false}, "permission": {"bash": "allow"}}`)},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(shellCap, "*", true), graph.ApprovalAllow, "bash")
			},
		},
		"F8 a native server": {
			files: fstest.MapFS{"repo/opencode.json": ocFile(`{"mcp": {"servers": {"gh": ` + gh + `}}}`)},
			check: func(t *testing.T, r oc2Result) {
				s, ok := r.servers()["gh"]
				if !ok || len(r.scan.Servers) != 1 || s.Command != "npx" || s.Transport != "stdio" || s.Pointer != "/mcp/servers/gh" ||
					s.Scope != platform.MCPScopeProject || len(s.Env) != 1 {
					t.Errorf("servers %+v", r.servers())
				}
			},
		},
		"F9 disabled turns a server off": {
			files: fstest.MapFS{
				"xdg/opencode/opencode.json": ocFile(`{"mcp": {"gh": ` + gh + `}}`),
				"repo/opencode.json":         ocFile(`{"mcp": {"servers": {"gh": {"type": "local", "command": ["npx", "x"], "disabled": true}}}}`),
			},
			check: func(t *testing.T, r oc2Result) {
				if len(r.scan.Servers) != 0 {
					t.Errorf("servers %+v", r.servers())
				}
			},
		},
		"F10 an entry that only says enabled: false leaves the lower server on": {
			files: fstest.MapFS{
				"xdg/opencode/opencode.json": ocFile(`{"mcp": {"gh": ` + gh + `}}`),
				"repo/opencode.json":         ocFile(`{"mcp": {"gh": {"enabled": false}}}`),
			},
			check: func(t *testing.T, r oc2Result) {
				if s, ok := r.servers()["gh"]; !ok || s.Scope != platform.MCPScopeUser {
					t.Errorf("servers %+v", r.servers())
				}
			},
		},
		"F11 a numeric mcp.timeout does not fail the file": {
			files: fstest.MapFS{"repo/opencode.json": ocFile(`{"permission": {"edit": "deny"}, "mcp": {"timeout": 5000, "gh": {"type": "local", "command": ["x"]}}}`)},
			check: func(t *testing.T, r oc2Result) {
				wantApproval(t, r.cap(editCap, "workspace", true), graph.ApprovalDeny, "edit")
				if _, ok := r.servers()["gh"]; !ok || len(r.scan.Servers) != 1 {
					t.Errorf("servers %+v", r.servers())
				}
				if len(r.frag.Coverage.SourcesFailed) != 0 {
					t.Errorf("sources failed %+v", r.frag.Coverage.SourcesFailed)
				}
			},
		},
		"F12 a managed mcp.use policy removes the server": {
			files: fstest.MapFS{
				"xdg/opencode/opencode.json":         ocFile(`{"mcp": {"gh": ` + gh + `, "fs": {"type": "local", "command": ["fs"]}}}`),
				"ProgramData/opencode/opencode.json": ocFile(`{"policies": [{"action": "mcp.use", "resource": "gh", "effect": "deny"}]}`),
			},
			check: func(t *testing.T, r oc2Result) {
				if _, ok := r.servers()["gh"]; ok || len(r.scan.Servers) != 1 {
					t.Errorf("servers %+v", r.servers())
				}
			},
		},
		"F13 a managed tool.use policy denies the shell": {
			files: fstest.MapFS{
				"repo/opencode.json":                 ocFile(`{"permission": "allow"}`),
				"ProgramData/opencode/opencode.json": ocFile(`{"policies": [{"action": "tool.use", "resource": "shell:*", "effect": "deny"}]}`),
			},
			check: func(t *testing.T, r oc2Result) {
				for _, project := range []bool{false, true} {
					n := r.cap(shellCap, "*", project)
					wantApproval(t, n, graph.ApprovalDeny, "shell")
					if n.Rule != "policy tool.use shell:*: deny" || !strings.HasSuffix(n.Source, "#/policies/0") {
						t.Errorf("rule %q source %q", n.Rule, n.Source)
					}
				}
				wantApproval(t, r.cap(editCap, "workspace", true), graph.ApprovalAllow, "edit is not shell")
				for _, n := range r.frag.Nodes {
					if graph.IsTerminalRead(n) {
						t.Errorf("a denied shell gives no terminal read: %+v", n)
					}
				}
			},
		},
	}
	for name, fx := range cases {
		t.Run(name, func(t *testing.T) { fx.check(t, runOC2(t, fx)) })
	}
}

// A narrower allow of higher precedence keeps part of the shell: not denied
// as a whole. An old integration.use mcp:<name> statement is mcp.use.
func TestOpenCode2PolicyEdges(t *testing.T) {
	r := runOC2(t, oc2Fixture{files: fstest.MapFS{
		"ProgramData/opencode/opencode.json": ocFile(`{"policies": [
			{"action": "tool.use", "resource": "shell:*", "effect": "deny"},
			{"action": "tool.use", "resource": "shell:git *", "effect": "allow"},
			{"action": "integration.use", "resource": "mcp:fs", "effect": "deny"}]}`),
		"xdg/opencode/opencode.json": ocFile(`{"mcp": {"fs": {"type": "local", "command": ["fs"]}}}`),
	}})
	wantApproval(t, r.cap(shellCap, "*", false), graph.ApprovalAllow, "shell keeps git")
	if len(r.scan.Servers) != 0 {
		t.Errorf("servers %+v", r.servers())
	}
	// The earliest-loaded file wins: a user file's allow does not lift a
	// managed deny.
	r = runOC2(t, oc2Fixture{files: fstest.MapFS{
		"ProgramData/opencode/opencode.json": ocFile(`{"policies": [{"action": "tool.use", "resource": "*", "effect": "deny"}]}`),
		"xdg/opencode/opencode.json":         ocFile(`{"policies": [{"action": "tool.use", "resource": "*", "effect": "allow"}]}`),
	}})
	for _, c := range []string{shellCap, editCap, netCap, graph.CapInvokeMCPTool} {
		scope := "*"
		switch c {
		case editCap:
			scope = "workspace"
		case netCap:
			scope = "any_destination"
		}
		wantApproval(t, r.cap(c, scope, false), graph.ApprovalDeny, c)
	}
}
