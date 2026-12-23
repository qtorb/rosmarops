package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	windowsadapter "github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/cli"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/hash"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/readscope"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/state"
)

// repoTimeout is the budget of a repository review: the per-repository
// limit of every review.
const repoTimeout = 60 * time.Second

// newRepoCmd is `rosmarops repo <path> --out <folder>`: a review of the AI
// agent settings one repository folder carries, for a place where there is no
// person's computer to review (a CI runner). It reads only that folder and
// writes only the two JSON results in --out. It has no Before: it neither
// reads nor writes the state, so it compares the binary with no earlier run;
// whoever runs it checks the binary, and its report says so.
func newRepoCmd() *cli.Command {
	return &cli.Command{
		Name: "repo", Usage: "<path>", Short: "cli.cmd.repo.short", Args: cli.AnyArgs,
		Flags: []cli.Flag{{Name: "out", Usage: "cli.flag.repo_out"}},
		Run:   runRepo,
	}
}

func runRepo(inv cli.Invocation) error {
	// Its four texts have no translation yet: English.
	cat, err := catalog.Load(catalog.DefaultLang)
	if err != nil {
		return fmt.Errorf("message catalog: %w", err)
	}
	if len(inv.Args) == 0 {
		return errors.New(cat.Text("cli.cmd.repo.no_path", nil))
	}
	if len(inv.Args) > 1 {
		return fmt.Errorf("repo takes one folder, got %d", len(inv.Args))
	}
	out := inv.Flags["out"]
	if out == "" {
		return errors.New("repo: --out is required")
	}
	root, err := filepath.Abs(inv.Args[0])
	if err == nil {
		// The folder's own name may be a link (a runner's workspace often
		// is): the review is of the folder it leads to.
		root, err = filepath.EvalSymlinks(root)
	}
	if info, serr := os.Stat(root); err != nil || serr != nil || !info.IsDir() {
		return errors.New(cat.Text("cli.cmd.repo.path_missing", nil))
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return fmt.Errorf("resolve --out: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), repoTimeout)
	defer cancel()
	// A salt of this review only, never written: a fingerprint in these
	// results cannot be compared with any other review's, and host_id names
	// no computer.
	saltHex, err := state.NewSalt()
	if err != nil {
		return err
	}
	salt, err := state.State{LocalSalt: saltHex}.Salt()
	if err != nil {
		return err
	}
	res, err := reviewRepository(ctx, root, salt, time.Now())
	if err != nil {
		return err
	}
	return writeRepositoryReview(out, res)
}

// repositoryReview is a repository review's two results, in memory.
type repositoryReview struct {
	Graph  graph.Graph
	Report report.V2
}

// reviewRepository reads the agent settings in root and nothing else, and
// builds the graph and the report of a repository review. It writes nothing.
// salt keys the fingerprints and the ids of this review.
//
// It reads with the same readers as a review of a computer, limited to root
// (internal/readscope): the person's folder is a path that does not exist,
// no environment variable is set, and no managed or system location, no
// registry and no other program is read or started. What a computer review
// reads besides agent settings (keys in the git history, workflows,
// dependencies, extensions, the shell profile) is not part of it: several of
// those run git or another program, which read the person's own
// configuration.
func reviewRepository(ctx context.Context, root string, salt []byte, now time.Time) (repositoryReview, error) {
	release, err := readscope.Limit(root)
	if err != nil {
		return repositoryReview{}, fmt.Errorf("limit reads to %s: %w", root, err)
	}
	defer release()

	plat := windowsadapter.NewOn(windowsadapter.Options{Layout: agentdirs.Current()})
	roots := []string{root}
	home := readscope.NoHome

	scans, err := readAgentSettings(ctx, plat, roots)
	if err != nil {
		return repositoryReview{}, err
	}
	scans.Provenance = graph.Provenance{
		EngineVersion:    version,
		RulesVersion:     graph.RulesVersion,
		KnowledgeVersion: graph.KnowledgeVersion,
		HostID:           graph.HostID(salt),
	}
	scans.Salt, scans.RepoRoots, scans.Home, scans.Now = salt, roots, home, now
	in := pipeline.Repository(scans, root)
	// The project MCP servers of Codex, Grok Build and Gemini CLI load only
	// in a trusted folder: they are taken once the folder counts as trusted.
	in.MCP.Servers = append(in.MCP.Servers, graph.CodexMCPServers(in.Codex)...)
	in.MCP.Servers = append(in.MCP.Servers, graph.GrokMCPServers(in.Grok)...)
	in.MCP.Servers = append(in.MCP.Servers, graph.GeminiMCPServers(in.Gemini)...)

	built, err := pipeline.Assemble(in)
	if err != nil {
		return repositoryReview{}, fmt.Errorf("build the graph: %w", err)
	}
	g := built.Graph
	g.Mode = graph.ModeRepository
	encoded, err := graph.Encode(g)
	if err != nil {
		return repositoryReview{}, err
	}
	bases, err := knowledge.All()
	if err != nil {
		return repositoryReview{}, fmt.Errorf("knowledge base: %w", err)
	}
	v := report.BuildRepositoryV2(report.V2Input{
		Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
		Graph: &g, GraphSHA256: hash.Bytes(encoded), RepoRoots: roots, Home: home,
		GeneratedAt: now, Salt: salt, ClaudeSettings: &in.Settings, Gemini: in.Gemini, Cursor: in.Cursor,
		Paperclip: in.Paperclip, Orchestrators: in.Orchestrators, Codex: in.Codex, Grok: in.Grok, Cline: in.Cline,
		Antigravity: in.Antigravity, OpenCode: in.OpenCode,
		HostOS: graph.HostOS,
	}, root, readscope.LinksOutside())
	return repositoryReview{Graph: g, Report: v}, nil
}

// writeRepositoryReview writes the two results in dir, and nothing anywhere
// else. Both are encoded, and so checked against their schemas, before either
// is written.
func writeRepositoryReview(dir string, res repositoryReview) error {
	graphJSON, err := graph.Encode(res.Graph)
	if err != nil {
		return err
	}
	reportJSON, err := report.RenderV2JSON(res.Report)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, graph.FileName), graphJSON, 0o600); err != nil {
		return fmt.Errorf("write graph: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, report.V2FileName), reportJSON, 0o600); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

// readAgentSettings runs the readers of the agents' settings files over roots
// and gathers what they read. The MCP servers of Codex, Grok Build and Gemini
// CLI are left to the caller, since which of them load depends on trust.
func readAgentSettings(ctx context.Context, plat *windowsadapter.WindowsPlatform, roots []string) (pipeline.Input, error) {
	mcpScan, listErr := plat.ListMCPServers(ctx, roots)
	paperclip, paperclipErr := plat.ListPaperclip(ctx, roots)
	mcpScan.Sources = append(mcpScan.Sources, paperclip.Sources...)
	orch, orchErr := plat.ListOrchestrators(ctx, roots)
	mcpScan.Sources = append(mcpScan.Sources, orch.Sources...)
	codex, codexErr := plat.ListCodex(ctx, roots)
	grok, grokErr := plat.ListGrok(ctx, roots)
	copilot, copilotErr := plat.ListCopilot(ctx, roots)
	mcpScan.Servers = append(mcpScan.Servers, graph.CopilotMCPServers(copilot)...)
	antigravity, antigravityErr := plat.ListAntigravity(ctx, roots)
	gemini, geminiErr := plat.ListGemini(ctx, roots)
	openCode, openCodeErr := plat.ListOpenCode(ctx, roots)
	for _, s := range openCode {
		mcpScan.Servers = append(mcpScan.Servers, graph.OpenCodeMCPServers(s)...)
		for _, l := range s.Layers {
			mcpScan.Sources = append(mcpScan.Sources, platform.MCPSource{Platform: s.Product, ConfigPath: l.Path, ConfigDir: s.ConfigDir, Status: l.Status, Reason: l.Reason})
		}
	}
	cline, clineErr := plat.ListCline(ctx, roots)
	settings, settingsErr := plat.ListClaudeSettings(ctx, roots)
	instructions, instructionsErr := plat.ListAgentInstructions(ctx, roots)
	cursor, cursorErr := plat.ListCursor(ctx, roots)
	alwaysOn, alwaysOnErr := plat.ListAlwaysOn(ctx, roots, settings)
	skillScan, skillsErr := plat.ListSkills(ctx, roots)
	if err := errors.Join(listErr, paperclipErr, orchErr, codexErr, grokErr, copilotErr, antigravityErr, geminiErr,
		openCodeErr, clineErr, settingsErr, instructionsErr, cursorErr, alwaysOnErr, skillsErr, ctx.Err()); err != nil {
		return pipeline.Input{}, fmt.Errorf("read the agent settings: %w", err)
	}

	return pipeline.Input{
		MCP: mcpScan, Settings: settings, Cursor: cursor, Paperclip: paperclip, Orchestrators: orch, OpenCode: openCode,
		Codex: codex, Grok: grok, Copilot: copilot, Antigravity: antigravity, Gemini: gemini, Cline: cline,
		Instructions: instructions, Skills: skillScan, AlwaysOn: alwaysOn,
	}, nil
}
