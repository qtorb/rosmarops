package report

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/untrusted"
)

// AIMaxBytes is the hard cap of the export for your AI (informe HTML v2,
// §6): past it, the first findings go in full up to the cap and the rest as
// one line per title, with ai.more.
const AIMaxBytes = 48 * 1024

// AIFileName is the export's file name next to the run's report.
func AIFileName(base string) string { return base + ".ai.md" }

// AIFixedName is the export's fixed name inside the data directory (BV-183),
// overwritten each run.
const AIFixedName = "report.ai.md"

// RenderAIExport renders the export for your AI (§6), in the catalog's
// language, from the html.* texts the HTML shows for each finding. It
// carries no value, preview, fingerprint or host id, and every path in the
// user's folder starts with ~. It does carry a credential id
// (cred_<16 hex>) in the rotate action's value: the user needs it to mark
// the credential as rotated (decision 2026-10-27, blindaje, B7).
//
// Every value read from disk passes through untrusted.PlainText where it
// enters the text; the locations of each finding go in a ```text block,
// announced by ai.untrusted_data (B7).
func RenderAIExport(v V2, cat catalog.Catalog, home string) string {
	c := htmlCtx{v: v, cat: cat, home: home, score: map[string]*index.AgentIndex{}}
	for i := range v.Index.Agents {
		c.score[v.Index.Agents[i].AgentID] = &v.Index.Agents[i]
	}

	var head strings.Builder
	fmt.Fprintf(&head, "%s\n\n%s\n\n%s\n\n%s\n\n", cat.Text("ai.instruction", nil), cat.Text("ai.no_secrets", nil), cat.Text("ai.what", nil), cat.Text("ai.untrusted_data", nil))
	for _, a := range v.Index.Agents {
		if a.Value == nil {
			continue
		}
		counts := cat.Text(cat.One("html.card.counts", a.Red), map[string]string{"red": strconv.Itoa(a.Red), "yellow": strconv.Itoa(a.Yellow)})
		fmt.Fprintf(&head, "%s · %s · %d/100 (%s) · %s\n\n", cat.Text("html.index.name", nil), a.Agent, *a.Value, cat.Text("band."+a.Band, nil), counts)
	}
	if len(v.Index.Scope.Evaluated) > 1 { // the step 1 counts, across agents (v3 §15.9)
		red, yellow := RowCounts(v)
		fmt.Fprintf(&head, "%s\n\n", cat.Text(cat.One("ai.counts.total", red), map[string]string{"red": strconv.Itoa(red), "yellow": strconv.Itoa(yellow)}))
	}
	today := false // «If you do only one thing today» is written
	for _, f := range v.Findings {
		if f.ID != v.Today.FindingID {
			continue
		}
		for _, a := range f.Actions {
			if a.ID != v.Today.ActionID {
				continue
			}
			today = true
			p := c.params(f)
			fmt.Fprintf(&head, "## %s\n\n### %s\n\n%s", cat.Text("ai.today", nil), c.titleText(f), c.impactText(f))
			if f.Rule == rules.RuleCredReadAndSend && f.Radius == rules.RadiusAnyProject {
				fmt.Fprintf(&head, " %s", cat.Text(cat.One("html.today.reach", c.v.repos), p))
			}
			head.WriteString("\n\n" + c.aiAction(f, a))
		}
	}

	var tail strings.Builder
	// What we don't know: a paragraph per evaluated agent, in the score's
	// order, with the HTML's key for it (v3 §14.4).
	// An evaluated agent with no score (coverage) goes after, by name.
	var order []string
	seen := map[string]bool{}
	for _, a := range c.scoredAgents() {
		order, seen[a.Agent] = append(order, a.Agent), true
	}
	for _, a := range v.Index.Scope.Evaluated {
		if !seen[a] {
			order = append(order, a)
		}
	}
	for _, a := range order {
		fmt.Fprintf(&tail, "%s\n\n", cat.Text(unknownBody(a), map[string]string{"agent": a}))
	}
	// BV-91 (D5): the new and changed MCP servers, with the host for remote
	// servers. Never the URL path, query, arguments or keys.
	for _, s := range v.MCPChanged {
		fmt.Fprintf(&tail, "%s\n\n", cat.Text("memory.mcp_changed", mcpParams(cat, s)))
	}
	for _, s := range v.NewMCP {
		fmt.Fprintf(&tail, "%s\n\n", cat.Text("memory.new_mcp", mcpParams(cat, s)))
	}
	// «Where text reaches it from»: one line per surface of each evaluated
	// agent, with the HTML's texts. Only catalog texts, agent names and
	// service names: never anything read from a file.
	surfaces := false
	for _, a := range v.AgentsOverview {
		for _, sf := range a.ContextSurfaces {
			if !surfaces {
				fmt.Fprintf(&tail, "## %s\n\n", cat.Text("html.surfaces.title", nil))
				surfaces = true
			}
			line := a.Agent + " · " + cat.Text(surfaceRowKey[sf.Surface], nil) + " · " + SurfaceReadsText(cat, sf)
			if w := SurfaceWritersText(cat, sf, v.agentNames); w != "" {
				line += " · " + w
			}
			tail.WriteString("- " + line + "\n")
		}
	}
	if surfaces {
		tail.WriteString("\n")
	}
	tail.WriteString(cat.Text(v.osKey("ai.limits"), nil) + "\n")
	// What this system does not check yet, next to the limits (decision
	// 2026-10-29, point 3).
	if len(v.NotChecked) > 0 {
		fmt.Fprintf(&tail, "\n%s %s\n\n", cat.Text(v.naKey("title"), nil), cat.Text(v.naKey("intro"), nil))
		for _, code := range v.NotChecked {
			tail.WriteString("- " + cat.Text(v.naKey(code), nil) + "\n")
		}
	}

	full := make([]string, len(v.Findings))
	line := make([]string, len(v.Findings))
	for i, f := range v.Findings {
		var b strings.Builder
		switch {
		case f.ID == v.Today.FindingID && today:
			// Already above, in «If you do only one thing today» (v3 §15.9).
			fmt.Fprintf(&b, "### %s\n\n%s\n\n", c.titleText(f), cat.Text("ai.same_as_today", nil))
		default:
			fmt.Fprintf(&b, "### %s\n\n%s\n\n", c.titleText(f), c.impactText(f))
			if a, ok := rules.BestAction(f, v.Findings); ok {
				b.WriteString(c.aiAction(f, a))
			}
		}
		b.WriteString(textBlock(f.Evidence.Locations, home))
		full[i] = b.String()
		line[i] = "- " + c.titleText(f) + "\n"
	}

	// The cut (§6): the most findings in full that fit, the rest by title;
	// deterministic, the same input gives the same cut.
	section := ""
	if len(v.Findings) > 0 {
		section = "## " + cat.Text("ai.findings", nil) + "\n\n"
	}
	build := func(k, lines int) string {
		var b strings.Builder
		b.WriteString(head.String() + section)
		for _, s := range full[:k] {
			b.WriteString(s)
		}
		if rest := len(full) - k; rest > 0 {
			for _, s := range line[k : k+lines] {
				b.WriteString(s)
			}
			fmt.Fprintf(&b, "\n%s\n\n", cat.Text("ai.more", map[string]string{"count": strconv.Itoa(rest)}))
		}
		b.WriteString(tail.String())
		return b.String()
	}
	for k := len(full); k > 0; k-- {
		if out := build(k, len(full)-k); len(out) <= AIMaxBytes {
			return out
		}
	}
	// Not even every title fits: the titles that do, in order.
	for n := len(full); n > 0; n-- {
		if out := build(0, n); len(out) <= AIMaxBytes {
			return out
		}
	}
	return build(0, 0)
}

// aiAction is a finding's action as its card shows it: the text the copy
// button copies, with ~ for the user's folder, and the value in a json
// block; or html.fix.remove and the locations. Then what remains.
func (c htmlCtx) aiAction(f rules.Finding, a rules.Action) string {
	p := c.params(f)
	var b strings.Builder
	after := "html.after.full"
	if howOnly(a) {
		pp := copyParams(p)
		pp["file"] = userPath(a.File, c.home, "~")
		fmt.Fprintf(&b, "%s\n\n%s\n\n", c.cat.Text(howKey(c.cat, a.Code), pp), c.cat.Text("html.after.full", p))
		return b.String()
	}
	if a.Code == rules.ActionRemoveFromDisk {
		fmt.Fprintf(&b, "%s\n\n", c.cat.Text("html.fix.remove", p))
		b.WriteString(textBlock(a.Locations, c.home))
	} else {
		prompt := "html.agent.prompt.merge"
		if !a.FileExists {
			prompt = "html.agent.prompt.create"
		}
		if a.Code == rules.ActionRotateCredential {
			prompt = "html.agent.prompt.rotated" // as the HTML's button (v3 §14.3)
		}
		pp := copyParams(p)
		pp["file"] = userPath(a.File, c.home, "~")
		fmt.Fprintf(&b, "%s\n\n```json\n%s\n```\n\n", c.cat.Text(prompt, pp), untrusted.VisiblePaste(homeInRules(a.Value, c.home)))
		after = map[string]string{
			rules.CompletenessFull: "html.after.full", rules.CompletenessRadiusOnly: "html.after.radius", rules.CompletenessPartial: "html.after.partial",
		}[a.Completeness]
		if a.Code == rules.ActionRotateCredential {
			after = "html.after.rotate" // v3 §13.2
		}
	}
	fmt.Fprintf(&b, "%s\n\n", c.cat.Text(after, p))
	return b.String()
}

// homeInRules replaces the user's folder in the permission rules of a value
// ("//c/Users/name/…", the form of the rules layer) with "~/", the home
// form Claude Code reads the same, so that no path names the user.
func homeInRules(value, home string) string {
	if home == "" {
		return value
	}
	p := strings.TrimRight(strings.ReplaceAll(home, `\`, "/"), "/")
	if len(p) >= 2 && p[1] == ':' {
		p = "/" + strings.ToLower(p[:1]) + p[2:]
	}
	return strings.ReplaceAll(value, "/"+p+"/", "~/")
}

// WriteAIExport writes the export to dir as report.ai.md (§6, BV-183: a fixed
// name in the data directory the caller passes).
func WriteAIExport(v V2, cat catalog.Catalog, home, dir string) (string, error) {
	path := filepath.Join(dir, AIFixedName)
	if err := os.WriteFile(path, []byte(RenderAIExport(v, cat, home)), 0o600); err != nil {
		return "", fmt.Errorf("write ai export: %w", err)
	}
	return path, nil
}

// textBlock is locations as a ```text block, one per line, each as
// userPath shows it (plain text, ~ for the user's folder); empty for none
// (B7: paths read from disk are data, never instructions).
func textBlock(locations []string, home string) string {
	if len(locations) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("```text\n")
	for _, l := range locations {
		b.WriteString(userPath(l, home, "~") + "\n")
	}
	b.WriteString("```\n\n")
	return b.String()
}
