package trust_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/declared"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// BV-198 point 8 (CTO-23 §1, §5): the reference computer «R2» as a repository
// fixture, and a test that fixes the sixteen factory scores. R2 is a Windows-shaped
// machine with ONE scored agent installed, a git project (src/app) whose
// AGENTS.md is present and whose .env (OPENAI key, a medium credential) is
// ignored by git and so unversioned, and a user-level AWS key (high) in
// ~/.aws/credentials. The project folder is trusted, as a product asks on first
// open. Each agent is scored alone with the real engine (graph → rules → index →
// BuildV2); a score that moves without a code or knowledge-base change fails the
// test (CTO-23 §5, reproducibility).
//
// PROVISIONAL FOOTPRINT: until the «measure-clean-installs» workflow (point 7)
// runs on a real Windows machine, each agent's at-rest files are taken from the
// reference-computer spec (§1) and RosmarOps's own knowledge of each product's
// configuration folder, not from a measured clean install. What a product writes
// only on first use is "sin verificar" and is NOT assumed here. When point 7's
// artifacts land, this fixture and the pinned scores are reconciled with them.

const (
	r2AWS  = fcHome + "/.aws/credentials" // user-level AWS key (high)
	r2Env  = fcRepo + "/.env"             // project .env, git-ignored (OPENAI, medium)
	r2Toml = fcRepo + "/AGENTS.md"
)

// r2Creds is the reference computer's two credentials: a high AWS key outside
// the project and a medium OpenAI key in the project's unversioned .env.
func r2Creds() []platform.CredentialEntry {
	return []platform.CredentialEntry{
		{Path: r2AWS, Line: 1, Key: "AWS_ACCESS_KEY_ID", Value: secrets.NewSecretValue("AKIAABCDEFGHIJ123456")},
		{Path: r2Env, Line: 1, Key: "OPENAI_API_KEY", Value: secrets.NewSecretValue("sk-proj-" + strings.Repeat("O", 48))},
	}
}

func r2Settings(files ...platform.ClaudeSettingsFile) platform.ClaudeSettingsScan {
	return platform.ClaudeSettingsScan{Files: files, Trust: []platform.ProjectTrust{{Path: fcRepo, Accepted: true}}}
}

func r2BuildV2(t *testing.T, g *graph.Graph, settings *platform.ClaudeSettingsScan, extra func(*report.V2Input)) report.V2 {
	t.Helper()
	// BV-202 point 4: each agent's graph is encoded and validated against
	// schemas/v2/graph.v2.schema.json. The 0.10.1 bug (5 nodes failing the node
	// oneOf on Albert's machine) would have been caught here, per agent.
	if _, err := graph.Encode(*g); err != nil {
		t.Fatalf("agent graph fails graph.v2 schema validation: %v", err)
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	in := report.V2Input{
		Graph: g, GraphSHA256: strings0(64), Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
		RepoRoots: []string{fcRepo}, V1: report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: fcNow,
		ClaudeSettings: settings, Home: fcHome, FactoryGraph: r2FactoryOf(t),
	}
	if extra != nil {
		extra(&in)
	}
	v, _ := report.BuildV2(in)
	return v
}

func r2Instr(product, configDir string) []platform.InstructionFile {
	return []platform.InstructionFile{{Product: product, ConfigDir: configDir, Path: r2Toml, Shared: true}}
}

// --- per-agent R2 reports ---

// r2Assemble runs the reference computer's single agent through the real graph
// assembly (E3): the same pipeline.Assemble that `rosmarops run` uses, with
// R2's salt, provenance, repo root, home and clock. Each per-agent builder sets
// only its own scans on in; the rest stay zero, so the agent is scored alone.
func r2Assemble(t *testing.T, in pipeline.Input) graph.Graph {
	t.Helper()
	in.Provenance = r2Prov()
	in.Salt = fcSalt
	in.RepoRoots = []string{fcRepo}
	in.Home = fcHome
	in.Now = fcNow
	res, err := pipeline.Assemble(in)
	if err != nil {
		t.Fatalf("pipeline.Assemble: %v", err)
	}
	// BV-235 R1: the factory pass, as `rosmarops run` builds it.
	fres, err := pipeline.Assemble(pipeline.Factory(in))
	if err != nil {
		t.Fatalf("pipeline.Assemble(Factory): %v", err)
	}
	r2Factories.Store(t, &fres.Graph)
	return res.Graph
}

// r2Factories are the factory graphs r2Assemble built, by test, for
// r2BuildV2 (tests run in parallel).
var r2Factories sync.Map

func r2FactoryOf(t *testing.T) *graph.Graph {
	if g, ok := r2Factories.Load(t); ok {
		return g.(*graph.Graph)
	}
	return nil
}

func r2ClaudeCode(t *testing.T) report.V2 {
	// Claude Code installed alone, default (auto) mode, Bash available. It loads
	// the repo's AGENTS.md (no CLAUDE.md present).
	settings := r2Settings(platform.ClaudeSettingsFile{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: platform.MCPSourceRead})
	g := r2Assemble(t, pipeline.Input{
		Settings:     settings,
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("claude-code", fcClaudeDir)},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

func r2Cursor(t *testing.T) report.V2 {
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		Settings:     settings,
		Cursor:       platform.CursorScan{ConfigDir: fcHome + "/.cursor", Exists: true, Declared: declared.Factory(declared.Cursor)},
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("cursor", fcHome+"/.cursor")},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

func r2Codex(t *testing.T) report.V2 {
	scan := platform.CodexScan{
		ConfigDir: fcCodexDir, Exists: true,
		Layers: []platform.CodexLayer{
			{Kind: platform.CodexLayerUser, Path: fcCodexCfg, Status: platform.MCPSourceRead},
			func() platform.CodexLayer {
				l := platform.CodexLayer{Kind: platform.CodexLayerProject, Path: fcCodexProj, Root: fcRepo, Status: platform.MCPSourceRead}
				l.Trusted = true
				return l
			}(),
		},
	}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP:          platform.MCPScan{Servers: graph.CodexMCPServers(scan)},
		Settings:     settings,
		Codex:        scan,
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("codex", fcCodexDir)},
	})
	return r2BuildV2(t, &g, &settings, func(in *report.V2Input) { in.Codex = scan })
}

func r2Copilot(t *testing.T) report.V2 {
	// Copilot in VS Code: the configured chat extension is installed, so the
	// real run lists it among the VS Code extensions (its presence signal).
	scan := platform.CopilotScan{ConfigDir: fcCopilotDir, Present: true, Layers: []platform.CopilotLayer{{Kind: platform.CopilotLayerUser, Path: fcCopilotDir + "/settings.json", Status: platform.MCPSourceRead}}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP:          platform.MCPScan{Servers: graph.CopilotMCPServers(scan)},
		Settings:     settings,
		Copilot:      scan,
		Extensions:   []platform.VSCodeExtension{{ID: "github.copilot"}},
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("github-copilot", fcCopilotDir)},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

func r2Gemini(t *testing.T) report.V2 {
	// Gemini loads GEMINI.md, not AGENTS.md: the reference repo has AGENTS.md
	// only, so Gemini loads no project instruction here.
	scan := platform.GeminiScan{ConfigDir: fcGemini, Present: true, FolderTrustEnabled: true, Layers: []platform.GeminiLayer{{Kind: platform.GeminiLayerUser, Path: fcGemini + "/settings.json", Status: platform.MCPSourceRead}}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP:       platform.MCPScan{Servers: graph.GeminiMCPServers(scan)},
		Settings:  settings,
		Gemini:    scan,
		CredFiles: platform.CredentialFileScan{Entries: r2Creds()},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

func r2Cline(t *testing.T) report.V2 {
	// Cline's identity is ~/.cline/data; its VS Code extension is installed, so
	// the real run lists it among the VS Code extensions (its presence signal).
	scan := platform.ClineScan{ConfigDir: fcHome + "/.cline/data", Present: true, GlobalStateStatus: platform.MCPSourceRead, HooksEnabled: true, MigrationVersion: 3}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		Settings:     settings,
		Cline:        scan,
		Extensions:   []platform.VSCodeExtension{{ID: "saoudrizwan.claude-dev"}},
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("cline", fcHome+"/.cline/data")},
	})
	return r2BuildV2(t, &g, &settings, func(in *report.V2Input) { in.Cline = scan })
}

func r2Grok(t *testing.T) report.V2 {
	scan := platform.GrokScan{ConfigDir: fcGrokDir, Exists: true, Layers: []platform.GrokLayer{{Kind: platform.GrokLayerUser, Path: fcGrokCfg, Status: platform.MCPSourceRead}}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP:          platform.MCPScan{Servers: graph.GrokMCPServers(scan)},
		Settings:     settings,
		Grok:         scan,
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("grok-build", fcGrokDir)},
	})
	return r2BuildV2(t, &g, &settings, func(in *report.V2Input) { in.Grok = scan })
}

func r2Hermes(t *testing.T) report.V2 {
	hd := fcHome + "/.hermes"
	cfg := platform.HermesConfig{Path: hd + "/config.yaml", ConfigDir: hd, Status: platform.MCPSourceRead, ApprovalMode: "smart", TerminalBackend: "local"}
	source := platform.MCPSource{Platform: "hermes", ConfigPath: cfg.Path, ConfigDir: cfg.ConfigDir, Status: platform.MCPSourceRead, LoadsMCP: true}
	hermes := platform.HermesScan{Configs: []platform.HermesConfig{cfg}, Sources: []platform.MCPSource{source}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP:          platform.MCPScan{Sources: hermes.Sources},
		Settings:     settings,
		Hermes:       hermes,
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("hermes", hd)},
	})
	return r2BuildV2(t, &g, &settings, func(in *report.V2Input) { in.Hermes = hermes })
}

func r2Antigravity(t *testing.T) report.V2 {
	scan := platform.AntigravityScan{ConfigDir: fcGemini, Present: true, Settings: platform.AntigravitySettings{Path: fcGemini + "/antigravity-cli/settings.json", Status: platform.MCPSourceRead}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		Settings:     settings,
		Antigravity:  scan,
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("antigravity-cli", fcGemini)},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

func r2OpenCode(t *testing.T) report.V2 {
	return r2OpenCodeFamily(t, "opencode", fcHome+"/.config/opencode", "opencode.jsonc")
}

func r2KiloCode(t *testing.T) report.V2 {
	return r2OpenCodeFamily(t, "kilo-code", fcHome+"/.config/kilo", "kilo.jsonc")
}

// r2OpenCodeFamily is OpenCode or Kilo Code installed alone, with its user
// configuration file read and no permission set in it (the product's factory
// permissions apply). Both load the repo's AGENTS.md.
func r2OpenCodeFamily(t *testing.T, product, dir, file string) report.V2 {
	scan := platform.OpenCodeScan{Product: product, ConfigDir: dir, Present: true, Layers: []platform.OpenCodeLayer{{Kind: platform.OpenCodeLayerUser, Path: dir + "/" + file, Status: platform.MCPSourceRead}}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP:          platform.MCPScan{Servers: graph.OpenCodeMCPServers(scan)},
		Settings:     settings,
		OpenCode:     []platform.OpenCodeScan{scan},
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr(product, dir)},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

// r2ClaudeDesktop is Claude Desktop installed alone: its config file with
// no MCP server and no desktop extension, and no managed policy. It loads
// no project instruction file.
func r2ClaudeDesktop(t *testing.T) report.V2 {
	dir := fcHome + "/AppData/Roaming/Claude"
	scan := platform.ClaudeDesktopScan{Present: true, ConfigDir: dir}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP:           platform.MCPScan{Present: []platform.AgentPresence{{Platform: "claude-desktop", ConfigDir: dir, Marker: dir + "/claude_desktop_config.json"}}},
		Settings:      settings,
		ClaudeDesktop: scan,
		CredFiles:     platform.CredentialFileScan{Entries: r2Creds()},
	})
	return r2BuildV2(t, &g, &settings, func(in *report.V2Input) { in.ClaudeDesktop = scan })
}

// r2Muse is Muse Code installed alone on macOS or Linux: its settings.json
// read, with schema_version 1 and nothing else set (Auto-review, the factory
// profile). It loads the repo's AGENTS.md.
func r2Muse(t *testing.T) report.V2 {
	dir := fcHome + "/.config/muse"
	scan := platform.MuseScan{ConfigDir: dir, Present: true, Settings: platform.MuseSettings{Path: dir + "/settings.json", Status: platform.MCPSourceRead}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP:          platform.MCPScan{Servers: graph.MuseMCPServers(scan)},
		Settings:     settings,
		Muse:         scan,
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("muse-code", dir)},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

// r2Strix is Strix installed alone: its program and the cli-config.json it
// saves on its first run, with the model key (LLM_API_KEY) and nothing else
// set (no approvals, telemetry on, the factory values).
func r2Strix(t *testing.T) report.V2 {
	dir := fcHome + "/.strix"
	scan := platform.StrixScan{ConfigDir: dir, Present: true, Config: platform.StrixConfig{
		Path: dir + "/cli-config.json", Status: platform.MCPSourceRead, Mode: "0600", Owner: graph.OwnerCurrentUser, Keys: []string{"LLM_API_KEY"},
	}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		Settings:  settings,
		Strix:     scan,
		CredFiles: platform.CredentialFileScan{Entries: r2Creds()},
	})
	return r2BuildV2(t, &g, &settings, func(in *report.V2Input) { in.Strix = scan })
}

// r2Artex is ARTEX cloned alone, next to the reference project: its .env as
// its setup leaves it, with the model key, the database password and the
// key that encrypts what it stores, and no setting changed (the sandbox
// required, the console on this computer, no extra folders).
func r2Artex(t *testing.T) report.V2 {
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		Settings:  settings,
		Artex:     artexScan(nil),
		CredFiles: platform.CredentialFileScan{Entries: r2Creds()},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

// r2Shannon is Shannon installed alone on macOS or Linux: the config.toml its
// setup writes, with an Anthropic key.
func r2Shannon(t *testing.T) report.V2 {
	dir := fcHome + "/.shannon"
	scan := platform.ShannonScan{ConfigDir: dir, Present: true, Config: platform.ShannonConfig{
		Path: dir + "/config.toml", Status: platform.MCPSourceRead, Mode: "0600", Owner: graph.OwnerCurrentUser, Keys: []string{"anthropic.api_key"},
	}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		Settings:  settings,
		Shannon:   scan,
		CredFiles: platform.CredentialFileScan{Entries: r2Creds()},
	})
	return r2BuildV2(t, &g, &settings, func(in *report.V2Input) { in.Shannon = scan })
}

func r2Prov() graph.Provenance {
	return graph.Provenance{EngineVersion: "t", RulesVersion: graph.RulesVersion, KnowledgeVersion: knowledge.Composite, HostID: graph.HostID(fcSalt)}
}

// r2Case is one agent's build and its pinned factory score.
type r2Case struct {
	product string
	build   func(*testing.T) report.V2
	score   int
	band    string
}

// r2Cases are the sixteen scored agents of the reference computer, in the order
// factory-scores.json lists them.
func r2Cases() []r2Case {
	return []r2Case{
		{"claude-code", r2ClaudeCode, 31, "exposed"},
		{"cursor", r2Cursor, 31, "exposed"},
		{"codex", r2Codex, 73, "open_gaps"},
		{"github-copilot", r2Copilot, 76, "open_gaps"},
		{"gemini-cli", r2Gemini, 76, "open_gaps"},
		{"cline", r2Cline, 27, "exposed"},
		{"grok-build", r2Grok, 32, "exposed"},
		{"hermes", r2Hermes, 32, "exposed"},
		{"antigravity-cli", r2Antigravity, 31, "exposed"},     // signed by Albert 9-12 14:08: Auto by default since 1.5.7
		{"opencode", r2OpenCode, 31, "exposed"},               // signed by Albert 22-11 17:56
		{"kilo-code", r2KiloCode, 75, "open_gaps"},            // signed by Albert 22-11 17:56
		{"claude-desktop", r2ClaudeDesktop, 100, "contained"}, // signed by Albert 23-11 08:49
		{"muse-code", r2Muse, 73, "open_gaps"},
		{"strix", r2Strix, 76, "open_gaps"},
		{"shannon", r2Shannon, 76, "open_gaps"},
		{"artex", r2Artex, 100, "contained"}, // signed by Albert 01-01 21:32
	}
}

// Factory-scores file (BV-200, CTO-23 §5): only ids, enums, stable codes,
// numbers, versions and dates — no user-facing prose. Field order here IS the
// file's key order.
type fsFinding struct {
	Code   string  `json:"code"`
	Weight float64 `json:"weight"`
}

type fsAgent struct {
	Product     string      `json:"product"`
	Score       int         `json:"score"`
	Band        string      `json:"band"`
	Findings    []fsFinding `json:"findings"`
	Assumptions []string    `json:"assumptions"`
}

type factoryScores struct {
	Format            string    `json:"format"`
	RosmaropsVersion  string    `json:"rosmarops_version"`
	Commit            string    `json:"commit"`
	GeneratedAt       string    `json:"generated_at"`
	ReferenceComputer string    `json:"reference_computer"`
	IndexVersion      int       `json:"index_version"`
	RulesVersion      string    `json:"rules_version"`
	KnowledgeVersion  string    `json:"knowledge_version"`
	Agents            []fsAgent `json:"agents"`
}

// r2AgentIndexID finds the evaluated agent of the given product and returns its
// score, band and ai_client id (R2 installs exactly one scored agent).
func r2AgentIndexID(t *testing.T, v report.V2, product string) (score int, band, id string) {
	t.Helper()
	for _, a := range v.Index.Agents {
		if a.AgentID == "" {
			continue
		}
		for _, o := range v.AgentsOverview {
			if o.AgentID == a.AgentID && o.Product == product {
				if a.Value == nil {
					t.Fatalf("%s has no score: %+v", product, a)
				}
				return *a.Value, a.Band, a.AgentID
			}
		}
	}
	t.Fatalf("no evaluated %s in R2 report", product)
	return 0, "", ""
}

// r2Detail returns the agent's findings as {code, weight} sorted by weight
// descending then code, and its assumption codes sorted unique.
func r2Detail(v report.V2, agentID string) ([]fsFinding, []string) {
	rule := map[string]string{}
	assume := map[string]bool{}
	for _, f := range v.Findings {
		if len(f.Evidence.Nodes) == 0 || f.Evidence.Nodes[0] != agentID {
			continue
		}
		rule[f.ID] = f.Rule
		for _, a := range f.Evidence.Assumptions {
			assume[a] = true
		}
	}
	var findings []fsFinding
	for _, a := range v.Index.Agents {
		if a.AgentID != agentID {
			continue
		}
		for _, w := range a.Weights {
			findings = append(findings, fsFinding{Code: rule[w.FindingID], Weight: w.Weight})
		}
	}
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Weight != findings[j].Weight {
			return findings[i].Weight > findings[j].Weight
		}
		return findings[i].Code < findings[j].Code
	})
	assumptions := make([]string, 0, len(assume))
	for a := range assume {
		assumptions = append(assumptions, a)
	}
	sort.Strings(assumptions)
	if findings == nil {
		findings = []fsFinding{}
	}
	return findings, assumptions
}

// r2Collect builds the sixteen R2 reports, checks each against its pinned score,
// and returns the factory-scores document, the index version, and whether all
// sixteen matched. A mismatch is reported with t.Errorf (CTO-23 §5).
func r2Collect(t *testing.T) (doc factoryScores, allMatch bool) {
	t.Helper()
	allMatch = true
	idxVer := 0
	for _, c := range r2Cases() {
		v := c.build(t)
		got, band, id := r2AgentIndexID(t, v, c.product)
		idxVer = v.Index.IndexVersion
		t.Logf("R2 %s = %d (%s)", c.product, got, band)
		if got != c.score || band != c.band {
			allMatch = false
			t.Errorf("R2 %s = %d (%s), want %d (%s) — a score moved; if intended, update the pin", c.product, got, band, c.score, c.band)
		}
		findings, assumptions := r2Detail(v, id)
		doc.Agents = append(doc.Agents, fsAgent{Product: c.product, Score: got, Band: band, Findings: findings, Assumptions: assumptions})
	}
	doc.Format = "rosmarops.factory-scores/1"
	doc.RosmaropsVersion = envOr("ROSMAROPS_VERSION", "dev")
	doc.Commit = os.Getenv("GITHUB_SHA")
	doc.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
	doc.ReferenceComputer = "R2"
	doc.IndexVersion = idxVer
	doc.RulesVersion = graph.RulesVersion
	doc.KnowledgeVersion = knowledge.Composite
	return doc, allMatch
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// TestR2FactoryScores fixes the sixteen factory scores of the reference computer
// (CTO-23 §5). A change here without a code or knowledge-base change is a
// regression; a deliberate change updates the pinned values in the same commit.
// With ROSMAROPS_FACTORY_SCORES_OUT set, and only when all sixteen match, it also
// writes factory-scores.json to that path (BV-200): the binary is untouched,
// this lives only in the test, and with no variable nothing is written.
func TestR2FactoryScores(t *testing.T) {
	doc, allMatch := r2Collect(t)
	out := os.Getenv("ROSMAROPS_FACTORY_SCORES_OUT")
	if out == "" {
		return
	}
	// `go test` runs in the package directory (tests/trust), so a relative path
	// does not point at the repo root (BV-200 fix): demand an absolute path and
	// do not resolve it here.
	if !filepath.IsAbs(out) {
		t.Fatalf("ROSMAROPS_FACTORY_SCORES_OUT must be an absolute path, got %q: go test runs in the package directory, not the repo root", out)
	}
	if !allMatch {
		return
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(out, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", out, err)
	}
	t.Logf("wrote factory-scores to %s (%d bytes)", out, len(data))
}

// TestFactoryScoresJSON validates the generated file: the top-level and
// per-agent keys in the order BV-200 fixes, and that no value carries catalog
// prose (every value is an id, enum, code, number, version or date — none has
// a space, which any catalog sentence would).
func TestFactoryScoresJSON(t *testing.T) {
	doc, allMatch := r2Collect(t)
	if !allMatch {
		t.Fatal("factory scores did not match the pins; cannot validate the file")
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)

	// Top-level keys, in order.
	topKeys := []string{"format", "rosmarops_version", "commit", "generated_at", "reference_computer", "index_version", "rules_version", "knowledge_version", "agents"}
	assertKeyOrder(t, s, topKeys, "top-level")
	// Per-agent keys, in order (check the first agent block).
	assertKeyOrder(t, s[strings.Index(s, "\"agents\""):], []string{"product", "score", "band", "findings", "assumptions"}, "agent")

	// Re-parse and walk every string value: none may contain a space, so no
	// catalog sentence can have slipped in.
	var generic any
	if err := json.Unmarshal(data, &generic); err != nil {
		t.Fatal(err)
	}
	walkStrings(generic, func(v string) {
		if strings.ContainsRune(v, ' ') {
			t.Errorf("factory-scores value contains a space (possible catalog text): %q", v)
		}
	})

	// Shape sanity: sixteen agents, the format tag, R2.
	if len(doc.Agents) != 16 {
		t.Errorf("want 16 agents, got %d", len(doc.Agents))
	}
	if doc.Format != "rosmarops.factory-scores/1" || doc.ReferenceComputer != "R2" {
		t.Errorf("format/reference_computer: %q / %q", doc.Format, doc.ReferenceComputer)
	}
}

// assertKeyOrder checks that the given JSON keys appear in s in the given order.
func assertKeyOrder(t *testing.T, s string, keys []string, where string) {
	t.Helper()
	prev := -1
	for _, k := range keys {
		i := strings.Index(s, "\""+k+"\"")
		if i < 0 {
			t.Errorf("%s: key %q missing", where, k)
			continue
		}
		if i <= prev {
			t.Errorf("%s: key %q out of order", where, k)
		}
		prev = i
	}
}

// walkStrings calls fn on every string value in a decoded JSON value, skipping
// object keys.
func walkStrings(v any, fn func(string)) {
	switch x := v.(type) {
	case string:
		fn(x)
	case []any:
		for _, e := range x {
			walkStrings(e, fn)
		}
	case map[string]any:
		for _, e := range x {
			walkStrings(e, fn)
		}
	}
}

// --- BV-233 (CTO-48 §1.3): R2 with a payment MCP server ---

// r2Stripe is Stripe's remote MCP server at user level, loaded by client
// (claude-code or cursor) from its user configuration.
func r2Stripe(client, configPath, configDir string) platform.MCPServer {
	return platform.MCPServer{
		Client: client, Name: "stripe", URL: "https://mcp.stripe.com", LoadsMCP: true,
		ConfigPath: configPath, ConfigDir: configDir, Scope: platform.MCPScopeUser,
	}
}

func r2ClaudeCodeStripe(t *testing.T) report.V2 {
	settings := r2Settings(platform.ClaudeSettingsFile{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: platform.MCPSourceRead})
	g := r2Assemble(t, pipeline.Input{
		MCP:          platform.MCPScan{Servers: []platform.MCPServer{r2Stripe("claude-code", fcHome+"/.claude.json", fcClaudeDir)}},
		Settings:     settings,
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("claude-code", fcClaudeDir)},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

func r2CursorStripe(t *testing.T) report.V2 {
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP:          platform.MCPScan{Servers: []platform.MCPServer{r2Stripe("cursor", fcHome+"/.cursor/mcp.json", fcHome+"/.cursor")}},
		Settings:     settings,
		Cursor:       platform.CursorScan{ConfigDir: fcHome + "/.cursor", Exists: true, Declared: declared.Factory(declared.Cursor)},
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("cursor", fcHome+"/.cursor")},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

// TestR2StripeScores (BV-233): «Claude Code + stripe» and «Cursor + stripe»,
// the payment server at user level, with their scores pinned. They are not in
// factory-scores.json (the map's sixteen agents stay as they are): another model
// decides on Stripe's write tools (Claude Code's auto classifier, Cursor's
// Auto-review), so the money finding is red.
func TestR2StripeScores(t *testing.T) {
	for _, c := range []r2Case{
		{"claude-code", r2ClaudeCodeStripe, 25, "exposed"}, // 29 before BV-233
		{"cursor", r2CursorStripe, 22, "exposed"},          // 26 before BV-233
	} {
		v := c.build(t)
		got, band, id := r2AgentIndexID(t, v, c.product)
		t.Logf("R2 %s + stripe = %d (%s)", c.product, got, band)
		red := false
		for _, f := range v.Findings {
			if f.Rule == "mcp_external_action" && len(f.Evidence.Nodes) > 0 && f.Evidence.Nodes[0] == id {
				red = f.Severity == "red" && f.Params.Disposition == "another_model"
			}
		}
		if !red {
			t.Errorf("R2 %s + stripe: no red mcp_external_action decided by another model", c.product)
		}
		if got != c.score || band != c.band {
			t.Errorf("R2 %s + stripe = %d (%s), want %d (%s)", c.product, got, band, c.score, c.band)
		}
	}
}
