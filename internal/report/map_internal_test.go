package report

import (
	"strconv"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
)

// mapCtx is a review with a graph of nodes and the projects roots.
func mapCtx(t *testing.T, nodes map[string]graph.Node, roots ...string) htmlCtx {
	t.Helper()
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	if nodes == nil {
		nodes = map[string]graph.Node{}
	}
	return htmlCtx{v: V2{mapNodes: nodes, repoRoots: roots}, cat: cat, home: "/home/u"}
}

// The map shows at most six agents, ten services outside, eight elements in
// a folder and four folders; the rest go into «+N more», which names what it
// stands for and carries its worst colour.
func TestMapFoldsWhatDoesNotFit(t *testing.T) {
	b := newMapBuilder(mapCtx(t, nil))
	for i := 0; i < 9; i++ {
		b.agent("a" + strconv.Itoa(i))
	}
	for i := 0; i < 13; i++ {
		b.service("svc"+strconv.Itoa(i), "")
	}
	// The last agent is the only red one: it is drawn, the others fold.
	b.line("a8", b.service("svc0", ""), mapRed, "f1", "")
	for i := 0; i < 11; i++ {
		id := "file" + strconv.Itoa(i)
		b.elems[id] = &mapNode{ID: id, Kind: mapFile}
		b.group[id] = "g-0"
	}
	b.groups["g-0"] = &mapGroup{ID: "g-0", Label: "~/p0"}
	for i := 1; i < 6; i++ {
		gid := "g-" + strconv.Itoa(i)
		b.groups[gid] = &mapGroup{ID: gid, Label: "~/p" + strconv.Itoa(i)}
		b.elems["x"+gid] = &mapNode{ID: "x" + gid, Kind: mapFile}
		b.group["x"+gid] = gid
	}
	m := b.model()

	if len(m.Agents) != mapMaxAgents {
		t.Fatalf("agents: %d drawn, want %d", len(m.Agents), mapMaxAgents)
	}
	if m.Agents[0].ID != "a8" {
		t.Errorf("the red agent is not first: %s", m.Agents[0].ID)
	}
	more := m.Agents[mapMaxAgents-1]
	if more.Kind != mapMore || len(more.Hidden) != 9-(mapMaxAgents-1) || more.Label != "+4 more" {
		t.Errorf("agents' «more»: %+v", more)
	}
	if len(m.Outside) != mapMaxOutside || m.Outside[0].Sev != mapRed || len(m.Outside[mapMaxOutside-1].Hidden) != 13-(mapMaxOutside-1) {
		t.Errorf("outside: %d drawn, first %+v, last %+v", len(m.Outside), m.Outside[0], m.Outside[len(m.Outside)-1])
	}
	if len(m.Groups) != mapMaxGroups || m.Groups[mapMaxGroups-1].ID != "g-more" {
		t.Fatalf("groups: %d, last %+v", len(m.Groups), m.Groups[len(m.Groups)-1])
	}
	for _, g := range m.Groups {
		if len(g.Items) > mapMaxInside {
			t.Errorf("folder %s draws %d elements", g.Label, len(g.Items))
		}
		if g.ID == "g-0" && len(g.Items[len(g.Items)-1].Hidden) != 11-(mapMaxInside-1) {
			t.Errorf("folder g-0's «more»: %+v", g.Items[len(g.Items)-1])
		}
	}
	// Every element hidden is still in the model, through its «more».
	hidden := 0
	for _, n := range append(append([]mapNode{}, m.Agents...), m.Outside...) {
		hidden += len(n.Hidden)
	}
	if hidden != 4+4 {
		t.Errorf("hidden agents and services: %d, want 8", hidden)
	}
	// Lines are drawn worst last, so red stays on top.
	if m.Lines[len(m.Lines)-1].Sev != mapRed {
		t.Errorf("the red line is not drawn last: %+v", m.Lines)
	}
}

// One element per file, whatever points into it; a key, a file, a home
// service and a remote server each get their shape, and files sit in their
// project's folder or elsewhere.
func TestMapElements(t *testing.T) {
	nodes := map[string]graph.Node{
		"cred":  {Kind: graph.KindCredential, Service: "stripe", Locations: []string{"/home/u/projects/shop/.env:3"}},
		"hook1": {Kind: graph.KindResource, Path: "/home/u/.claude/settings.json#/hooks/0"},
		"hook2": {Kind: graph.KindResource, Path: "/home/u/.claude/settings.json#/hooks/1"},
		"md":    {Kind: graph.KindResource, Path: "/home/u/projects/shop/CLAUDE.md"},
		"ha":    {Kind: graph.KindAgent, Type: graph.AgentMCPServer, Name: "ha", ExternalAction: &graph.ExternalActionMatch{Service: "Home Assistant", Category: "home"}},
		"rem":   {Kind: graph.KindAgent, Type: graph.AgentMCPServer, Name: "remote", Transport: "http"},
		"loc":   {Kind: graph.KindAgent, Type: graph.AgentMCPServer, Name: "local", ConfigPath: "/home/u/projects/shop/.mcp.json"},
		"cap":   {Kind: graph.KindCapability},
	}
	b := newMapBuilder(mapCtx(t, nodes, "/home/u/projects/shop"))
	if a, c := b.element("hook1"), b.element("hook2"); a != c || b.elems[a].Label != "settings.json" {
		t.Errorf("one settings file: %q %q %+v", a, c, b.elems[a])
	}
	if e := b.elems[b.element("cred")]; e.Kind != mapKey || e.Label != ".env (Stripe)" || e.Sum != "~/projects/shop/.env" {
		t.Errorf("key: %+v", e)
	}
	if e := b.elems[b.element("ha")]; e.Kind != mapHome || e.Label != "Home Assistant" {
		t.Errorf("home: %+v", e)
	}
	if e := b.elems[b.element("rem")]; e.Kind != mapService {
		t.Errorf("remote server: %+v", e)
	}
	if e := b.elems[b.element("loc")]; e.Kind != mapServer {
		t.Errorf("local server: %+v", e)
	}
	b.element("md")
	if b.element("cap") != "" || b.element("missing") != "" {
		t.Error("a capability or an unknown node is drawn")
	}
	if g := b.groups[b.group["cred"]]; g == nil || g.Label != "~/projects/shop" || b.group["md"] != b.group["cred"] || b.group["loc"] != b.group["cred"] {
		t.Errorf("project folder: %+v", b.group)
	}
	if b.group["hook1"] != "g-else" || b.groups["g-else"].Label != "Elsewhere on this computer" {
		t.Errorf("elsewhere: %+v", b.groups["g-else"])
	}
}

func TestMapNames(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Users\u\.claude\settings.json#/hooks/0`: `C:\Users\u\.claude\settings.json`,
		"/home/u/.env:12": "/home/u/.env",
		`C:\x\.env`:       `C:\x\.env`,
	} {
		if got := mapPlace(in); got != want {
			t.Errorf("mapPlace(%q) = %q", in, got)
		}
	}
	for in, want := range map[string]string{"Claude Code": "CC", "Grok Build (ex Cursor)": "GB", "Cline": "CL", "Antigravity CLI": "AC"} {
		if got := agentShort(in); got != want {
			t.Errorf("agentShort(%q) = %q", in, got)
		}
	}
	if baseName(`C:\a\b.json`) != "b.json" {
		t.Error("baseName with backslashes")
	}
}

// A report read back from its JSON has no graph: no map, the page is the
// list.
func TestMapNeedsTheGraph(t *testing.T) {
	c := mapCtx(t, nil)
	c.v.mapNodes = nil
	if _, ok := c.buildMap(); ok {
		t.Error("a map without a graph")
	}
}

// What a «+N more» stands for is not drawn but stays in the model, named, so
// the page and the window can name it: a finding of an agent past the bar's
// six shows its agent, and a «+N more» lists what it hides.
func TestMapKeepsWhatItFoldsNamed(t *testing.T) {
	b := newMapBuilder(mapCtx(t, nil))
	for i := 0; i < 9; i++ {
		b.agent("a" + strconv.Itoa(i))
	}
	for i := 0; i < 13; i++ {
		b.service("svc"+strconv.Itoa(i), "")
	}
	for i := 0; i < 11; i++ {
		id := "file" + strconv.Itoa(i)
		b.elems[id] = &mapNode{ID: id, Kind: mapFile, Label: "f" + strconv.Itoa(i)}
		b.group[id] = "g-0"
	}
	b.groups["g-0"] = &mapGroup{ID: "g-0", Label: "~/p0"}
	m := b.model()

	folded := map[string]mapNode{}
	for _, n := range m.Folded {
		folded[n.ID] = n
	}
	drawn := map[string]bool{}
	var mores []mapNode
	for _, n := range append(append([]mapNode{}, m.Agents...), m.Outside...) {
		drawn[n.ID] = true
		if n.Kind == mapMore {
			mores = append(mores, n)
		}
	}
	for _, g := range m.Groups {
		for _, n := range g.Items {
			drawn[n.ID] = true
			if n.Kind == mapMore {
				mores = append(mores, n)
			}
		}
	}
	if len(mores) != 3 {
		t.Fatalf("«+N more»: %d, want 3 (agents, outside, folder)", len(mores))
	}
	want := 0
	for _, more := range mores {
		for _, id := range more.Hidden {
			want++
			n, ok := folded[id]
			if !ok {
				t.Errorf("%s, hidden by %s, is not kept", id, more.ID)
				continue
			}
			if n.Label == "" {
				t.Errorf("%s is kept without its name", id)
			}
			if drawn[id] {
				t.Errorf("%s is both drawn and folded", id)
			}
		}
	}
	if len(m.Folded) != want {
		t.Errorf("folded: %d, want the %d hidden", len(m.Folded), want)
	}
	if a, ok := folded["a8"]; !ok || a.Kind != mapAgent || a.Label != "a8" {
		t.Errorf("a folded agent: %+v", a)
	}

	// The page's script names folded elements, and a finding or a line with
	// no name for its agent shows no lone «·».
	for _, want := range []string{
		"(M.folded||[]).forEach(function(n){add(n,'folded')});",
		"var nm=f.from?name(f.from):'',who=nm?'<b>'+esc(nm)+'</b> · ':'';",
		"(nm?'<b>'+esc(nm)+'</b> · ':'')+esc(l.text)",
	} {
		if !strings.Contains(mapJS, want) {
			t.Errorf("map.js lacks %s", want)
		}
	}
	if strings.Contains(mapJS, "esc(name(f.from)||'')+'</b> · '") || strings.Contains(mapJS, "<span><b>'+esc(name(l.from))+'</b> · '") {
		t.Error("map.js still writes «·» after an empty name")
	}
}
