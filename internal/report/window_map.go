package report

import (
	"errors"
	"fmt"
	"html"
	"path/filepath"
	"strings"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/hash"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/rules"
)

// The map for RosmarOps's own window. The window draws the same map as the
// report's page, computed by the same code (buildMap and its layout): it
// reads the last review back from the reports' data folder, the graph it was
// computed from, and the home's scan, and receives the result on its
// standard input, like the rest of its configuration. Nothing of it is
// written to disk.

// ErrMapUnavailable is a review whose map cannot be drawn: its graph is
// missing, unreadable, or not the one the review was computed from.
var ErrMapUnavailable = errors.New("the review's graph is missing or not the one it was computed from")

// LoadMapGraph gives a review read back with ReadV2 the graph its map is
// drawn from: <dataDir>/graph.v2.json, read and validated with
// graph.LoadGraph, only when its SHA-256 is the one the review records
// (provenance.graph_sha256). Otherwise the review keeps no map and the error
// wraps ErrMapUnavailable. It only reads.
func (v *V2) LoadMapGraph(dataDir string) error {
	if v.Provenance.GraphSHA256 == nil || *v.Provenance.GraphSHA256 == "" {
		return fmt.Errorf("%w: the review records no graph", ErrMapUnavailable)
	}
	want := *v.Provenance.GraphSHA256
	path := filepath.Join(dataDir, graph.FileName)
	before, err := hash.File(path)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMapUnavailable, err)
	}
	if before != want {
		return fmt.Errorf("%w: graph %s is not the review's", ErrMapUnavailable, before)
	}
	g, err := graph.LoadGraph(path)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMapUnavailable, err)
	}
	// The file read must be the one hashed: a graph replaced in between
	// (a review running now) is not this review's.
	if after, err := hash.File(path); err != nil || after != want {
		return fmt.Errorf("%w: the graph changed while it was read", ErrMapUnavailable)
	}
	v.mapNodes = make(map[string]graph.Node, len(g.Nodes))
	for _, n := range g.Nodes {
		v.mapNodes[n.ID] = n
	}
	v.mapServices = mcpServicesOf(*v, v.mapNodes)
	// The service each key opens, which groups the keys' findings into
	// problems as the report does.
	v.credServices = credServicesOf(&g)
	v.shellSources = shellSourcesOf(&g)
	return nil
}

// mcpCatalogService is the catalog service of an MCP server, as the map names it.
type mcpCatalogService struct{ Service, Category string }

// mcpServicesOf are the catalog services of the review's MCP servers, by
// server node, for a graph read back from its file, which does not keep the
// catalog match (graph.Node.ExternalAction): each mcp_external_action
// finding names its server among its evidence nodes and its service in its
// parameters, and the agent's services list gives the category. A catalog
// server with no such finding (read-only, denied, or asked before use) only
// appears on the map through the agents' services list, which already names
// it, so it is not needed here.
func mcpServicesOf(v V2, nodes map[string]graph.Node) map[string]mcpCatalogService {
	category := map[string]string{}
	for _, a := range v.AgentsOverview {
		for _, s := range a.Services {
			if s.FindingID != nil {
				category[*s.FindingID] = s.Category
			}
		}
	}
	out := map[string]mcpCatalogService{}
	for _, fs := range [][]rules.Finding{v.Findings, v.Dismissed} {
		for _, f := range fs {
			if f.Rule != rules.RuleMCPExternalAction || f.Params.Service == "" {
				continue
			}
			for _, id := range f.Evidence.Nodes {
				if n, ok := nodes[id]; ok && n.Kind == graph.KindAgent && n.Type == graph.AgentMCPServer {
					out[id] = mcpCatalogService{Service: f.Params.Service, Category: category[f.ID]}
				}
			}
		}
	}
	return out
}

// WindowMap is the map as RosmarOps's window receives it, on its standard
// input. Available is false when the review's graph could not be used: the
// window then draws no map and shows Unavailable. Everything a person reads
// in it comes translated from the catalog or is the configuration's own name,
// as plain text; the findings' detail stays in the window's own list.
type WindowMap struct {
	Available   bool   `json:"available"`
	Unavailable string `json:"unavailable,omitempty"`
	// Width is the width the map is placed for, the window's.
	Width    float64                  `json:"width"`
	View     string                   `json:"view,omitempty"`
	Agents   []mapNode                `json:"agents"`
	Groups   []mapGroup               `json:"groups"`
	Outside  []mapNode                `json:"outside"`
	Folded   []mapNode                `json:"folded,omitempty"`
	Home     *WindowHome              `json:"home,omitempty"`
	Vis      map[string]string        `json:"vis"`
	Lines    []WindowLine             `json:"lines"`
	Findings map[string]WindowFinding `json:"findings"`
	Lit      map[string]mapLit        `json:"lit"`
	Layout   *mapLayout               `json:"layout,omitempty"`
	Text     map[string]string        `json:"text"`
	// LineFindings are, for each drawn line, the findings on the lines it
	// stands for, and LineText what a drawn line with no finding means.
	LineFindings map[string][]string `json:"line_findings"`
	LineText     map[string]string   `json:"line_text"`
	// model is the map as computed, kept to place it again for another
	// width (Relayout); never sent.
	model *mapModel
}

// Relayout is the map placed for a window w points wide: the same
// elements and lines, laid out again by the same code.
func (m WindowMap) Relayout(w float64) WindowMap {
	if m.model == nil {
		m.Width = w
		return m
	}
	y := m.model.layout(w, m.model.Drawn)
	m.Width, m.Layout = w, &y
	return m
}

// WindowHome is the home view's devices, by type, and whether a network
// the person confirmed was scanned.
type WindowHome struct {
	On    bool       `json:"on"`
	Types []mapGroup `json:"types"`
}

// WindowLine is a line as drawn: its colour, the model's lines it stands
// for, whether a finding on it is fixed with «Fix it» (the blue dot) and
// whether it is fine because the person fixed it with RosmarOps.
type WindowLine = mapDrawn

// WindowFinding is a finding on the map: its colour, its title, its two
// ends, whether «Fix it» fixes it, and how to fix it by hand as plain text
// (the report's own fix, without its markup).
type WindowFinding struct {
	Sev     string `json:"sev"`
	Title   string `json:"title"`
	From    string `json:"from"`
	To      string `json:"to,omitempty"`
	Fixable bool   `json:"fixable"`
	How     string `json:"how,omitempty"`
}

// BuildWindowMap is the map of a review read back with ReadV2 and given its
// graph with LoadMapGraph, placed for a window w points wide; home is the
// home's last scan (nil when there is none). Without the graph, the map is
// not available and says so in the person's language.
func BuildWindowMap(v V2, cat catalog.Catalog, homeDir string, home *Home, w float64) WindowMap {
	if v.mapNodes == nil {
		return WindowMap{Unavailable: cat.Text("map.window.unavailable", nil), Width: w}
	}
	v.Home = home
	c := htmlCtx{v: v, cat: cat, home: homeDir, rows: credRows(v), score: map[string]*index.AgentIndex{}}
	for i := range v.Index.Agents {
		c.score[v.Index.Agents[i].AgentID] = &v.Index.Agents[i]
	}
	m, ok := c.buildMap()
	if !ok {
		return WindowMap{Unavailable: cat.Text("map.window.unavailable", nil), Width: w}
	}
	out := WindowMap{
		Available: true, Width: w, View: m.View,
		Agents: m.Agents, Groups: m.Groups, Outside: m.Outside, Folded: m.Folded,
		Vis: m.Vis, Lit: m.Lit, Text: m.Text,
		Lines: []WindowLine{}, Findings: map[string]WindowFinding{},
	}
	if m.Home != nil {
		out.Home = &WindowHome{On: m.Home.On, Types: m.Home.Types}
	}
	add := func(id string, f mapFinding) {
		out.Findings[id] = WindowFinding{Sev: f.Sev, Title: f.Title, From: f.From, To: f.To, Fixable: f.Guard, How: plainText(f.Fix)}
	}
	for id, f := range m.Findings {
		add(id, f)
	}
	if m.Home != nil {
		for id, f := range m.Home.Findings {
			add(id, f)
		}
	}
	out.Lines = append(out.Lines, m.Drawn...)
	out.LineFindings, out.LineText = map[string][]string{}, map[string]string{}
	byID := make(map[string]mapLine, len(m.Lines))
	for _, l := range m.Lines {
		byID[l.ID] = l
	}
	for _, d := range m.Drawn {
		fs := []string{}
		for _, id := range d.Lines {
			l := byID[id]
			fs = append(fs, l.Findings...)
			if out.LineText[d.ID] == "" && l.Text != "" {
				out.LineText[d.ID] = l.Text
			}
		}
		out.LineFindings[d.ID] = fs
	}
	out.model = &m
	return out.Relayout(w)
}

// plainText is an HTML fragment of the report as plain text: a line break
// for each paragraph, item, heading or block, the tags dropped and the
// entities read. Only for the report's own fragments, whose text comes
// from the catalog and the configuration, escaped.
func plainText(frag string) string {
	var b strings.Builder
	in := false
	var tag strings.Builder
	for _, r := range frag {
		switch {
		case r == '<':
			in = true
			tag.Reset()
		case r == '>' && in:
			in = false
			name := ""
			if fs := strings.Fields(tag.String()); len(fs) > 0 {
				name = strings.ToLower(strings.Trim(fs[0], "/"))
			}
			switch name {
			case "p", "li", "pre", "h3", "h4", "div", "br", "ol", "ul", "summary", "details":
				b.WriteByte('\n')
			}
		case in:
			tag.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	lines := strings.Split(html.UnescapeString(b.String()), "\n")
	out := lines[:0]
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
