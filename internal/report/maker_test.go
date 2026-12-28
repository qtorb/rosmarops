package report_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// makerReport is the one-agent report with the Claude Code column's maker
// entries replaced (nil removes them).
func makerReport(t *testing.T, sends []rules.MakerSendState) report.V2 {
	t.Helper()
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	found := false
	for i := range v.AgentsOverview {
		if v.AgentsOverview[i].Product == knowledge.ClaudeCodeProduct {
			v.AgentsOverview[i].MakerSends, found = sends, true
		}
	}
	if !found {
		t.Fatal("no Claude Code column")
	}
	return v
}

// providerCell is the HTML of Claude Code's «model provider» cell.
func providerCell(t *testing.T, page, lang string) string {
	t.Helper()
	cat, err := catalog.Load(lang)
	if err != nil {
		t.Fatal(err)
	}
	main := "<b>" + cat.Text("html.ov.recipient.anthropic_api", nil) + "</b>"
	i := strings.Index(page, main)
	if i < 0 {
		t.Fatalf("%s: no provider cell", lang)
	}
	j := strings.Index(page[i:], "</div></div>")
	return page[i : i+j]
}

func esc(s string) string { return strings.ReplaceAll(s, "'", "&#39;") }

// Each state writes its signed line, in EN and ES, after the cell's other
// lines, with the path as the report writes settings paths and the latest
// day read as the report writes the knowledge date; the source line is last.
func TestMakerLinesInTheCell(t *testing.T) {
	const where = "/h/.claude/settings.json" // the person's folder is /h in renderHTML
	sends := []rules.MakerSendState{
		{Kind: "usage", Maker: "Anthropic", State: rules.MakerOnDefault, Verified: "2026-12-20"},
		{Kind: "errors", Maker: "Anthropic", State: rules.MakerOnSet, Where: where, Verified: "2026-12-28"},
		{Kind: "usage", Maker: "Anthropic", State: rules.MakerOffSet, Where: where, Verified: "2026-12-28"},
		{Kind: "errors", Maker: "Anthropic", State: rules.MakerOffProvider, Provider: rules.RecipientAWSBedrock, Verified: "2026-12-28"},
		{Kind: "usage", Maker: "Anthropic", State: rules.MakerUnset, Verified: "2026-12-28"},
		{Kind: "errors", Maker: "Anthropic", State: rules.MakerUnknown, Where: where, Verified: "2026-12-28"},
	}
	want := map[string][]string{
		"en": {
			"It also sends usage statistics to Anthropic. On, as it comes. To turn it off: set DISABLE_TELEMETRY to 1 in the env block of its settings.json.",
			"It also sends error reports to Anthropic. On, set in ~/.claude/settings.json. To turn it off: set DISABLE_ERROR_REPORTING to 1 in the env block of its settings.json.",
			"It does not send usage statistics to Anthropic: turned off in ~/.claude/settings.json.",
			"It does not send error reports to Anthropic when the model comes from Amazon Bedrock.",
			"It may send usage statistics to Anthropic: nothing is set, and Claude Code decides. To turn it off: set DISABLE_TELEMETRY to 1 in the env block of its settings.json.",
			"RosmarOps cannot tell whether it sends error reports to Anthropic. The setting in ~/.claude/settings.json has a value it does not know.",
			"Read in Claude Code's settings files, not in your system's environment variables. Source: Anthropic's documentation, 28 DEC 2026.",
		},
		"es": {
			"Además envía estadísticas de uso a Anthropic. Encendido, como viene de fábrica. Para apagarlo: pon DISABLE_TELEMETRY a 1 en el bloque env de su settings.json.",
			"Además envía informes de error a Anthropic. Encendido en ~/.claude/settings.json. Para apagarlo: pon DISABLE_ERROR_REPORTING a 1 en el bloque env de su settings.json.",
			"No envía estadísticas de uso a Anthropic: apagado en ~/.claude/settings.json.",
			"No envía informes de error a Anthropic cuando el modelo viene de Amazon Bedrock.",
			"Puede que envíe estadísticas de uso a Anthropic: no hay nada fijado y lo decide Claude Code. Para apagarlo: pon DISABLE_TELEMETRY a 1 en el bloque env de su settings.json.",
			"RosmarOps no puede saber si envía informes de error a Anthropic. El ajuste de ~/.claude/settings.json tiene un valor que no conoce.",
		},
	}
	v := makerReport(t, sends)
	for lang, lines := range want {
		cell := providerCell(t, renderHTML(t, lang, v), lang)
		cat, _ := catalog.Load(lang)
		before := strings.Index(cell, "<em>"+esc(cat.Text("html.ov.data.session_env", nil))+"</em>")
		if before < 0 {
			t.Fatalf("%s: the cell's own line is missing: %s", lang, cell)
		}
		at := before
		for _, l := range lines {
			k := strings.Index(cell, "<em>"+esc(l)+"</em>")
			if k <= at {
				t.Errorf("%s: %q missing or out of order in %s", lang, l, cell)
			}
			at = k
		}
		if lang == "es" && !strings.HasSuffix(cell, "28 DIC 2026.</em>") {
			t.Errorf("es: the source line is not last: %s", cell)
		}
		if strings.Contains(cell, "{") || strings.Contains(cell, "html.ov.maker") {
			t.Errorf("%s: an unfilled text: %s", lang, cell)
		}
	}
}

// An agent with no entry writes no line.
func TestMakerNoLineWithoutEntries(t *testing.T) {
	v := makerReport(t, nil)
	for _, lang := range []string{"en", "es"} {
		cell := providerCell(t, renderHTML(t, lang, v), lang)
		cat, _ := catalog.Load(lang)
		src := cat.Text("html.ov.maker.source", map[string]string{"agent": "Claude Code", "maker": "Anthropic", "date": ""})
		if strings.Contains(cell, esc(src[:20])) || strings.Count(cell, "<em>") != 1 {
			t.Errorf("%s: lines without entries: %s", lang, cell)
		}
	}
}

// The entries live in memory only: report.v2.json and the space package are
// the same, byte for byte, with and without them.
func TestMakerNotInV2OrSpacePackage(t *testing.T) {
	with := makerReport(t, []rules.MakerSendState{{Kind: "usage", Maker: "Anthropic", State: rules.MakerOffSet, Where: "/h/.claude/settings.json", Verified: "2026-12-28"}})
	without := makerReport(t, nil)
	a, err := report.RenderV2JSON(with)
	if err != nil {
		t.Fatal(err)
	}
	b, err := report.RenderV2JSON(without)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Error("report.v2.json differs with the maker entries")
	}
	if bytes.Contains(a, []byte("settings.json")) && bytes.Contains(a, []byte("off_set")) {
		t.Error("report.v2.json carries a maker state")
	}
	g := v2Graph(t)
	svA, err := report.BuildSpaceView(with, &g, "/h", "0.30.0")
	if err != nil {
		t.Fatal(err)
	}
	svB, err := report.BuildSpaceView(without, &g, "/h", "0.30.0")
	if err != nil {
		t.Fatal(err)
	}
	ja, _ := report.RenderSpaceViewJSON(svA)
	jb, _ := report.RenderSpaceViewJSON(svB)
	if !bytes.Equal(ja, jb) {
		t.Error("the space package differs with the maker entries")
	}
}
