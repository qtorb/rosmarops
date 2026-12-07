package integration_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/finding"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/scan/repos"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// A made-up recovery phrase (BV-343): rare words of the BIP-39 list, the last
// one completing the checksum. It holds nothing.
const bv343Seed = "walnut zebra oyster giraffe kangaroo lizard mushroom volcano trumpet cactus dolphin accuse"

// TestBV343WalletsEndToEnd drives two wallet folders and a recovery phrase
// through the real assembly and report: every agent of the full test
// computer that reaches a wallet folder gets wallet_reachable (red with a
// way out, yellow without), the report validates and names the wallet, and
// no word of the phrase appears in any output. The phrase's preview, in the
// technical findings, is its number of words. With
// ROSMAROPS_BV343_SAMPLE_DIR set, the pages are written there.
func TestBV343WalletsEndToEnd(t *testing.T) {
	in, scans := fullMachineInput(true)
	solana := fmHome + `\.config\solana`
	bitcoin := fmHome + `\AppData\Local\Bitcoin`
	in.Wallets = []platform.WalletFolder{
		{Wallet: agentdirs.WalletSolanaCLI, Path: solana, Owner: "unknown"},
		{Wallet: agentdirs.WalletBitcoinCore, Path: bitcoin, Owner: "unknown"},
	}
	// The phrase in a project's .env, as the credential files reader gives it.
	repo := in.RepoRoots[0]
	in.CredFiles.Entries = append(in.CredFiles.Entries, platform.CredentialEntry{
		Path: repo + `\.env`, Line: 3, Key: "MNEMONIC", Value: secrets.NewSecretValue(bv343Seed),
	})

	res, err := pipeline.Assemble(in)
	if err != nil {
		t.Fatalf("pipeline.Assemble: %v", err)
	}
	g := res.Graph
	assertNoSeed(t, "graph", string(res.Encoded))

	// The technical findings: the phrase committed in a repository.
	v1Findings := committedSeedFindings(t)
	v1 := report.Build("0.24.0-test", v1Findings, nil, len(in.RepoRoots), 0, 0, 0, nil)
	md1 := report.RenderMarkdown(v1)
	if !strings.Contains(md1, "Preview: `recovery phrase · 12 words`") {
		t.Errorf("technical report: no preview without letters:\n%s", md1)
	}
	assertNoSeed(t, "technical markdown", md1)
	j1, err := report.RenderJSON(v1)
	if err != nil {
		t.Fatal(err)
	}
	assertNoSeed(t, "technical json", string(j1))

	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	fres, err := pipeline.Assemble(pipeline.Factory(in))
	if err != nil {
		t.Fatal(err)
	}
	v2, _ := report.BuildV2(report.V2Input{
		Graph: &g, GraphSHA256: graphSHA(res.Encoded), Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
		RepoRoots: in.RepoRoots, V1: v1, GeneratedAt: fmNow, Salt: fmSalt,
		ClaudeSettings: &scans.Settings, Home: fmHome,
		Hermes: scans.Hermes, Codex: scans.Codex, Grok: scans.Grok, Cline: scans.Cline,
		FactoryGraph: &fres.Graph,
	})
	j2, err := report.RenderV2JSON(v2)
	if err != nil {
		t.Fatalf("report.v2 fails schema validation: %v", err)
	}
	assertNoSeed(t, "report.v2", string(j2))

	wallets := map[string]int{}
	var red, yellow int
	for _, f := range v2.Findings {
		if f.Rule != rules.RuleWalletReachable {
			continue
		}
		wallets[f.Params.Service]++
		switch f.Severity {
		case rules.SeverityRed:
			red++
		case rules.SeverityYellow:
			yellow++
		}
		if len(f.Evidence.Locations) != 1 || (f.Evidence.Locations[0] != solana && f.Evidence.Locations[0] != bitcoin) {
			t.Errorf("%s: locations %v", f.ID, f.Evidence.Locations)
		}
		if len(f.Actions) != 0 {
			t.Errorf("%s: actions %v", f.ID, f.Actions)
		}
	}
	if wallets[agentdirs.WalletSolanaCLI] == 0 || wallets[agentdirs.WalletBitcoinCore] == 0 {
		t.Fatalf("wallet_reachable per wallet: %v", wallets)
	}
	if red == 0 {
		t.Errorf("no red wallet_reachable (red %d, yellow %d)", red, yellow)
	}
	phrase := false
	for _, f := range v2.Findings {
		if (f.Rule == rules.RuleCredReadAndSend || f.Rule == rules.RuleCredReadable) && f.Params.Service == "wallet_recovery_phrase" {
			phrase = true
		}
	}
	if !phrase {
		t.Error("no credential finding for the recovery phrase in the .env")
	}

	sv, err := report.BuildSpaceView(v2, &g, fmHome, "0.24.0-test")
	if err != nil {
		t.Fatal(err)
	}
	svJSON, err := report.RenderSpaceViewJSON(sv)
	if err != nil {
		t.Fatalf("space-view.v1 fails schema validation: %v", err)
	}
	assertNoSeed(t, "space view", string(svJSON))
	if !strings.Contains(string(svJSON), "Solana CLI wallet folder") {
		t.Error("space view lacks the wallet sentence")
	}

	cat, _ := catalog.Load("en")
	md2 := report.RenderV2Markdown(v2, cat, time.UTC)
	for _, want := range []string{"can read your Solana CLI wallet folder without asking", "can read your Bitcoin Core wallet folder without asking", "wallet recovery phrase"} {
		if !strings.Contains(md2, want) {
			t.Errorf("markdown lacks %q", want)
		}
	}
	assertNoSeed(t, "markdown", md2)

	dir := t.TempDir()
	if d := os.Getenv("ROSMAROPS_BV343_SAMPLE_DIR"); d != "" {
		dir = d
		for name, body := range map[string]string{"report.v2.md": md2, "technical.md": md1, "report.v2.json": string(j2)} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	v2.OS = "windows"
	for _, lang := range []string{"en", "es"} {
		ld := filepath.Join(dir, lang)
		if err := os.MkdirAll(ld, 0o755); err != nil {
			t.Fatal(err)
		}
		p, err := report.WriteHTMLPages(v2, lang, fmHome, nil, ld)
		if err != nil {
			t.Fatalf("WriteHTMLPages(%s): %v", lang, err)
		}
		var all strings.Builder
		_ = filepath.WalkDir(ld, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				b, _ := os.ReadFile(path)
				all.Write(b)
			}
			return nil
		})
		page := all.String()
		assertNoSeed(t, "html "+lang, page)
		if !strings.Contains(page, "wallet folder without asking you.") || !strings.Contains(page, "It never opens a wallet.") ||
			!strings.Contains(page, "Keep the wallet outside the folders your agents can read, or block Claude Code from that folder in its settings.") ||
			!strings.Contains(page, "or block Codex from that folder in its settings.") {
			t.Errorf("html %s (%s): no wallet sentence", lang, p)
		}
	}
	// The Spanish page and Markdown carry the Spanish texts.
	es, err := os.ReadFile(filepath.Join(dir, "es", "report.es.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"puede leer la carpeta de tu cartera de Solana CLI sin preguntarte.",
		"Grok Build CLI pueden leer la carpeta de tu cartera de Solana CLI sin preguntarte.",
		"Nunca abre una cartera.",
		"o bloquea a Codex el acceso a esa carpeta en sus ajustes.",
	} {
		if !strings.Contains(string(es), want) {
			t.Errorf("Spanish html lacks %q", want)
		}
	}
	catES, _ := catalog.Load("es")
	mdES := report.RenderV2Markdown(v2, catES, time.UTC)
	assertNoSeed(t, "markdown es", mdES)
	for _, want := range []string{
		"pueden leer la carpeta de tu cartera de Bitcoin Core sin preguntarte",
		"Codex puede leer la carpeta de tu cartera de Solana CLI sin preguntarte",
		"RosmarOps no la ha abierto: solo ha comprobado que la carpeta existe y que pueden leerla.",
		"Algunas carteras guardan ahí su clave sin contraseña, como el id.json de Solana CLI",
	} {
		if !strings.Contains(mdES, want) {
			t.Errorf("Spanish markdown lacks %q", want)
		}
	}
	if d := os.Getenv("ROSMAROPS_BV343_SAMPLE_DIR"); d != "" {
		if err := os.WriteFile(filepath.Join(d, "report.v2.es.md"), []byte(mdES), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// committedSeedFindings scans a made-up repository whose tracked .env holds
// the phrase under MNEMONIC: the technical secret_tracked finding.
func committedSeedFindings(t *testing.T) []finding.Finding {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "test@test.local")
	run("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(root, "wallet.env"), []byte("MNEMONIC=\""+bv343Seed+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "wallet.env")
	run("commit", "-q", "-m", "one")
	fs, _, _ := repos.ScanAllRepos(context.Background(), []string{root}, nil, repos.ScanConfig{Patterns: secrets.BuiltinPatterns()})
	var out []finding.Finding
	for _, f := range fs {
		if f.Category == "secret_tracked" {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no secret_tracked finding: %+v", fs)
	}
	return out
}

// assertNoSeed fails if any word of the phrase is in out, as a whole word in
// any case.
func assertNoSeed(t *testing.T, where, out string) {
	t.Helper()
	low := strings.ToLower(out)
	for _, w := range strings.Fields(bv343Seed) {
		for i := strings.Index(low, w); i >= 0; {
			before := i == 0 || !isLetter(low[i-1])
			after := i+len(w) >= len(low) || !isLetter(low[i+len(w)])
			if before && after {
				t.Errorf("%s: word %q of the phrase at %d", where, w, i)
				break
			}
			j := strings.Index(low[i+1:], w)
			if j < 0 {
				break
			}
			i += 1 + j
		}
	}
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' }
