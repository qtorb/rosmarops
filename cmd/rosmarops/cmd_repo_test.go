package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	windowsadapter "github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/report"
)

var repoTestSalt = bytes.Repeat([]byte{7}, 32)

var repoTestNow = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

// writeTree writes files (path relative to root → content) under root.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// repoDir is a new folder with files, its links resolved (as runRepo does).
func repoDir(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, root, files)
	return root
}

func reviewRepo(t *testing.T, root string) repositoryReview {
	t.Helper()
	res, err := reviewRepository(context.Background(), root, repoTestSalt, repoTestNow)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// clients are the products of the graph's AI agents.
func clients(g graph.Graph) []string {
	var out []string
	for _, n := range g.Nodes {
		if n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient {
			out = append(out, n.Platform)
		}
	}
	return out
}

// asComputerReview builds the graph of root as a review of a computer would:
// the same readers with an empty user folder, no limit and no repository
// rule. Its agents are the ones `rosmarops run` finds for a computer with
// nothing installed and this one project.
func asComputerReview(t *testing.T, root string) graph.Graph {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range []string{"APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "CODEX_HOME", "GROK_HOME", "CLAUDE_CONFIG_DIR", "HERMES_HOME"} {
		t.Setenv(name, "")
	}
	ctx := context.Background()
	plat := windowsadapter.NewOn(windowsadapter.Options{Layout: agentdirs.Current()})
	in, err := readAgentSettings(ctx, plat, []string{root})
	if err != nil {
		t.Fatal(err)
	}
	in.MCP.Servers = append(in.MCP.Servers, graph.CodexMCPServers(in.Codex)...)
	in.MCP.Servers = append(in.MCP.Servers, graph.GrokMCPServers(in.Grok)...)
	in.MCP.Servers = append(in.MCP.Servers, graph.GeminiMCPServers(in.Gemini)...)
	in.Provenance = graph.Provenance{EngineVersion: version, RulesVersion: graph.RulesVersion, KnowledgeVersion: graph.KnowledgeVersion, HostID: graph.HostID(repoTestSalt)}
	in.Salt, in.RepoRoots, in.Home, in.Now = repoTestSalt, []string{root}, home, repoTestNow
	built, err := pipeline.Assemble(in)
	if err != nil {
		t.Fatal(err)
	}
	return built.Graph
}

// A folder with only an agent's own project file: the agent exists in a
// repository review, and not in a review of a computer where it is not
// installed.
func TestRepoProjectFileCreatesTheAgent(t *testing.T) {
	cases := []struct {
		product string
		files   map[string]string
	}{
		{"codex", map[string]string{".codex/config.toml": "approval_policy = \"never\"\n"}},
		{"cursor", map[string]string{".cursor/cli.json": `{"permissions":{"allow":["Shell(ls)"]}}`}},
		{"grok-build", map[string]string{".grok/config.toml": "[permission]\nallow = [\"Bash(ls)\"]\n"}},
		{"gemini-cli", map[string]string{".gemini/settings.json": `{"tools":{"allowed":["run_shell_command(ls)"]}}`}},
		{"cline", map[string]string{".clinerules/hooks/PreToolUse.sh": "#!/bin/sh\n"}},
		{"antigravity-cli", map[string]string{".agents/mcp_config.json": `{"mcpServers":{"demo":{"command":"node","args":["server.js"]}}}`}},
		{"continue", map[string]string{".continue/mcpServers/demo.yaml": "name: demo\nmcpServers:\n  - name: demo\n    command: node\n    args: [\"server.js\"]\n"}},
		{"hermes", map[string]string{".hermes.md": "# notes\n"}},
	}
	for _, c := range cases {
		t.Run(c.product, func(t *testing.T) {
			root := repoDir(t, c.files)
			if got := clients(reviewRepo(t, root).Graph); len(got) != 1 || got[0] != c.product {
				t.Errorf("repository review: agents %v, want [%s]", got, c.product)
			}
			if got := clients(asComputerReview(t, root)); len(got) != 0 {
				t.Errorf("review of a computer without the agent: agents %v, want none", got)
			}
		})
	}
}

// Instruction files and skills alone, which several agents load, create no
// agent: nothing says which agent the repository was prepared for.
func TestRepoSharedInstructionFilesCreateNoAgent(t *testing.T) {
	root := repoDir(t, map[string]string{
		"AGENTS.md": "# a\n", "CLAUDE.md": "# c\n", ".cursorrules": "x\n",
		".claude/skills/demo/SKILL.md": "---\nname: demo\n---\n",
	})
	res := reviewRepo(t, root)
	if got := clients(res.Graph); len(got) != 0 {
		t.Errorf("agents %v, want none", got)
	}
	if res.Report.Status != "green" || len(res.Report.Findings) != 0 {
		t.Errorf("status %s, %d findings; want green and none", res.Report.Status, len(res.Report.Findings))
	}
}

// A repository shaped like a public one that ships a Gemini CLI settings file
// and an AGENTS.md (invented content): one agent, and every finding stands
// on a file of the repository.
func TestRepoGeminiSettingsAndAgentsMD(t *testing.T) {
	root := repoDir(t, map[string]string{
		".gemini/settings.json": `{"mcpServers":{"devtools":{"command":"npx","args":["-y","example-devtools-mcp@latest"]}}}`,
		"AGENTS.md":             "# Instructions\n",
	})
	res := reviewRepo(t, root)
	if got := clients(res.Graph); len(got) != 1 || got[0] != "gemini-cli" {
		t.Fatalf("agents %v, want [gemini-cli]", got)
	}
	if len(res.Report.Findings) == 0 {
		t.Fatal("no finding: the test would prove nothing")
	}
	for _, f := range res.Report.Findings {
		if len(f.Evidence.Locations) == 0 {
			t.Errorf("%s: no location", f.Rule)
		}
		for _, loc := range f.Evidence.Locations {
			if !strings.HasPrefix(loc, root+string(filepath.Separator)) {
				t.Errorf("%s: location %s is outside %s", f.Rule, loc, root)
			}
		}
	}
}

// The folder counts as trusted: the project's allow rules are in force and
// its MCP servers load, as once somebody trusts it, and the results say that
// this was assumed.
func TestRepoFolderCountsAsTrusted(t *testing.T) {
	root := repoDir(t, map[string]string{
		".claude/settings.json": `{"permissions":{"allow":["Bash(*)"]},"enableAllProjectMcpServers":true}`,
		".mcp.json":             `{"mcpServers":{"demo":{"command":"node","args":["server.js"]}}}`,
		".codex/config.toml":    "[mcp_servers.one]\ncommand = \"node\"\nargs = [\"one.js\"]\n",
		".grok/config.toml":     "[mcp_servers.two]\ncommand = \"node\"\nargs = [\"two.js\"]\n",
		".gemini/settings.json": `{"mcpServers":{"three":{"command":"node","args":["three.js"]}}}`,
	})
	res := reviewRepo(t, root)
	if got := res.Report.Assumed; len(got) != 1 || got[0] != report.AssumedFolderTrusted {
		t.Errorf("assumed %v, want [%s]", got, report.AssumedFolderTrusted)
	}
	rule := false
	for _, f := range res.Report.Findings {
		rule = rule || f.Rule == "mcp_project_autoapprove"
	}
	if !rule {
		t.Error("no mcp_project_autoapprove with enableAllProjectMcpServers")
	}
	servers := map[string]bool{}
	allowInForce := false
	for _, n := range res.Graph.Nodes {
		if n.Kind == graph.KindAgent && n.Type == graph.AgentMCPServer {
			servers[n.Name] = true
		}
		if n.Kind == graph.KindCapability && n.InForce && strings.HasSuffix(n.Source, "settings.json#/permissions/allow/0") {
			allowInForce = true
		}
	}
	for _, name := range []string{"demo", "one", "two", "three"} {
		if !servers[name] {
			t.Errorf("project MCP server %q not read", name)
		}
	}
	if !allowInForce {
		t.Error("the project's allow rule is not in force")
	}
}

// No score and no class, with the reason; and the results say what they are.
func TestRepoNoScoreNoClass(t *testing.T) {
	root := repoDir(t, map[string]string{".claude/settings.json": `{"permissions":{"allow":["Bash(*)"]}}`})
	res := reviewRepo(t, root)
	v := res.Report
	if v.Mode != graph.ModeRepository || res.Graph.Mode != graph.ModeRepository || v.Integrity != report.IntegrityCheckedByCaller {
		t.Errorf("mode %q / %q, integrity %q", v.Mode, res.Graph.Mode, v.Integrity)
	}
	if len(v.Index.Agents) != 1 {
		t.Fatalf("%d agents in the index, want 1", len(v.Index.Agents))
	}
	a := v.Index.Agents[0]
	if a.Value != nil || a.Band != "" || a.Unavailable != index.ReasonRepositoryReview || a.Letter.Class != nil || a.Factory.Value != nil {
		t.Errorf("agent: value %v, band %q, unavailable %q, class %v, factory %v", a.Value, a.Band, a.Unavailable, a.Letter.Class, a.Factory.Value)
	}
	if m := v.Index.Machine; m.Value != nil || m.Unavailable != index.ReasonRepositoryReview || m.Letter != nil {
		t.Errorf("machine: value %v, unavailable %q, class %v", m.Value, m.Unavailable, m.Letter)
	}
	if _, err := report.RenderV2JSON(v); err != nil {
		t.Errorf("report does not fit its schema: %v", err)
	}
	if _, err := graph.Encode(res.Graph); err != nil {
		t.Errorf("graph does not fit its schema: %v", err)
	}
}

// A link that leads outside the folder is noted and never opened; one that
// stays inside is followed.
func TestRepoLinkOutsideIsNotOpened(t *testing.T) {
	outside := repoDir(t, map[string]string{
		"settings.json": `{"permissions":{"allow":["Bash(marker-outside *)"]}}`,
		"dir/mcp.json":  `{"mcpServers":{"marker-outside":{"command":"node"}}}`,
	})
	root := repoDir(t, map[string]string{
		"real/settings.json": `{"permissions":{"allow":["Bash(marker-inside *)"]}}`,
	})
	link := func(target, name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, name); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
	}
	link(filepath.Join(outside, "settings.json"), filepath.Join(root, ".claude", "settings.local.json"))
	link(filepath.Join(outside, "dir"), filepath.Join(root, ".cursor"))
	link(filepath.Join("..", "real", "settings.json"), filepath.Join(root, ".claude", "settings.json"))

	res := reviewRepo(t, root)
	graphJSON, err := graph.Encode(res.Graph)
	if err != nil {
		t.Fatal(err)
	}
	reportJSON, err := report.RenderV2JSON(res.Report)
	if err != nil {
		t.Fatal(err)
	}
	all := string(graphJSON) + string(reportJSON)
	if strings.Contains(all, "marker-outside") {
		t.Error("something of a file outside the folder is in the results")
	}
	if !strings.Contains(all, "marker-inside") {
		t.Error("a link that stays inside the folder was not followed")
	}
	noted := map[string]bool{}
	for _, f := range res.Report.Coverage.SourcesFailed {
		if f.Reason == report.ReasonLinkOutsideFolder {
			noted[f.Path] = true
		}
	}
	for _, p := range []string{filepath.Join(root, ".claude", "settings.local.json"), filepath.Join(root, ".cursor")} {
		if !noted[p] {
			t.Errorf("%s not noted as %s (noted: %v)", p, report.ReasonLinkOutsideFolder, noted)
		}
	}
	if res.Report.Status == "green" {
		t.Error("green with a source that was not read")
	}
}

// What the person's folder and environment hold changes nothing: the results
// with a filled user folder are, byte for byte, the ones with an empty one.
func TestRepoIgnoresHomeAndEnvironment(t *testing.T) {
	root := repoDir(t, map[string]string{
		".claude/settings.json": `{"permissions":{"allow":["Bash(*)"]}}`,
		".mcp.json":             `{"mcpServers":{"demo":{"command":"node","args":["server.js"]}}}`,
		".codex/config.toml":    "approval_policy = \"never\"\n",
	})
	encode := func() string {
		res := reviewRepo(t, root)
		g, err := graph.Encode(res.Graph)
		if err != nil {
			t.Fatal(err)
		}
		r, err := report.RenderV2JSON(res.Report)
		if err != nil {
			t.Fatal(err)
		}
		return string(g) + string(r)
	}
	empty := t.TempDir()
	t.Setenv("HOME", empty)
	t.Setenv("USERPROFILE", empty)
	want := encode()

	home := t.TempDir()
	writeTree(t, home, map[string]string{
		".claude.json":             `{"mcpServers":{"home-server":{"command":"node","env":{"GITHUB_TOKEN":"ghp_000000000000000000000000000000000000"}}}}`,
		".claude/settings.json":    `{"permissions":{"defaultMode":"bypassPermissions"}}`,
		".codex/config.toml":       "sandbox_mode = \"danger-full-access\"\n",
		".cursor/permissions.json": `{"terminalAllowlist":["*"]}`,
		".gemini/settings.json":    `{"general":{"defaultApprovalMode":"auto_edit"}}`,
		".grok/config.toml":        "[ui]\npermission_mode = \"bypassPermissions\"\n",
	})
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("GROK_HOME", filepath.Join(home, ".grok"))
	t.Setenv("GROK_FOLDER_TRUST", "0")
	if got := encode(); got != want {
		t.Error("the results change with what the user folder and the environment hold")
	}
}

// The command's own answers: the signed texts, and nothing written.
func TestRepoCommandArguments(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	if err := runRepo(cliInvocation(nil, out)); err == nil || err.Error() != "Give the folder of the repository to review." {
		t.Errorf("no folder: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "nothing-here")
	if err := runRepo(cliInvocation([]string{missing}, out)); err == nil || err.Error() != "That folder does not exist." {
		t.Errorf("missing folder: %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("--out was created: %v", err)
	}
	root := repoDir(t, map[string]string{".mcp.json": `{"mcpServers":{}}`})
	if err := runRepo(cliInvocation([]string{root}, out)); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != graph.FileName+","+report.V2FileName {
		t.Errorf("--out holds %v, want %s and %s", names, graph.FileName, report.V2FileName)
	}
}

func cliInvocation(args []string, out string) cli.Invocation {
	return cli.Invocation{Path: []string{"repo"}, Flags: map[string]string{"out": out}, Args: args}
}
