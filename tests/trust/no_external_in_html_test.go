package trust_test

// Trust test (informe HTML v1, §9): the visual report is self-contained:
// no URL, no external resource, no network or storage API in its script.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
)

func TestNoExternalInHTML(t *testing.T) {
	day := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	home, repo := "/home/alice", "/home/alice/projects/app"
	entries := []platform.CredentialEntry{credEntry(repo+"/.env", 1, "GITHUB_TOKEN", fakeGitHubPAT)}
	salt := []byte("0123456789abcdef0123456789abcdef")
	noExternalInHTML(t, scenarioV2(t, salt, home, repo, entries, day), home)
	// BV-278: with orchestrators, the «Your orchestrators» card is on the page
	// and still links nowhere (its Observatory link was removed, signed 23-11).
	withOrch := scenarioV2With(t, salt, home, repo, entries, day, func(g *graph.Graph) {
		claude := ""
		for _, n := range g.Nodes {
			if n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient {
				claude = n.ID
			}
		}
		for _, o := range []struct{ id, name, certainty, source, override string }{
			{"agent_orch_paseo", "Paseo", graph.CertaintyObserved, home + "/.paseo/config.json", graph.ApprovalSkipsAll},
			{"agent_orch_orca", "Orca", graph.CertaintyInferred, "kb:orca", graph.ApprovalSkipsAll},
		} {
			g.Nodes = append(g.Nodes, graph.Node{ID: o.id, Kind: graph.KindAgent, Type: graph.AgentOrchestrator, Name: o.name, ConfigPath: home + "/." + o.id})
			g.Edges = append(g.Edges, graph.Edge{
				ID: "edge_launches_" + o.id, Type: graph.EdgeLaunches, From: o.id, To: claude, Source: o.source,
				Certainty: o.certainty, ApprovalOverride: o.override, EnvPassthrough: true,
				Assumptions: []string{graph.AssumeOrchestratorSettingsNotRead},
			})
		}
	})
	noExternalInHTML(t, withOrch, home)
	// Connected to a Workspace: the bar's button links to it as well, the
	// second and last place the report may.
	connected := scenarioV2(t, salt, home, repo, entries, day)
	connected.SpaceConnected = true
	noExternalInHTML(t, connected, home)
	for _, lang := range []string{"en", "es"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		if page := report.RenderHTML(withOrch, cat, home, time.UTC); !strings.Contains(page, `class="r3-card r3-und r3-fl"`) {
			t.Fatalf("%s: no orchestrators card — the case would be vacuous", lang)
		}
	}
}

// noExternalInHTML is the check itself, on one report.
func noExternalInHTML(t *testing.T, v report.V2, home string) {
	t.Helper()
	// BV-158: not connected, the «Your space» section shows the «Create your
	// space» button (the exact-URL exception below), and the card is in the
	// folded «More information» (the SVG-namespace exception). Both exceptions
	// are exercised on one unconnected page; connected, neither is in the report.
	for _, lang := range []string{"en", "es"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		page := report.RenderHTML(v, cat, home, time.UTC)
		if (!v.SpaceConnected && !strings.Contains(page, `id="card-button"`)) || len(v.Findings) == 0 {
			t.Fatalf("%s: no card or no finding — test would be vacuous", lang)
		}
		// The one exception (BV-41): the card's namespace attribute, at most
		// once, on the root <svg> of the card only; removed before the
		// search.
		root := `<template id="card-svg"><svg ` + index.SVGNamespaceAttr + " "
		if n := strings.Count(page, index.SVGNamespaceAttr); n > 1 || n == 1 && !strings.Contains(page, root) {
			t.Errorf("%s: the namespace attribute is not only on the card's root <svg> (%d)", lang, n)
		}
		page = strings.Replace(page, root, "", 1)

		// The second exception (BV-137 point 7, widened on 2026-12-31): the
		// exact href="https://app.rosmarops.com/space", at most twice: once
		// inside the «Your Workspace» section, and once in the bar's button
		// (<header class="bar">), the latter only on the page of a computer
		// connected to a Workspace. Both are removed before the search, like
		// the SVG attribute. Any other URL, any other app.rosmarops.com URL,
		// and a third one still fail.
		var problems []string
		page, problems = checkSpaceLinks(page, v.SpaceConnected)
		for _, p := range problems {
			t.Errorf("%s: %s", lang, p)
		}
		// Any other app.rosmarops.com URL (scheme + host) is forbidden; the AI
		// export's ai.what mentions the bare domain in prose, which loads
		// nothing, so only a schemed URL counts (the general scheme ban below
		// catches it too).
		if strings.Contains(page, "https://app.rosmarops.com") || strings.Contains(page, "http://app.rosmarops.com") {
			t.Errorf("%s: an app.rosmarops.com URL other than the allowed one is present", lang)
		}

		for _, banned := range []string{"http://", "https://", "src=", "<link", "fetch(", "XMLHttpRequest", "import(", "localStorage"} {
			if strings.Contains(page, banned) {
				t.Errorf("%s: the HTML contains %q", lang, banned)
			}
		}
	}
}

// spaceHref is the one outside address the report may link to.
const spaceHref = `href="https://app.rosmarops.com/space"`

// checkSpaceLinks checks the Workspace links of one page and returns it with
// them removed, and what is wrong: exactly one inside the «Your Workspace»
// section, and, only when connected, exactly one in the bar's button. Nothing
// else may carry the address.
func checkSpaceLinks(page string, connected bool) (string, []string) {
	var problems []string
	section := between(page, `<section class="space">`, `</section>`)
	bar := between(page, `<header class="bar"`, `</header>`)
	inSection, inBar := strings.Count(section, spaceHref), strings.Count(bar, spaceHref)
	total := strings.Count(page, spaceHref)
	if inSection != 1 {
		problems = append(problems, fmt.Sprintf("the «Your Workspace» section has the Workspace URL %d times, want 1", inSection))
	}
	wantBar := 0
	if connected {
		wantBar = 1
	}
	if inBar != wantBar {
		problems = append(problems, fmt.Sprintf("the bar has the Workspace URL %d times, want %d (connected %v)", inBar, wantBar, connected))
	}
	if total > 2 || total != inSection+inBar {
		problems = append(problems, fmt.Sprintf("the Workspace URL appears %d times, %d of them outside the section and the bar", total, total-inSection-inBar))
	}
	return strings.ReplaceAll(page, spaceHref, ""), problems
}

// between is the part of s from the first start to the first end after it,
// both included, or "" when either is missing.
func between(s, start, end string) string {
	i := strings.Index(s, start)
	if i < 0 {
		return ""
	}
	j := strings.Index(s[i:], end)
	if j < 0 {
		return ""
	}
	return s[i : i+j+len(end)]
}

// The widened exception, on its own: a connected page has the address in the
// bar and in the section and passes; the same address anywhere else, or a
// third time, or in the bar of a page that is not connected, fails.
func TestSpaceLinksRule(t *testing.T) {
	const sec = `<section class="space"><a ` + spaceHref + `>x</a></section>`
	const bar = `<header class="bar"><a class="spacego" ` + spaceHref + `>x</a></header>`
	for _, c := range []struct {
		name      string
		page      string
		connected bool
		ok        bool
	}{
		{"not connected, section only", `<header class="bar"><a href="#your-space">x</a></header>` + sec, false, true},
		{"connected, bar and section", bar + sec, true, true},
		{"not connected, bar too", bar + sec, false, false},
		{"connected, no bar link", `<header class="bar"></header>` + sec, true, false},
		{"connected, a third one outside", bar + sec + `<p><a ` + spaceHref + `>x</a></p>`, true, false},
		{"connected, twice in the bar", `<header class="bar"><a ` + spaceHref + `>x</a><a ` + spaceHref + `>y</a></header>` + sec, true, false},
		{"connected, twice in the section", bar + `<section class="space"><a ` + spaceHref + `>x</a><a ` + spaceHref + `>y</a></section>`, true, false},
		{"no section link", bar, true, false},
	} {
		if _, problems := checkSpaceLinks(c.page, c.connected); (len(problems) == 0) != c.ok {
			t.Errorf("%s: problems %v, want ok %v", c.name, problems, c.ok)
		}
	}
}
