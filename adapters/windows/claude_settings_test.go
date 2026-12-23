package windows_test

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	windows "github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
)

func TestReadClaudeSettings_OnlyPermissionKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFile(t, path, `{
		"env": {"API_KEY": "sk-should-never-be-read"},
		"hooks": {"PreToolUse": []},
		"apiKeyHelper": "/bin/helper",
		"customHeadersHelper": "/bin/headers",
		"disableAutoMode": "disable",
		"permissions": {
			"allow": ["Bash(npm test)"], "ask": ["Bash(git push *)"], "deny": ["Read(./.env)"],
			"defaultMode": "acceptEdits",
			"disableBypassPermissionsMode": "disable",
			"disableAutoMode": "disable",
			"additionalDirectories": ["../docs"],
			"blockReadsOutsideWorkingDirectories": true
		}
	}`)
	f := windows.ReadClaudeSettings(path, platform.MCPScopeUser, "", "/cfg")
	if f.Status != platform.MCPSourceRead {
		t.Fatalf("status %q: %s", f.Status, f.Reason)
	}
	want := platform.ClaudePermissions{
		Allow: []string{"Bash(npm test)"}, Ask: []string{"Bash(git push *)"}, Deny: []string{"Read(./.env)"},
		DefaultMode: "acceptEdits", DisableBypassPermissionsMode: "disable",
		AdditionalDirectories: []string{"../docs"}, BlockReadsOutsideWorkingDirectories: true,
		DisableAutoMode: "disable", DisableAutoModePointer: "/disableAutoMode",
	}
	if !reflect.DeepEqual(f.Permissions, want) {
		t.Errorf("permissions:\n got %+v\nwant %+v", f.Permissions, want)
	}
	if f.ConfigDir != "/cfg" || f.Scope != platform.MCPScopeUser {
		t.Errorf("scope/config dir: %+v", f)
	}
}

func TestReadClaudeSettings_DisableAutoModeUnderPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFile(t, path, `{"permissions": {"disableAutoMode": "disable"}}`)
	p := windows.ReadClaudeSettings(path, platform.MCPScopeUser, "", "/cfg").Permissions
	if p.DisableAutoMode != "disable" || p.DisableAutoModePointer != "/permissions/disableAutoMode" {
		t.Errorf("got %q at %q", p.DisableAutoMode, p.DisableAutoModePointer)
	}
}

func TestReadClaudeSettings_Outcomes(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	writeFile(t, bad, `{"permissions": {"allow": "not a list"}}`)
	big := filepath.Join(dir, "big.json")
	writeFile(t, big, `{"x":"`+strings.Repeat("a", windows.MaxConfigBytes)+`"}`)
	empty := filepath.Join(dir, "empty.json")
	writeFile(t, empty, "  \n")

	cases := []struct {
		path   string
		status platform.MCPSourceStatus
		reason string
	}{
		{filepath.Join(dir, "absent.json"), platform.MCPSourceMissing, ""},
		{bad, platform.MCPSourceFailed, graph.ReasonParseError},
		{big, platform.MCPSourceFailed, graph.ReasonSizeLimitExceeded},
		{empty, platform.MCPSourceRead, ""},
		{dir, platform.MCPSourceFailed, graph.ReasonReadError},
	}
	for _, c := range cases {
		f := windows.ReadClaudeSettings(c.path, platform.MCPScopeUser, "", dir)
		if f.Status != c.status || (c.reason != "" && !strings.HasPrefix(f.Reason, c.reason+": ")) {
			t.Errorf("%s: got %q %q, want %q %q", filepath.Base(c.path), f.Status, f.Reason, c.status, c.reason)
		}
	}
}

func TestListClaudeSettings_LayersConfigDirAndTrust(t *testing.T) {
	e := newIdentityEnv(t)
	custom := filepath.Join(t.TempDir(), "claude-config")
	t.Setenv("CLAUDE_CONFIG_DIR", custom)
	writeFile(t, filepath.Join(custom, "settings.json"), `{"permissions": {"allow": ["Bash(ls)"]}}`)
	writeFile(t, filepath.Join(e.home, ".claude", "settings.json"), `{"permissions": {"allow": ["Bash(ignored)"]}}`)
	writeFile(t, filepath.Join(e.repoA, ".claude", "settings.json"), `{"permissions": {"allow": ["Bash(make)"]}}`)
	writeFile(t, filepath.Join(e.repoA, ".claude", "settings.local.json"), `{"permissions": {"deny": ["Read(x)"]}}`)
	writeFile(t, filepath.Join(e.home, ".claude.json"), `{"projects": {
		"`+filepath.ToSlash(e.repoA)+`": {"hasTrustDialogAccepted": true, "history": ["secret prompt"]},
		"`+filepath.ToSlash(e.repoB)+`": {"hasTrustDialogAccepted": false}
	}, "oauthAccount": {"emailAddress": "owner@example.com"}}`)

	scan, err := windows.New().ListClaudeSettings(context.Background(), []string{e.repoA, e.repoB})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]platform.ClaudeSettingsFile{}
	for _, f := range scan.Files {
		got[f.ConfigPath] = f
		if f.ConfigDir != custom {
			t.Errorf("%s: config dir %q, want CLAUDE_CONFIG_DIR", f.ConfigPath, f.ConfigDir)
		}
	}
	if len(scan.Files) != 6 {
		t.Errorf("files considered: got %d, want 6 (user + 2 per repo + the home folder's settings.local.json)", len(scan.Files))
	}
	// BV-232 §5: ~/.claude/settings.local.json (never under CLAUDE_CONFIG_DIR)
	// is the local settings of the home folder, which is not a project here.
	if h := got[filepath.Join(e.home, ".claude", "settings.local.json")]; h.Scope != platform.MCPScopeLocal || h.ScopePath != e.home || !h.HomeLocalOnly {
		t.Errorf("home settings.local.json: %+v", h)
	}
	user := got[filepath.Join(custom, "settings.json")]
	if user.Scope != platform.MCPScopeUser || !reflect.DeepEqual(user.Permissions.Allow, []string{"Bash(ls)"}) {
		t.Errorf("user settings must come from CLAUDE_CONFIG_DIR: %+v", user)
	}
	if _, read := got[filepath.Join(e.home, ".claude", "settings.json")]; read {
		t.Error("~/.claude/settings.json read although CLAUDE_CONFIG_DIR is set")
	}
	proj := got[filepath.Join(e.repoA, ".claude", "settings.json")]
	local := got[filepath.Join(e.repoA, ".claude", "settings.local.json")]
	if proj.Scope != platform.MCPScopeProject || proj.ScopePath != e.repoA || local.Scope != platform.MCPScopeLocal || local.ScopePath != e.repoA {
		t.Errorf("project/local: %+v / %+v", proj, local)
	}
	wantTrust := []platform.ProjectTrust{{Path: filepath.ToSlash(e.repoA), Accepted: true}, {Path: filepath.ToSlash(e.repoB), Accepted: false}}
	if !reflect.DeepEqual(scan.Trust, wantTrust) {
		t.Errorf("trust: got %+v, want %+v", scan.Trust, wantTrust)
	}
}

func TestListClaudeSettings_NoClaudeJSONMeansNoTrust(t *testing.T) {
	e := newIdentityEnv(t)
	scan, err := windows.New().ListClaudeSettings(context.Background(), []string{e.repoA})
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Trust) != 0 {
		t.Errorf("trust without ~/.claude.json: %+v", scan.Trust)
	}
	for _, f := range scan.Files {
		if f.Status != platform.MCPSourceMissing {
			t.Errorf("%s: %q", f.ConfigPath, f.Status)
		}
	}
}

// customHeadersHelper is a command Claude Code runs, like apiKeyHelper: its
// pointer is listed among the executables (a blank one is not), the command
// text is never kept, and in a project file a command that names a script
// inside the project resolves to that script.
func TestReadClaudeSettings_CustomHeadersHelperIsExecutable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFile(t, path, `{"apiKeyHelper": "echo KEY-MARKER", "customHeadersHelper": "echo HEADERS-MARKER"}`)
	f := windows.ReadClaudeSettings(path, platform.MCPScopeUser, "", "/cfg")
	if want := []string{"/apiKeyHelper", "/customHeadersHelper"}; !reflect.DeepEqual(f.Executables, want) {
		t.Errorf("executables: got %v, want %v", f.Executables, want)
	}
	if strings.Contains(fmt.Sprintf("%+v", f), "HEADERS-MARKER") {
		t.Error("the customHeadersHelper command text is kept")
	}

	writeFile(t, path, `{"customHeadersHelper": "   "}`)
	if f := windows.ReadClaudeSettings(path, platform.MCPScopeUser, "", "/cfg"); len(f.Executables) != 0 {
		t.Errorf("a blank customHeadersHelper is listed: %v", f.Executables)
	}

	root := t.TempDir()
	writeHookFile(t, filepath.Join(root, "scripts", "headers.js"), []byte("x"))
	pf := readProjectSettings(t, root, `{"customHeadersHelper": "node scripts/headers.js"}`)
	if len(pf.HookScripts) != 1 || pf.HookScripts[0].Pointer != "/customHeadersHelper" || pf.HookScripts[0].Path != "scripts/headers.js" {
		t.Errorf("project customHeadersHelper script: %+v", pf.HookScripts)
	}
}

// A settings file with rules on one parameter of an MCP tool, mixed with
// rules on whole tools and a badly formed one, is read whole: every rule
// reaches the graph builder as written, and the review goes on.
func TestReadClaudeSettings_MCPParameterRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFile(t, path, `{"permissions": {
		"allow": ["mcp__github"],
		"ask":   ["mcp__github__merge_pull_request(repo:acme*)", "mcp__github__push(branch:main"],
		"deny":  ["mcp__github__create_pull_request(repo:acme-private*)", "mcp__github__delete_repository"]
	}}`)
	file := windows.ReadClaudeSettings(path, platform.MCPScopeUser, "", "/cfg")
	if file.Status != platform.MCPSourceRead {
		t.Fatalf("status %q: %s", file.Status, file.Reason)
	}
	want := platform.ClaudePermissions{
		Allow: []string{"mcp__github"},
		Ask:   []string{"mcp__github__merge_pull_request(repo:acme*)", "mcp__github__push(branch:main"},
		Deny:  []string{"mcp__github__create_pull_request(repo:acme-private*)", "mcp__github__delete_repository"},
	}
	if !reflect.DeepEqual(file.Permissions, want) {
		t.Fatalf("permissions:\n got %+v\nwant %+v", file.Permissions, want)
	}
	frag, stats := graph.FromClaudeSettings(platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{file}}, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC))
	got := map[string]string{}
	for _, n := range frag.Nodes {
		if n.Kind == graph.KindCapability && n.Type == graph.CapInvokeMCPTool {
			got[n.Rule] = n.Approval + " " + n.TargetScope + " " + fmt.Sprint(n.InForce)
		}
	}
	wantCaps := map[string]string{
		"mcp__github":                    "allow mcp__github true",
		"mcp__github__delete_repository": "deny mcp__github__delete_repository true",
		"mcp__github__create_pull_request(repo:acme-private*)": "deny " + graph.ScopeMCPToolParameter + " true",
		"mcp__github__merge_pull_request(repo:acme*)":          "ask " + graph.ScopeMCPToolParameter + " true",
	}
	if !reflect.DeepEqual(got, wantCaps) {
		t.Errorf("capabilities:\n got %v\nwant %v", got, wantCaps)
	}
	if stats.Malformed != 1 {
		t.Errorf("malformed rules: %d, want 1", stats.Malformed)
	}
}
