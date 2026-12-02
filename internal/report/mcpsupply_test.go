package report

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/rules"
)

// BV-274: the two MCP rules render their signed sentence and their own step,
// literally, with {server}, {package} and {scope} sanitized: a hidden
// direction character is shown, not obeyed.
func TestMCPSupplyTexts(t *testing.T) {
	unpinned := rules.Finding{Rule: rules.RuleMCPUnpinnedLaunch, Params: rules.Params{
		Agent: "Claude Code", Server: "git\u202ehub", Launcher: "npx", Package: "@modelcontextprotocol/server-github",
	}}
	auto := rules.Finding{Rule: rules.RuleMCPProjectAutoApprove, Params: rules.Params{Agent: "Claude Code", Scope: "/home/u/.claude/settings.json"}}
	for lang, want := range map[string][4]string{
		"en": {
			"Claude Code starts the MCP server «git⟨U+202E⟩hub» with npx and no fixed version: its code can change every time it starts.",
			"Pin an exact version, for example @modelcontextprotocol/server-github@1.2.3.",
			"Claude Code approves every MCP server a project brings, on its own (/home/u/.claude/settings.json).",
			"Remove enableAllProjectMcpServers and approve each server when Claude Code asks you.",
		},
		"es": {
			"Claude Code arranca el servidor MCP «git⟨U+202E⟩hub» con npx sin versión fija: el código puede cambiar cada vez que se inicia.",
			"Fija una versión exacta, por ejemplo @modelcontextprotocol/server-github@1.2.3.",
			"Claude Code aprueba solo todos los servidores MCP que traiga un proyecto (/home/u/.claude/settings.json).",
			"Quita enableAllProjectMcpServers y aprueba cada servidor cuando Claude Code te lo pregunte.",
		},
	} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		got := [4]string{
			OrchestratorTitle(cat, unpinned), cat.Text(orchestratorFixKey(unpinned), orchestratorParams(unpinned)),
			OrchestratorTitle(cat, auto), cat.Text(orchestratorFixKey(auto), orchestratorParams(auto)),
		}
		if got != want {
			t.Errorf("%s:\n got %q\nwant %q", lang, got, want)
		}
	}
}

// BV-332: the archived reference server's sentence, meaning and step, signed
// literally, with {server} sanitized.
func TestMCPArchivedTexts(t *testing.T) {
	f := rules.Finding{Rule: rules.RuleMCPArchivedReferenceServer, Params: rules.Params{
		Agent: "Claude Code", Server: "pup\u202eeteer", Package: "@modelcontextprotocol/server-puppeteer", Ecosystem: "npm",
	}}
	for lang, want := range map[string][3]string{
		"en": {
			"Claude Code runs pup⟨U+202E⟩eteer, an MCP server its makers archived in May 2025",
			"The MCP project stopped maintaining @modelcontextprotocol/server-puppeteer on 29 May 2025. It no longer gets fixes, security fixes included. Agents still suggest it because they learned about it before it was archived.",
			"Remove pup⟨U+202E⟩eteer from Claude Code's MCP settings, or replace it with a maintained server that does the same job.",
		},
		"es": {
			"Claude Code lanza pup⟨U+202E⟩eteer, un servidor MCP que sus autores archivaron en mayo de 2025",
			"El proyecto MCP dejó de mantener @modelcontextprotocol/server-puppeteer el 29 de mayo de 2025. Ya no recibe arreglos, tampoco de seguridad. Los agentes lo siguen proponiendo porque lo aprendieron antes de que se archivara.",
			"Quita pup⟨U+202E⟩eteer de la configuración MCP de Claude Code, o cámbialo por un servidor mantenido que haga lo mismo.",
		},
	} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		got := [3]string{
			OrchestratorTitle(cat, f),
			cat.Text("html.meaning."+f.Rule, orchestratorParams(f)),
			cat.Text(orchestratorFixKey(f), orchestratorParams(f)),
		}
		if got != want {
			t.Errorf("%s:\n got %q\nwant %q", lang, got, want)
		}
	}
}
