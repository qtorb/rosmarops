package integration_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/rules"
)

// surfacesRun writes the fake computer to a temporary home and reads it as
// the run does on Linux: Claude Code's ~/.claude.json and settings.json, its
// CLAUDE.md and skills, Codex and Grok Build CLI, and the memories and past
// conversations of every agent. Then it evaluates the rules.
func surfacesRun(t *testing.T, computer fstest.MapFS) (rules.Result, graph.Graph, string) {
	t.Helper()
	home := t.TempDir()
	if err := fs.WalkDir(computer, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(computer, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(home, p)), 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(home, p), b, 0o600)
	}); err != nil {
		t.Fatal(err)
	}
	env := agentdirs.Env(func(string) (string, bool) { return "", false })
	claudeDir := filepath.Join(home, ".claude")
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }

	var scan platform.MCPScan
	servers, src := windows.ReadClaudeJSON(filepath.Join(home, ".claude.json"))
	// ReadClaudeJSON names Claude Code's folder from the real home; here it
	// is the temporary one.
	src.ConfigDir = claudeDir
	for i := range servers {
		servers[i].ConfigDir = claudeDir
	}
	scan.Servers, scan.Sources = append(scan.Servers, servers...), append(scan.Sources, src)
	settings := platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{
		windows.ReadClaudeSettings(filepath.Join(claudeDir, "settings.json"), platform.MCPScopeUser, "", claudeDir),
	}}
	// Continue is detected and not evaluated: its folder makes it present.
	if p := filepath.Join(home, ".continue", "config.yaml"); exists(p) {
		scan.Sources = append(scan.Sources, platform.MCPSource{Platform: agentdirs.Continue, ConfigPath: p, ConfigDir: filepath.Dir(p), Status: platform.MCPSourceRead, LoadsMCP: true})
	}
	codex := windows.ReadCodex(home, env, nil, "")
	scan.Servers = append(scan.Servers, graph.CodexMCPServers(codex)...)
	grok := windows.ReadGrok(home, env, nil)
	scan.Servers = append(scan.Servers, graph.GrokMCPServers(grok)...)

	var instr platform.InstructionScan
	if p := filepath.Join(claudeDir, "CLAUDE.md"); exists(p) {
		instr.Files = append(instr.Files, platform.InstructionFile{Product: knowledge.ClaudeCodeProduct, ConfigDir: claudeDir, Path: p})
	}
	if p := filepath.Join(codex.ConfigDir, "AGENTS.md"); codex.Exists && exists(p) {
		instr.Files = append(instr.Files, platform.InstructionFile{Product: knowledge.CodexProduct, ConfigDir: codex.ConfigDir, Path: p})
	}
	var skills platform.SkillScan
	if p := filepath.Join(claudeDir, "skills", "notes", "SKILL.md"); exists(p) {
		skills.Instructions = append(skills.Instructions, platform.InstructionFile{Product: knowledge.ClaudeCodeProduct, ConfigDir: claudeDir, Path: p, Shared: true})
	}
	alwaysOn := windows.ReadAlwaysOn(agentdirs.LinuxLayout, home, claudeDir, nil, env, settings)

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	res, err := pipeline.Assemble(pipeline.Input{
		MCP: scan, Settings: settings, Codex: codex, Grok: grok,
		Instructions: instr, Skills: skills, AlwaysOn: alwaysOn,
		Provenance: graph.Provenance{EngineVersion: "0.25.0-test", RulesVersion: graph.RulesVersion, KnowledgeVersion: graph.KnowledgeVersion, HostID: graph.HostID(fmSalt)},
		Salt:       fmSalt, Home: home, Now: now,
	})
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	out := rules.Evaluate(rules.Input{Graph: res.Graph, Base: bases[knowledge.ClaudeCodeProduct], Bases: bases, Home: home, Now: now, Codex: codex, Grok: grok})
	return out, res.Graph, home
}

// surfaceOf is agent product's row of surface, failing when the agent is
// not evaluated.
func surfaceOf(t *testing.T, out rules.Result, product, surface string) rules.ContextSurface {
	t.Helper()
	for _, a := range out.AgentsOverview {
		if a.Product != product {
			continue
		}
		if !a.Evaluated {
			t.Fatalf("%s not evaluated", product)
		}
		if len(a.ContextSurfaces) != len(rules.AllSurfaces) {
			t.Fatalf("%s surfaces %+v", product, a.ContextSurfaces)
		}
		for _, s := range a.ContextSurfaces {
			if s.Surface == surface {
				return s
			}
		}
	}
	t.Fatalf("no %s row for %s", surface, product)
	return rules.ContextSurface{}
}

func writerKinds(s rules.ContextSurface) string {
	var ks []string
	for _, w := range s.Writers {
		k := w.Kind
		if w.AgentID != "" {
			k += ":" + w.AgentID
		}
		if w.Service != "" {
			k += ":" + w.Service
		}
		ks = append(ks, k)
	}
	return strings.Join(ks, ",")
}

func agentIDOf(t *testing.T, out rules.Result, product string) string {
	t.Helper()
	for _, a := range out.AgentsOverview {
		if a.Product == product {
			return a.AgentID
		}
	}
	t.Fatalf("no agent %s", product)
	return ""
}

const (
	claudeOnly    = `{"mcpServers": {}}`
	codexOpen     = "sandbox_mode = \"danger-full-access\"\napproval_policy = \"never\"\n"
	codexNoSearch = "web_search = \"disabled\"\n"
)

func TestSurfaceInstructions(t *testing.T) {
	t.Run("only Claude Code: only you", func(t *testing.T) {
		out, _, _ := surfacesRun(t, fstest.MapFS{
			".claude.json":      {Data: []byte(claudeOnly)},
			".claude/CLAUDE.md": {Data: []byte("# notes")},
		})
		s := surfaceOf(t, out, knowledge.ClaudeCodeProduct, rules.SurfaceInstructions)
		if s.Reads != rules.ReadsYes || writerKinds(s) != rules.WriterYou {
			t.Errorf("row %+v", s)
		}
	})
	t.Run("Codex with full access writes them too", func(t *testing.T) {
		out, _, _ := surfacesRun(t, fstest.MapFS{
			".claude.json":       {Data: []byte(claudeOnly)},
			".claude/CLAUDE.md":  {Data: []byte("# notes")},
			".codex/config.toml": {Data: []byte(codexOpen)},
		})
		s := surfaceOf(t, out, knowledge.ClaudeCodeProduct, rules.SurfaceInstructions)
		codex := agentIDOf(t, out, knowledge.CodexProduct)
		if s.Reads != rules.ReadsYes || writerKinds(s) != rules.WriterAgent+":"+codex || len(s.FindingIDs) == 0 {
			t.Errorf("row %+v", s)
		}
	})
	t.Run("no file: it reads none", func(t *testing.T) {
		out, _, _ := surfacesRun(t, fstest.MapFS{".claude.json": {Data: []byte(claudeOnly)}})
		s := surfaceOf(t, out, knowledge.ClaudeCodeProduct, rules.SurfaceInstructions)
		if s.Reads != rules.ReadsNo || len(s.Writers) != 0 {
			t.Errorf("row %+v", s)
		}
	})
}

func TestSurfaceSkills(t *testing.T) {
	out, _, _ := surfacesRun(t, fstest.MapFS{
		".claude.json":                  {Data: []byte(claudeOnly)},
		".claude/skills/notes/SKILL.md": {Data: []byte("---\nname: notes\n---\n")},
		".codex/config.toml":            {Data: []byte(codexOpen)},
	})
	s := surfaceOf(t, out, knowledge.ClaudeCodeProduct, rules.SurfaceSkills)
	if s.Reads != rules.ReadsYes || !strings.HasPrefix(writerKinds(s), rules.WriterAgent+":") {
		t.Errorf("row %+v", s)
	}
	if i := surfaceOf(t, out, knowledge.ClaudeCodeProduct, rules.SurfaceInstructions); i.Reads != rules.ReadsNo {
		t.Errorf("a skill counted as instructions: %+v", i)
	}
}

func TestSurfaceMemory(t *testing.T) {
	out, _, _ := surfacesRun(t, fstest.MapFS{
		".claude.json": {Data: []byte(claudeOnly)},
		".claude/projects/-home-me-app/memory/MEMORY.md": {Data: []byte("remember")},
	})
	s := surfaceOf(t, out, knowledge.ClaudeCodeProduct, rules.SurfaceMemory)
	if s.Reads != rules.ReadsYes || writerKinds(s) != rules.WriterYou {
		t.Errorf("row %+v", s)
	}
}

func TestSurfaceHistory(t *testing.T) {
	t.Run("Claude Code: on resume, only you", func(t *testing.T) {
		out, g, _ := surfacesRun(t, fstest.MapFS{
			".claude.json": {Data: []byte(claudeOnly)},
			".claude/projects/-home-me-app/0b7e.jsonl": {Data: []byte(`{"type":"user"}` + "\n")},
		})
		s := surfaceOf(t, out, knowledge.ClaudeCodeProduct, rules.SurfaceHistory)
		if s.Reads != rules.ReadsResume || writerKinds(s) != rules.WriterYou {
			t.Errorf("row %+v", s)
		}
		var n int
		for _, node := range g.Nodes {
			if node.Type == graph.ResourceAgentHistory {
				n++
				if node.FileCount == nil || *node.FileCount != 1 {
					t.Errorf("history node %+v", node)
				}
			}
		}
		if n != 1 {
			t.Errorf("%d history nodes", n)
		}
	})
	// Grok Build CLI continues Claude Code's and Codex's conversations by
	// default: their owners show as writers on its row, and reading them adds
	// no finding (turning Codex's off changes the writers, not the findings).
	grokComputer := func(grokConfig string) fstest.MapFS {
		return fstest.MapFS{
			".claude.json": {Data: []byte(claudeOnly)},
			".claude/projects/-home-me-app/0b7e.jsonl":   {Data: []byte("{}\n")},
			".codex/config.toml":                         {Data: []byte("model = \"gpt-5\"\n")},
			".codex/sessions/2026/12/14/rollout-1.jsonl": {Data: []byte("{}\n")},
			".grok/config.toml":                          {Data: []byte(grokConfig)},
			".grok/sessions/home-me/s1/updates.jsonl":    {Data: []byte("{}\n")},
		}
	}
	on, _, _ := surfacesRun(t, grokComputer(""))
	off, _, _ := surfacesRun(t, grokComputer("[compat.codex]\nsessions = false\n"))
	writers := func(out rules.Result) (map[string]bool, rules.ContextSurface) {
		s := surfaceOf(t, out, knowledge.GrokBuildProduct, rules.SurfaceHistory)
		got := map[string]bool{}
		for _, w := range s.Writers {
			got[w.AgentID] = true
		}
		return got, s
	}
	gotOn, sOn := writers(on)
	if sOn.Reads != rules.ReadsResume || !gotOn[agentIDOf(t, on, knowledge.ClaudeCodeProduct)] || !gotOn[agentIDOf(t, on, knowledge.CodexProduct)] {
		t.Errorf("sessions on: %+v", sOn)
	}
	gotOff, sOff := writers(off)
	if gotOff[agentIDOf(t, off, knowledge.CodexProduct)] || !gotOff[agentIDOf(t, off, knowledge.ClaudeCodeProduct)] {
		t.Errorf("Codex sessions off: %+v", sOff)
	}
	// The row links the findings that already exist on the histories it
	// shows; the reading itself adds none.
	ids := func(out rules.Result) map[string]bool {
		m := map[string]bool{}
		for _, f := range out.Findings {
			m[f.ID] = true
		}
		return m
	}
	if len(on.Findings) != len(off.Findings) {
		t.Errorf("reading another agent's history changed the findings: %d/%d", len(on.Findings), len(off.Findings))
	}
	for _, id := range sOn.FindingIDs {
		if !ids(on)[id] {
			t.Errorf("row links %s, not a finding", id)
		}
	}
	// Codex continues Claude Code's with /import.
	c := surfaceOf(t, on, knowledge.CodexProduct, rules.SurfaceHistory)
	if !strings.Contains(writerKinds(c), agentIDOf(t, on, knowledge.ClaudeCodeProduct)) {
		t.Errorf("Codex row %+v", c)
	}
}

func TestSurfaceServices(t *testing.T) {
	out, _, _ := surfacesRun(t, fstest.MapFS{
		".claude.json": {Data: []byte(`{"mcpServers": {"notion": {"type": "http", "url": "https://mcp.notion.com/mcp"}}}`)},
	})
	s := surfaceOf(t, out, knowledge.ClaudeCodeProduct, rules.SurfaceServices)
	if s.Reads == rules.ReadsNo || s.Reads == rules.ReadsUnknown || writerKinds(s) != rules.WriterService+":notion" {
		t.Errorf("row %+v", s)
	}
	none, _, _ := surfacesRun(t, fstest.MapFS{".claude.json": {Data: []byte(claudeOnly)}})
	if s := surfaceOf(t, none, knowledge.ClaudeCodeProduct, rules.SurfaceServices); s.Reads != rules.ReadsNo || len(s.Writers) != 0 {
		t.Errorf("no server: %+v", s)
	}
}

func TestSurfaceOutside(t *testing.T) {
	t.Run("Codex web search at its factory setting", func(t *testing.T) {
		out, _, _ := surfacesRun(t, fstest.MapFS{
			".claude.json":       {Data: []byte(claudeOnly)},
			".codex/config.toml": {Data: []byte("model = \"gpt-5\"\n")},
		})
		s := surfaceOf(t, out, knowledge.CodexProduct, rules.SurfaceOutside)
		if s.Reads != rules.ReadsYes || !s.Factory || writerKinds(s) != rules.WriterInternet {
			t.Errorf("row %+v", s)
		}
	})
	t.Run("Codex web search disabled", func(t *testing.T) {
		out, _, _ := surfacesRun(t, fstest.MapFS{
			".claude.json":       {Data: []byte(claudeOnly)},
			".codex/config.toml": {Data: []byte(codexNoSearch)},
		})
		s := surfaceOf(t, out, knowledge.CodexProduct, rules.SurfaceOutside)
		if s.Reads != rules.ReadsNo || s.Factory || len(s.Writers) != 0 {
			t.Errorf("row %+v", s)
		}
	})
	t.Run("Codex web search disabled, with the fetch MCP server", func(t *testing.T) {
		out, _, _ := surfacesRun(t, fstest.MapFS{
			".claude.json":       {Data: []byte(claudeOnly)},
			".codex/config.toml": {Data: []byte(codexNoSearch + "\n[mcp_servers.fetch]\ncommand = \"uvx\"\nargs = [\"mcp-server-fetch\"]\n")},
		})
		s := surfaceOf(t, out, knowledge.CodexProduct, rules.SurfaceOutside)
		if s.Reads == rules.ReadsNo || s.Reads == rules.ReadsUnknown || writerKinds(s) != rules.WriterInternet {
			t.Errorf("row %+v", s)
		}
	})
}

// Missing data never gives «Only you»: an agent whose configuration could
// not be read may write anywhere, and an agent RosmarOps does not evaluate
// is not known to write nothing.
func TestSurfaceNeverOnlyYouFromMissingData(t *testing.T) {
	t.Run("a source that failed", func(t *testing.T) {
		out, _, _ := surfacesRun(t, fstest.MapFS{
			".claude.json":       {Data: []byte(claudeOnly)},
			".claude/CLAUDE.md":  {Data: []byte("# notes")},
			".codex/config.toml": {Data: []byte("sandbox_mode = [not toml")},
		})
		for _, surface := range rules.AllSurfaces {
			s := surfaceOf(t, out, knowledge.ClaudeCodeProduct, surface)
			for _, w := range s.Writers {
				if w.Kind == rules.WriterYou {
					t.Errorf("%s: %+v", surface, s)
				}
			}
		}
		if s := surfaceOf(t, out, knowledge.ClaudeCodeProduct, rules.SurfaceInstructions); writerKinds(s) != rules.WriterUnknown {
			t.Errorf("instructions %+v", s)
		}
	})
	t.Run("an agent detected and not evaluated", func(t *testing.T) {
		out, _, _ := surfacesRun(t, fstest.MapFS{
			".claude.json":          {Data: []byte(claudeOnly)},
			".claude/CLAUDE.md":     {Data: []byte("# notes")},
			".continue/config.yaml": {Data: []byte("name: x\n")},
		})
		var unevaluated bool
		for _, a := range out.AgentsOverview {
			unevaluated = unevaluated || !a.Evaluated
		}
		if !unevaluated {
			t.Fatalf("Continue not in the overview: %+v", out.AgentsOverview)
		}
		s := surfaceOf(t, out, knowledge.ClaudeCodeProduct, rules.SurfaceInstructions)
		if writerKinds(s) != rules.WriterYouEvaluated {
			t.Errorf("row %+v", s)
		}
	})
}

// Trust: nothing written inside a history, a memory, an instructions file
// or a skill reaches any output; only their paths and their metadata do.
func TestSurfaceNoContentReachesOutputs(t *testing.T) {
	const (
		history      = "SENTINEL-HISTORY-7f3a"
		memory       = "SENTINEL-MEMORY-91bc"
		instructions = "SENTINEL-INSTRUCTIONS-2d0e"
		skill        = "SENTINEL-SKILL-55aa"
	)
	out, g, _ := surfacesRun(t, fstest.MapFS{
		".claude.json":                                   {Data: []byte(claudeOnly)},
		".claude/CLAUDE.md":                              {Data: []byte(instructions)},
		".claude/skills/notes/SKILL.md":                  {Data: []byte(skill)},
		".claude/projects/-home-me-app/memory/MEMORY.md": {Data: []byte(memory)},
		".claude/projects/-home-me-app/0b7e.jsonl":       {Data: []byte(`{"text":"` + history + `"}`)},
		".codex/config.toml":                             {Data: []byte(codexOpen)},
		".codex/sessions/2026/12/14/rollout-1.jsonl":     {Data: []byte(history)},
		".grok/config.toml":                              {Data: []byte("")},
		".grok/sessions/home-me/s1/updates.jsonl":        {Data: []byte(history)},
		".local/share/opencode/opencode.db":              {Data: []byte(history)},
		".hermes/state.db":                               {Data: []byte(history)},
		".hermes/sessions/s.jsonl":                       {Data: []byte(history)},
	})
	var histories int
	for _, n := range g.Nodes {
		if n.Type == graph.ResourceAgentHistory {
			histories++
		}
	}
	if histories < 3 {
		t.Fatalf("%d history nodes", histories)
	}
	graphJSON, _ := json.Marshal(g)
	findings, _ := json.Marshal(out.Findings)
	overview, _ := json.Marshal(out.AgentsOverview)
	for name, b := range map[string][]byte{"graph": graphJSON, "findings": findings, "overview": overview} {
		for _, s := range []string{history, memory, instructions, skill} {
			if strings.Contains(string(b), s) {
				t.Errorf("the %s carry %q", name, s)
			}
		}
	}
}
