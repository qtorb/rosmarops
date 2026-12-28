package report_test

import (
	"html"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// makerComponentReport is the report of a computer with Claude Desktop alone
// and the given installed copies.
func makerComponentReport(t *testing.T, installs ...platform.ClaudeDesktopInstall) report.V2 {
	t.Helper()
	base, err := knowledge.ClaudeDesktop()
	if err != nil {
		t.Fatal(err)
	}
	scan := platform.ClaudeDesktopScan{Present: true, ConfigDir: "/h/AppData/Roaming/Claude", Installs: installs}
	f := graph.FromClaudeDesktop(scan, base, v2Now)
	g, err := graph.Infer(graph.Build(f, graph.Provenance{EngineVersion: "t", RulesVersion: "0", KnowledgeVersion: knowledge.Composite, HostID: graph.HostID([]byte("0123456789abcdef0123456789abcdef"))}, v2Now), nil, "/h")
	if err != nil {
		t.Fatal(err)
	}
	cc, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	v, _ := report.BuildV2(report.V2Input{Graph: &g, GraphSHA256: strings.Repeat("ab", 32), Base: cc, Bases: bases, ClaudeDesktop: scan, GeneratedAt: v2Now, Home: "/h"})
	return v
}

var umberWeb = platform.ClaudeDesktopInstall{Via: platform.InstallWeb, System: knowledge.SystemWindows, Version: "20.3155.1", Location: "/h/AppData/Local/AnthropicClaude/app-20.3155.1"}

// The finding's card says the signed sentences, the version in the title,
// its step and its sources with the two days the catalog was read, in the
// order title, meaning, step, sources; and it has no «Fix it».
func TestMakerComponentCard(t *testing.T) {
	v := makerComponentReport(t, umberWeb)
	var f rules.Finding
	for _, x := range v.Findings {
		if x.Rule == rules.RuleMakerComponentPresent {
			f = x
		}
	}
	if f.ID == "" || f.Severity != rules.SeverityYellow {
		t.Fatalf("finding %+v", f)
	}
	want := map[string][]string{
		"en": {
			"Claude Desktop 20.3155.1 carries Anthropic's device check «umber-finch»",
			"A public analysis found that this part can check your computer when Anthropic's servers ask for it: debuggers, virtual machines, hardware, network settings, and how many keys you press and how much you move the mouse, not what you type. Anthropic replied on 27-12-2026 that it was a test on some accounts against shared and resold accounts, that it did not read conversations, and that it is turned off. RosmarOps sees the installed version, not whether the check ever ran or what it sent.",
			"There is no setting to turn it off. This notice goes away when the installed version is no longer one that RosmarOps knows carries it. Do not install patches that change the app to remove it.",
			"Sources: LiteLoaderCC's public analysis, read on 28 DEC 2026; RosmarOps's reading of Anthropic's installers, 28 DEC 2026; Anthropic's reply as reported in the press, 27 DEC 2026.",
		},
		"es": {
			"Claude Desktop 20.3155.1 lleva la comprobación del dispositivo de Anthropic «umber-finch»",
			"Un análisis público encontró que esta parte puede comprobar tu ordenador cuando los servidores de Anthropic se lo piden: depuradores, máquinas virtuales, hardware, ajustes de red, y cuántas teclas pulsas y cuánto mueves el ratón, no lo que escribes. Anthropic respondió el 27-12-2026 que era una prueba en algunas cuentas contra las cuentas compartidas y revendidas, que no leía conversaciones y que está apagada. RosmarOps ve la versión instalada, no si la comprobación llegó a ejecutarse ni qué envió.",
			"No hay ningún ajuste para apagarla. Este aviso desaparece cuando la versión instalada ya no es una de las que RosmarOps sabe que la llevan. No instales parches que cambien la app para quitarla.",
			"Fuentes: el análisis público de LiteLoaderCC, leído el 28 DIC 2026; la lectura de RosmarOps de los instaladores de Anthropic, 28 DIC 2026; la respuesta de Anthropic según la prensa, 27 DIC 2026.",
		},
	}
	for lang, lines := range want {
		page := html.UnescapeString(renderHTML(t, lang, v))
		card := page[strings.Index(page, `id="`+f.ID+`"`):]
		at := 0
		for i, l := range lines {
			in := page
			if i > 0 {
				in = card
			}
			j := strings.Index(in[at:], l)
			if i == 0 {
				j = strings.Index(page, l)
			}
			if j < 0 {
				t.Fatalf("%s: line %d missing or out of order: %s", lang, i, l)
			}
			if i > 0 {
				at += j + len(l)
			}
		}
		if strings.Contains(page, "rosmarops://fix/"+f.ID) {
			t.Errorf("%s: a «Fix it» link", lang)
		}
	}
}

// The report.v2 file carries the rule code and validates (RenderV2JSON
// validates against the schema before returning).
func TestMakerComponentInReportV2(t *testing.T) {
	raw, err := report.RenderV2JSON(makerComponentReport(t, umberWeb))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"rule": "maker_component_present"`) && !strings.Contains(string(raw), `"rule":"maker_component_present"`) {
		t.Error("no maker_component_present in report.v2")
	}
}

// A version that is not listed gives no finding and no sources line.
func TestMakerComponentNotListedNothing(t *testing.T) {
	gone := umberWeb
	gone.Version, gone.Location = "20.3155.2", "/h/AppData/Local/AnthropicClaude/app-20.3155.2"
	v := makerComponentReport(t, gone)
	for _, f := range v.Findings {
		if f.Rule == rules.RuleMakerComponentPresent {
			t.Fatalf("finding for %s", gone.Version)
		}
	}
	for _, lang := range []string{"en", "es"} {
		if p := renderHTML(t, lang, v); strings.Contains(p, "umber-finch") || strings.Contains(p, "LiteLoaderCC") {
			t.Errorf("%s: mentions the part", lang)
		}
	}
}

// The finding weighs 0: Claude Desktop's score and band, and the machine's,
// are the same with it as without it. The report's status, which takes the
// worst severity of the findings, does go to yellow.
func TestMakerComponentWeighsNothing(t *testing.T) {
	gone := umberWeb
	gone.Version, gone.Location = "20.3155.2", "/h/AppData/Local/AnthropicClaude/app-20.3155.2"
	with, without := makerComponentReport(t, umberWeb), makerComponentReport(t, gone)
	found := false
	for _, f := range with.Findings {
		found = found || f.Rule == rules.RuleMakerComponentPresent
	}
	if !found {
		t.Fatal("no finding to weigh")
	}
	desktop := func(v report.V2) index.AgentIndex {
		for _, a := range v.Index.Agents {
			if a.Agent == "Claude Desktop" {
				return a
			}
		}
		t.Fatalf("no Claude Desktop score in %+v", v.Index.Agents)
		return index.AgentIndex{}
	}
	a, b := desktop(with), desktop(without)
	if a.Value == nil || b.Value == nil || *a.Value != *b.Value || a.Band != b.Band || a.Unavailable != b.Unavailable {
		t.Errorf("Claude Desktop: with %+v, without %+v", a.Score, b.Score)
	}
	if with.Status != "yellow" || without.Status != "green" {
		t.Errorf("status: with %q, without %q; want yellow and green", with.Status, without.Status)
	}
	m, n := with.Index.Machine, without.Index.Machine
	if (m.Value == nil) != (n.Value == nil) || (m.Value != nil && *m.Value != *n.Value) || m.Band != n.Band {
		t.Errorf("machine: with %+v, without %+v", m.Score, n.Score)
	}
}
