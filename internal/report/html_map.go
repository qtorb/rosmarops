package report

import (
	_ "embed"
	"encoding/json"
	"html"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/untrusted"
)

// The report as a map: the first screen drawn as this computer, with the
// projects' folders and the files and keys in them inside its screen, the
// agents as apps in a bar at its bottom, and the services outside above it.
// A line goes from each agent to what it can reach, coloured by the worst
// finding between them. Choosing an agent, a file or a service shows what it
// can do (level 2); choosing a line or a finding shows its proof, what we do
// not know and how to fix it (level 3).
//
// The map is built here, in Go, from the graph and the findings this review
// already has: the page's script only draws it. It carries no value that the
// list does not already show: names, the files' places, and the same
// escaped fragments the list renders. Without JavaScript the map is not
// shown and the page is the list.
//
// Two views share the map: the computer's, and the home's (html_home.go),
// behind the «My computer / My home» tabs.

//go:embed map.js
var mapJS string

//go:embed map.css
var mapCSS string

// Map element kinds: the shape each one is drawn with.
const (
	mapAgent    = "agent"    // an app in the bar
	mapKey      = "key"      // a diamond: a credential
	mapFile     = "file"     // a sheet: instructions, settings, a script
	mapServer   = "server"   // an MCP server that runs on this computer
	mapService  = "service"  // a cloud: a service outside this computer
	mapHome     = "home"     // a house: a service that controls a home
	mapInternet = "internet" // a cloud: anywhere on the internet
	mapMore     = "more"     // «+N more»: what does not fit
)

// Line and node severities, as the map draws them.
const (
	mapRed = "red" // acts without asking you: thick red with a halo
	mapAmb = "amb" // to review: medium amber
	mapOK  = "ok"  // fine: thin dotted green
)

// Limits before the map groups: the list below always keeps everything.
const (
	mapMaxAgents  = 6  // apps in the bar
	mapMaxOutside = 10 // services above the screen
	mapMaxInside  = 8  // files and keys in one folder
	mapMaxGroups  = 4  // folders on the screen
)

// The map's views.
const (
	mapViewComputer = "computer"
	mapViewHome     = "home"
)

// mapModel is what the page's script draws.
type mapModel struct {
	View     string                `json:"view"`
	Agents   []mapNode             `json:"agents"`
	Groups   []mapGroup            `json:"groups"`
	Outside  []mapNode             `json:"outside"`
	Lines    []mapLine             `json:"lines"`
	Findings map[string]mapFinding `json:"findings"`
	Text     map[string]string     `json:"text"`
	// Home is the «My home» view, drawn over the same map.
	Home *mapHomeView `json:"home"`
	// Folded are the elements a «+N more» stands for, not drawn: kept so
	// the lists and panels can name them (a finding of an agent past the
	// bar's six, the elements a «+N more» lists).
	Folded []mapNode `json:"folded,omitempty"`
	// Vis is, for every element, the element drawn for it: itself, or the
	// «+N more» that stands for it.
	Vis map[string]string `json:"vis"`
	// Drawn are the lines as drawn, and Lit what each choice lights.
	Drawn []mapDrawn        `json:"drawn"`
	Lit   map[string]mapLit `json:"lit"`
	// Layouts is where everything goes, one layout for each width the page
	// is laid out for (mapPageWidths).
	Layouts []mapLayout `json:"layouts"`
}

// mapGroup is a folder window on the screen.
type mapGroup struct {
	ID    string    `json:"id"`
	Label string    `json:"label"`
	Items []mapNode `json:"items"`
	// More is, for a device type of the home with more devices than it
	// draws, the «+N more» that stands for the rest.
	More *mapNode `json:"more,omitempty"`
}

// mapNode is an element of the map.
type mapNode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Short string `json:"short,omitempty"` // an agent's two letters
	Kind  string `json:"kind"`
	Sev   string `json:"sev"`
	// Kicker and Sum are level 2's lines under its name, plain text.
	Kicker string `json:"kicker"`
	Sum    string `json:"sum,omitempty"`
	// Findings are the findings about the element alone, with no line: an
	// agent's own settings, a key saved in git.
	Findings []string `json:"findings,omitempty"`
	// Hidden are, for a «+N more» node, the elements it stands for.
	Hidden []string `json:"hidden,omitempty"`
	// Home is a home device's card.
	Home *mapDevice `json:"home,omitempty"`
}

// mapLine is a line from an agent to an element.
type mapLine struct {
	ID       string   `json:"id"`
	From     string   `json:"from"`
	To       string   `json:"to"`
	Sev      string   `json:"sev"`
	Findings []string `json:"findings,omitempty"`
	// Text says what a line with no finding means (a service the agent asks
	// before using), plain text.
	Text string `json:"text,omitempty"`
	// Fixed: a finding on this line went away since the last check after
	// the person fixed it with RosmarOps, and nothing else on it is pending.
	Fixed bool `json:"fixed,omitempty"`
}

// mapFinding is level 3: escaped HTML fragments, the same the list renders.
type mapFinding struct {
	Sev     string `json:"sev"`
	Title   string `json:"title"`
	From    string `json:"from"`
	To      string `json:"to,omitempty"`
	Where   string `json:"where"`
	Meaning string `json:"meaning"`
	Unknown string `json:"unknown"`
	Fix     string `json:"fix"`
	// Guard: `rosmarops fix` fixes it with one click (the blue dot, and the
	// panel's block with the command).
	Guard bool `json:"guard,omitempty"`
}

// mapSev is a finding's severity on the map.
func mapSev(f rules.Finding) string {
	if f.Severity == rules.SeverityRed {
		return mapRed
	}
	return mapAmb
}

// worseSev is the worse of two map severities.
func worseSev(a, b string) string {
	rank := map[string]int{mapRed: 3, mapAmb: 2, mapOK: 1, "": 0}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// mapPlace is a location without its line or JSON Pointer: the file.
func mapPlace(loc string) string {
	if i := strings.Index(loc, "#"); i > 0 {
		return loc[:i]
	}
	if i := strings.LastIndex(loc, ":"); i > 1 && strings.Trim(loc[i+1:], "0123456789") == "" {
		return loc[:i]
	}
	return loc
}

// baseName is the last part of a path, with either separator.
func baseName(p string) string {
	return path.Base(strings.ReplaceAll(p, `\`, "/"))
}

// agentShort is an agent's two letters in the bar: the initials of its first
// two words, or the first two letters of a one-word name.
func agentShort(name string) string {
	var out []rune
	for _, w := range strings.Fields(name) {
		r := []rune(w)
		out = append(out, r[0])
		if len(out) == 2 {
			break
		}
	}
	if len(out) == 1 {
		if r := []rune(strings.Fields(name)[0]); len(r) > 1 {
			out = append(out, r[1])
		}
	}
	return strings.ToUpper(string(out))
}

// mapBuilder gathers the map's elements and lines.
type mapBuilder struct {
	c        htmlCtx
	agents   map[string]*mapNode
	order    []string // agents in the overview's order
	elems    map[string]*mapNode
	group    map[string]string // element → group id
	files    map[string]string // a file's canonical path → its element
	groups   map[string]*mapGroup
	lines    map[[2]string]*mapLine
	findings map[string]mapFinding
}

// newMapBuilder is an empty map for c's review.
func newMapBuilder(c htmlCtx) *mapBuilder {
	return &mapBuilder{
		c: c, agents: map[string]*mapNode{}, elems: map[string]*mapNode{}, group: map[string]string{}, files: map[string]string{},
		groups: map[string]*mapGroup{}, lines: map[[2]string]*mapLine{}, findings: map[string]mapFinding{},
	}
}

// projectOf is the configured project a path is in, "" for none.
func (b *mapBuilder) projectOf(p string) string {
	cp := strings.TrimRight(graph.CanonicalPath(p), "/")
	best := ""
	for _, r := range b.c.v.repoRoots {
		cr := strings.TrimRight(graph.CanonicalPath(r), "/")
		if (cp == cr || strings.HasPrefix(cp, cr+"/")) && len(r) > len(best) {
			best = r
		}
	}
	return best
}

// place puts an element in its folder: its project, or «elsewhere on this
// computer».
func (b *mapBuilder) place(id, file string) {
	root := b.projectOf(file)
	gid, label := "g-else", b.c.cat.Text("map.group.elsewhere", nil)
	if root != "" {
		gid, label = "g-"+strconv.Itoa(len(b.groups)), userPath(root, b.c.home, "~")
		for k, g := range b.groups {
			if g.Label == label {
				gid = k
			}
		}
	}
	if b.groups[gid] == nil {
		b.groups[gid] = &mapGroup{ID: gid, Label: label}
	}
	b.group[id] = gid
}

// agent is the bar's app for an agent node.
func (b *mapBuilder) agent(id string) *mapNode {
	if a, ok := b.agents[id]; ok {
		return a
	}
	name := b.c.agentName(id)
	a := &mapNode{ID: id, Label: untrusted.PlainText(name), Short: agentShort(untrusted.PlainText(name)), Kind: mapAgent, Kicker: b.c.cat.Text("map.kind.agent", nil)}
	if s, ok := b.c.score[id]; ok && s.Value != nil {
		a.Sum = b.c.cat.Text("map.agent.score", map[string]string{"score": strconv.Itoa(*s.Value), "band": b.c.cat.Text("band."+s.Band, nil)})
	}
	b.agents[id] = a
	b.order = append(b.order, id)
	return a
}

// service is the element of a catalog service, outside the computer.
func (b *mapBuilder) service(name, category string) string {
	id := "m-svc-" + strconv.Itoa(len(name)) + "-" + mapID(name)
	if _, ok := b.elems[id]; !ok {
		kind := mapService
		if category == "home" {
			kind = mapHome
		}
		b.elems[id] = &mapNode{ID: id, Label: untrusted.PlainText(name), Kind: kind, Kicker: b.c.cat.Text("map.kind."+kind, nil)}
	}
	return id
}

// mapID is a name made safe for an element id and the page's address.
func mapID(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// element is the map element of a finding's evidence node, "" when the node
// is not drawn (a capability, an agent).
func (b *mapBuilder) element(id string) string {
	n, ok := b.c.v.mapNodes[id]
	if !ok {
		return ""
	}
	switch {
	case n.Kind == graph.KindCredential:
		if _, ok := b.elems[id]; !ok {
			file := ""
			if len(n.Locations) > 0 {
				file = mapPlace(n.Locations[0])
			}
			label := serviceDisplay(n.Service)
			if file != "" {
				label = baseName(file)
				if n.Service != "" && n.Service != "unknown" {
					label += " (" + serviceDisplay(n.Service) + ")"
				}
			}
			b.elems[id] = &mapNode{ID: id, Label: untrusted.PlainText(label), Kind: mapKey, Kicker: b.c.cat.Text("map.kind.key", nil), Sum: userPath(file, b.c.home, "~")}
			b.place(id, file)
		}
		return id
	case n.Kind == graph.KindResource && n.Type == graph.ResourceExternalService:
		return b.service(n.Origin, "")
	case n.Kind == graph.KindResource && n.Path != "":
		// One element per file, however many resources point into it (a
		// settings file's hooks, the same script for several agents).
		file := mapPlace(n.Path)
		key := "file:" + graph.CanonicalPath(file)
		if e, ok := b.files[key]; ok {
			return e
		}
		b.files[key] = id
		b.elems[id] = &mapNode{ID: id, Label: untrusted.PlainText(baseName(file)), Kind: mapFile, Kicker: b.c.cat.Text("map.kind.file", nil), Sum: userPath(file, b.c.home, "~")}
		b.place(id, file)
		return id
	case n.Kind == graph.KindAgent && n.Type == graph.AgentMCPServer:
		if n.ExternalAction != nil {
			return b.service(n.ExternalAction.Service, n.ExternalAction.Category)
		}
		if s, ok := b.c.v.mapServices[id]; ok {
			return b.service(s.Service, s.Category)
		}
		if _, ok := b.elems[id]; !ok {
			kind := mapServer
			if n.Transport == "http" || n.Transport == "sse" {
				kind = mapService
			}
			b.elems[id] = &mapNode{ID: id, Label: untrusted.PlainText(n.Name), Kind: kind, Kicker: b.c.cat.Text("map.kind."+kind, nil)}
			if kind == mapServer {
				b.place(id, n.ConfigPath)
			}
		}
		return id
	}
	return ""
}

// line adds a finding, or a line with no finding, from an agent to an
// element.
func (b *mapBuilder) line(from, to, sev, findingID, text string) {
	k := [2]string{from, to}
	l := b.lines[k]
	if l == nil {
		l = &mapLine{ID: "l" + strconv.Itoa(len(b.lines)), From: from, To: to}
		b.lines[k] = l
	}
	l.Sev = worseSev(l.Sev, sev)
	if findingID != "" {
		l.Findings = append(l.Findings, findingID)
	} else if l.Text == "" {
		l.Text = text
	}
}

// fragment renders one of the list's pieces for a finding into a string.
func (c htmlCtx) fragment(draw func(c htmlCtx)) string {
	var sb strings.Builder
	sub := c
	sub.sb, sub.fixes, sub.soleRow, sub.inMap = &sb, nil, true, true
	draw(sub)
	return sb.String()
}

// addFinding records a finding's level 3.
func (b *mapBuilder) addFinding(f rules.Finding, from, to string) {
	c := b.c
	what := c.impact(f)
	if what == "" {
		what = html.EscapeString(c.meaningText(f))
	}
	b.findings[f.ID] = mapFinding{
		Sev: mapSev(f), Title: c.titleText(f), From: from, To: to,
		Where:   c.fragment(func(s htmlCtx) { s.findingWhere(f) }),
		Meaning: what,
		Unknown: c.fragment(func(s htmlCtx) { s.assumptions(f) }),
		Fix:     c.fragment(func(s htmlCtx) { s.renderRowFix(f) }),
		Guard:   c.guardFixable(f),
	}
}

// buildMap is the map of this review; false when there is no graph (a
// report read back from its JSON), and then the page is the list alone.
func (c htmlCtx) buildMap() (mapModel, bool) {
	if c.v.mapNodes == nil {
		return mapModel{}, false
	}
	b := newMapBuilder(c)
	for _, a := range c.v.AgentsOverview {
		if a.Evaluated {
			b.agent(a.AgentID)
		}
	}
	for _, f := range c.pendingFindings() {
		// The agents a finding is about: its first evidence nodes when they
		// are AI clients. A finding about a server or a hook alone (a
		// malicious package, a project hook) has none and sits on its element.
		agents := []string{}
		start := 0
		if !rules.IsMachineFinding(f) {
			for _, id := range rules.FindingAgentIDs(f) {
				if n, ok := c.v.mapNodes[id]; ok && n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient {
					agents = append(agents, id)
				}
			}
			start = len(agents)
		}
		to := ""
		for _, id := range f.Evidence.Nodes[min(start, len(f.Evidence.Nodes)):] {
			if to = b.element(id); to != "" {
				break
			}
		}
		from := ""
		if len(agents) > 0 {
			from = agents[0]
		}
		b.addFinding(f, from, to)
		switch {
		case len(agents) > 0 && to != "":
			for _, a := range agents {
				b.agent(a)
				b.line(a, to, mapSev(f), f.ID, "")
			}
		case len(agents) > 0:
			for _, a := range agents {
				n := b.agent(a)
				n.Findings = append(n.Findings, f.ID)
				n.Sev = worseSev(n.Sev, mapSev(f))
			}
		case to != "":
			n := b.elems[to]
			n.Findings = append(n.Findings, f.ID)
			n.Sev = worseSev(n.Sev, mapSev(f))
		}
	}
	b.fixedLines()
	// What each agent does with no finding: the services it uses and
	// whether it sends data out, from «how your agents work».
	for _, a := range c.v.AgentsOverview {
		if !a.Evaluated {
			continue
		}
		p := map[string]string{"agent": a.Agent}
		for _, s := range a.Services {
			if s.FindingID != nil || s.Approval == "deny" {
				continue
			}
			to := b.service(s.Service, s.Category)
			sev, key := mapOK, "map.line.service."+s.Approval
			if s.Approval != "person" && s.Access != "read_only" {
				// Writes without the person and no finding for it: to review.
				sev, key = mapAmb, "map.line.service.writes"
			}
			q := map[string]string{"agent": a.Agent, "service": s.Service}
			b.line(a.AgentID, to, sev, "", c.cat.Text(key, q))
		}
		for _, r := range a.Rows {
			if r.Row != rules.RowSendsOut {
				continue
			}
			sev := ""
			switch r.Decider {
			case rules.DeciderNobody, rules.DeciderModel:
				sev = mapAmb
			case rules.DeciderYou:
				sev = mapOK
			}
			if sev == "" {
				continue
			}
			id := "m-internet"
			if _, ok := b.elems[id]; !ok {
				b.elems[id] = &mapNode{ID: id, Label: c.cat.Text("map.internet", nil), Kind: mapInternet, Kicker: c.cat.Text("map.kind.internet", nil)}
			}
			b.line(a.AgentID, id, sev, "", c.cat.Text("map.line.sends_out."+r.Decider, p))
		}
	}
	return b.model(), true
}

// fixedLines marks «Fixed by you» the lines of findings that went away since
// the last check after the person fixed them with RosmarOps: the fix log
// (~/.rosmarops/guard/log.jsonl, only read) has that finding's fix, not
// undone, and its agent and element are still on the map. A line with a
// finding still pending keeps that finding's colour.
func (b *mapBuilder) fixedLines() {
	c := b.c
	if c.home == "" {
		return
	}
	for _, r := range c.v.resolved {
		f := r.Finding
		if f == nil || rules.IsMachineFinding(*f) {
			continue
		}
		plan, err := guard.PlanFor(*f, c.home, os.Getenv)
		if err != nil || !guard.HasFix(c.home, f.ID, plan.Path) {
			continue
		}
		var agents []string
		for _, id := range rules.FindingAgentIDs(*f) {
			if n, ok := c.v.mapNodes[id]; ok && n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient {
				agents = append(agents, id)
			}
		}
		if len(agents) == 0 {
			continue
		}
		to := ""
		for _, id := range f.Evidence.Nodes[min(len(agents), len(f.Evidence.Nodes)):] {
			if to = b.element(id); to != "" {
				break
			}
		}
		if to == "" {
			continue
		}
		for _, a := range agents {
			b.agent(a)
			k := [2]string{a, to}
			if l := b.lines[k]; l != nil && l.Sev != mapOK {
				continue
			}
			b.line(a, to, mapOK, "", c.cat.Text("guard.map.fixed", nil))
			b.lines[k].Fixed = true
		}
	}
}

// model lays the gathered elements into the map's regions, worst first, and
// folds what does not fit into «+N more».
func (b *mapBuilder) model() mapModel {
	c := b.c
	for _, l := range b.lines {
		if a := b.agents[l.From]; a != nil {
			a.Sev = worseSev(a.Sev, l.Sev)
		}
		if e := b.elems[l.To]; e != nil {
			e.Sev = worseSev(e.Sev, l.Sev)
		}
	}
	rank := map[string]int{mapRed: 0, mapAmb: 1, mapOK: 2, "": 3}
	byWorst := func(ns []mapNode) {
		sort.SliceStable(ns, func(i, j int) bool { return rank[ns[i].Sev] < rank[ns[j].Sev] })
	}
	var folded []mapNode
	fold := func(ns []mapNode, max int, id string) []mapNode {
		if len(ns) <= max {
			return ns
		}
		more := mapNode{ID: id, Kind: mapMore, Kicker: c.cat.Text("map.kind.more", nil)}
		for _, n := range ns[max-1:] {
			folded = append(folded, n)
			more.Hidden = append(more.Hidden, n.ID)
			more.Sev = worseSev(more.Sev, n.Sev)
		}
		more.Label = c.cat.Text("map.more", map[string]string{"n": strconv.Itoa(len(more.Hidden))})
		return append(ns[:max-1:max-1], more)
	}
	var agents []mapNode
	for _, id := range b.order {
		agents = append(agents, *b.agents[id])
	}
	byWorst(agents)
	m := mapModel{View: mapViewComputer, Findings: b.findings, Text: c.mapTexts(), Home: c.buildHome()}
	m.Agents = fold(agents, mapMaxAgents, "m-more-agents")

	var outside []mapNode
	inside := map[string][]mapNode{}
	ids := make([]string, 0, len(b.elems))
	for id := range b.elems {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		n := *b.elems[id]
		if g, ok := b.group[id]; ok {
			inside[g] = append(inside[g], n)
		} else {
			outside = append(outside, n)
		}
	}
	byWorst(outside)
	m.Outside = fold(outside, mapMaxOutside, "m-more-outside")

	var groups []mapGroup
	for gid, g := range b.groups {
		items := inside[gid]
		byWorst(items)
		g.Items = fold(items, mapMaxInside, "m-more-"+gid)
		groups = append(groups, *g)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		wi, wj := groupSev(groups[i]), groupSev(groups[j])
		if wi != wj {
			return rank[wi] < rank[wj]
		}
		if (groups[i].ID == "g-else") != (groups[j].ID == "g-else") {
			return groups[j].ID == "g-else"
		}
		return groups[i].Label < groups[j].Label
	})
	if len(groups) > mapMaxGroups {
		rest := mapGroup{ID: "g-more", Label: c.cat.Text("map.group.more", map[string]string{"n": strconv.Itoa(len(groups) - mapMaxGroups + 1)})}
		var all []mapNode
		for _, g := range groups[mapMaxGroups-1:] {
			all = append(all, g.Items...)
		}
		byWorst(all)
		rest.Items = fold(all, mapMaxInside, "m-more-g-more")
		groups = append(groups[:mapMaxGroups-1:mapMaxGroups-1], rest)
	}
	m.Groups = groups
	m.Folded = folded

	lines := make([]mapLine, 0, len(b.lines))
	for _, l := range b.lines {
		lines = append(lines, *l)
	}
	sort.Slice(lines, func(i, j int) bool {
		if rank[lines[i].Sev] != rank[lines[j].Sev] {
			return rank[lines[i].Sev] > rank[lines[j].Sev] // red drawn last, on top
		}
		return lines[i].ID < lines[j].ID
	})
	for i := range lines {
		lines[i].ID = "l" + strconv.Itoa(i)
	}
	m.Lines = lines
	// Empty regions are empty lists, never null: the page's script walks
	// every region of the map.
	if m.Agents == nil {
		m.Agents = []mapNode{}
	}
	if m.Outside == nil {
		m.Outside = []mapNode{}
	}
	if m.Groups == nil {
		m.Groups = []mapGroup{}
	}
	m.finish(func(n int) string { return c.cat.Text("home.more", map[string]string{"n": strconv.Itoa(n)}) })
	return m
}

// groupSev is a folder's worst element.
func groupSev(g mapGroup) string {
	w := ""
	for _, n := range g.Items {
		w = worseSev(w, n.Sev)
	}
	return w
}

// mapTextKeys are the catalog codes the page's script shows.
var mapTextKeys = []string{
	"map.view.map", "map.view.list", "map.crumb.map", "map.crumb.finding",
	"map.level1", "map.level1.counts", "map.level1.hint", "map.level1.all", "map.level2.can", "map.level2.none", "map.level2.hidden",
	"map.level3", "map.level3.proof", "map.level3.unknown", "map.level3.fix", "map.level3.open", "map.level3.from",
	"map.sev.red", "map.sev.amb", "map.sev.ok", "map.line.findings",
	"map.aria", "map.screen", "map.copied", "map.copyfail",
	"guard.map.fixable", "guard.map.fixed", "guard.html.console.lead", "guard.fix.button", "guard.html.opens",
}

// mapTexts are the script's texts in the page's language.
func (c htmlCtx) mapTexts() map[string]string {
	out := make(map[string]string, len(mapTextKeys))
	for _, k := range mapTextKeys {
		out[k] = c.cat.Text(k, nil)
	}
	return out
}

// mapKeys are every catalog code of the map.
func mapKeys() []string {
	keys := append([]string{}, mapTextKeys...)
	keys = append(keys,
		"map.title", "map.first", "map.class", "map.crumb.aria", "map.view.aria", "map.legend.red", "map.legend.amb", "map.legend.ok", "map.legend.shapes", "map.note",
		"map.group.elsewhere", "map.group.more", "map.more", "map.internet", "map.agent.score",
		"map.kind.agent", "map.kind.key", "map.kind.file", "map.kind.server", "map.kind.service", "map.kind.home",
		"map.kind.internet", "map.kind.more",
		"map.line.service.person", "map.line.service.nobody", "map.line.service.another_model", "map.line.service.writes",
		"map.line.sends_out.nobody", "map.line.sends_out.model", "map.line.sends_out.you",
	)
	return append(keys, homeKeys()...)
}

// renderMap writes the map's section, at the top of the first screen: the
// score, its class and «Fix this first» above the map, the way back to the
// list, and the map's data for the script. Nothing without a graph.
func (c htmlCtx) renderMap(iss []issue) bool {
	m, ok := c.buildMap()
	if !ok {
		return false
	}
	data, err := json.Marshal(m)
	if err != nil {
		return false
	}
	c.w(`<section class="rmap" id="map" aria-label="%s"><div class="rmap-top">`, c.t("map.title", nil))
	s := c.sheetScore()
	if s.Value != nil {
		class := "—"
		if s.Letter != nil && s.Letter.Class != nil {
			class = *s.Letter.Class
		}
		c.w(`<p class="rmap-score %s"><b>%d</b><span>/100 · %s · %s</span></p>`, bandTone(s.Band), *s.Value, c.t("band."+s.Band, nil),
			c.t("map.class", map[string]string{"class": class}))
	}
	if len(iss) > 0 {
		c.w(`<div class="rmap-first"><b>%s</b><ol>`, c.t("map.first", nil))
		for i, is := range iss {
			if i == 3 {
				break
			}
			c.w(`<li><button type="button" class="rmap-go" data-mapgo="%s">%s</button></li>`, html.EscapeString(firstWorst(is.findings).ID), c.issueTitle(is))
		}
		c.w(`</ol></div>`)
	}
	c.w(`</div><div class="rmap-tabs" role="group" aria-label="%s"><button type="button" data-maptab="%s" aria-pressed="true">%s</button><button type="button" data-maptab="%s" aria-pressed="false">%s</button></div>`,
		c.t("map.tab.aria", nil), mapViewComputer, c.t("map.tab.computer", nil), mapViewHome, c.t("map.tab.home", nil))
	c.w(`<div class="rmap-bar"><nav class="rmap-crumb" aria-label="%s"></nav><div class="rmap-mode" role="group" aria-label="%s"><button type="button" class="b2" data-mapview="map" aria-pressed="true">%s</button><button type="button" class="b2" data-mapview="list" aria-pressed="false">%s</button></div></div>`,
		c.t("map.crumb.aria", nil), c.t("map.view.aria", nil), c.t("map.view.map", nil), c.t("map.view.list", nil))
	c.w(`<div class="rmap-grid"><div><div class="rmap-fig"><svg role="group" aria-label="%s"></svg></div>`, c.t("map.aria", nil))
	// The legend's samples, 24 wide, hidden from screen readers: red, amber,
	// the blue dot, fixed (green, dotted and cut) and fine (grey).
	const (
		lgRed  = `<svg width="24" height="16" aria-hidden="true"><path d="M2 8H22" class="lgs" stroke="var(--redfill)" stroke-width="4"/></svg>`
		lgAmb  = `<svg width="24" height="16" aria-hidden="true"><path d="M2 8H22" class="lgs" stroke="var(--ambfill)" stroke-width="2.5"/></svg>`
		lgBlue = `<svg width="24" height="16" aria-hidden="true"><circle cx="12" cy="8" r="8" class="fd1"/><circle cx="12" cy="8" r="3" class="fd0"/></svg>`
		lgFix  = `<svg width="24" height="16" aria-hidden="true"><path d="M2 8H16" class="lgs" stroke="var(--grnfill)" stroke-width="2.5" stroke-dasharray="2 6"/><path d="M19.5 1V15" stroke="var(--grnfill)" stroke-width="3"/></svg>`
		lgOK   = `<svg width="24" height="16" aria-hidden="true"><path d="M2 8H22" class="lgs" stroke="var(--okline)" stroke-width="1.5"/></svg>`
	)
	c.w(`<p class="rmap-legend glg"><span>%s%s</span><span>%s%s</span><span>%s%s</span><span>%s%s</span><span>%s%s</span><span>%s</span></p>`,
		lgRed, c.t("guard.legend.red", nil), lgAmb, c.t("guard.legend.amber", nil), lgBlue, c.t("guard.legend.blue", nil),
		lgFix, c.t("guard.legend.green", nil), lgOK, c.t("map.legend.ok", nil), c.t("map.legend.shapes", nil))
	c.w(`<p class="rmap-legend hlegend"><span class="lg-amb">%s</span><span class="lg-ok">%s</span><span>%s</span></p></div>`,
		c.t("map.legend.amb", nil), c.t("map.legend.ok", nil), c.t("home.legend.dot", nil))
	c.w(`<aside class="rmap-panel" aria-live="polite"></aside></div><p class="rmap-note">%s</p>`, c.t("map.note", nil))
	c.w(`<p class="rmap-note hnote"></p>`)
	c.w(`<script type="application/json" id="map-data">%s</script></section>`, data)
	return true
}

// firstWorst is a problem's first red finding, else its first.
func firstWorst(fs []rules.Finding) rules.Finding {
	for _, f := range fs {
		if f.Severity == rules.SeverityRed {
			return f
		}
	}
	return fs[0]
}
