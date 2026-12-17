package report

import (
	"math"
	"sort"
	"strconv"
)

// The map's geometry, computed once here for every place that draws it: the
// report's page and RosmarOps's own window. Given the model and a width, it
// says which elements are drawn (a folded element is drawn as its «+N
// more»), which lines are drawn between them, what stays lit when the person
// chooses something, and where every element, folder window and line goes.
// The page and the window only draw what this says and handle the person's
// clicks and keys.
//
// The page receives a layout for each width in mapPageWidths and draws the
// one closest to the map's width on the same side of 560 points (under it,
// the map is drawn narrow). At any other width the page scales that drawing,
// and the list is chosen so the scale stays between 0.95 and 1.05 for every
// window from 320 to 1920 points wide, where the map is 286 to 826 points.
// 356 and 599 are the map's width on a 390-point phone and on a screen 1040
// points wide or more, so there the page is drawn at its exact width.

// Map widths the report's page is laid out for.
const (
	mapWideWidth   = 599 // the map's width on a screen 1040 points wide or more
	mapNarrowWidth = 356 // the map's width on a phone 390 points wide
	mapNarrowBelow = 560 // under this width the map is drawn narrow
)

// mapPageWidths are the widths of the page's layouts, narrow and wide.
var mapPageWidths = []float64{
	294, 323, mapNarrowWidth, 363, 400, 440, 484, 533,
	560, mapWideWidth, 651, 716, 787,
}

// pageLayoutWidth is the layout width the page draws a map w points wide
// with: the closest one on the same side of mapNarrowBelow, the narrower on
// a tie. map.js chooses the same way.
func pageLayoutWidth(w float64) float64 {
	best := -1.0
	for _, l := range mapPageWidths {
		if (l < mapNarrowBelow) != (w < mapNarrowBelow) {
			continue
		}
		if best < 0 || math.Abs(w-l) < math.Abs(w-best) {
			best = l
		}
	}
	return best
}

// homeMaxPerType is how many devices of one type the home view draws before
// folding the rest into «+N more».
const homeMaxPerType = 12

// mapDrawn is a line as drawn: between two drawn elements, standing for
// every line of the model between them (several when an end is a «+N
// more»), coloured by the worst.
type mapDrawn struct {
	ID    string   `json:"id"`
	From  string   `json:"from"`
	To    string   `json:"to"`
	Sev   string   `json:"sev"`
	Lines []string `json:"lines"`
	// Fixable: a pending finding on it is fixed with one click (the blue
	// dot). Fixed: it is fine because the person fixed it with RosmarOps
	// since the last check (green, dotted and cut, «Fixed by you»).
	Fixable bool `json:"fixable,omitempty"`
	Fixed   bool `json:"fixed,omitempty"`
}

// mapLit is what stays lit for one choice: drawn elements and drawn lines.
type mapLit struct {
	Nodes []string `json:"n"`
	Lines []string `json:"l"`
}

// mapLayout is the geometry of both views for one width.
type mapLayout struct {
	Computer mapComputerLayout `json:"computer"`
	Home     mapHomeLayout     `json:"home"`
}

// mapPoint is a position.
type mapPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	// Top marks a service above the screen: lines reach it from below.
	Top bool `json:"top,omitempty"`
}

// mapCurve is a drawn line's cubic curve: start, two control points, end.
type mapCurve [8]float64

// mapWindow is a folder window on the screen.
type mapWindow struct {
	ID string  `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	W  float64 `json:"w"`
	H  float64 `json:"h"`
	// TitleMax is how many characters of the folder's name fit its bar.
	TitleMax int `json:"tmax"`
}

// mapComputerLayout is the computer view: the screen's frame, the folder
// windows, the bar of agents, every drawn element and every drawn line.
type mapComputerLayout struct {
	W       float64             `json:"w"`
	H       float64             `json:"h"`
	Narrow  bool                `json:"narrow"`
	Top     float64             `json:"top"`
	L       float64             `json:"l"`
	R       float64             `json:"r"`
	Pad     float64             `json:"pad"`
	Bottom  float64             `json:"bottom"`
	DockY   float64             `json:"dock_y"`
	DockH   float64             `json:"dock_h"`
	Windows []mapWindow         `json:"windows"`
	Pos     map[string]mapPoint `json:"pos"`
	Curves  map[string]mapCurve `json:"curves"`
}

// mapBlock is a block of devices of one type in the home.
type mapBlock struct {
	ID   string  `json:"id"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	Cols int     `json:"cols"`
	// TitleMax is how many characters of the type's name fit over it.
	TitleMax int `json:"tmax"`
	// Items are the devices drawn in it, in order: all of them, or the
	// first ones and the «+N more».
	Items []string `json:"items"`
}

// mapHomeLayout is the home view: the cloud, the roof, the floor and every
// device.
type mapHomeLayout struct {
	W       float64 `json:"w"`
	H       float64 `json:"h"`
	Narrow  bool    `json:"narrow"`
	L       float64 `json:"l"`
	R       float64 `json:"r"`
	Pad     float64 `json:"pad"`
	CloudY  float64 `json:"cloud_y"`
	RoofTop float64 `json:"roof_top"`
	Eave    float64 `json:"eave"`
	Floor   float64 `json:"floor"`
	// CloudMax is how many characters of the cloud's sentence fit.
	CloudMax int                 `json:"cloud_tmax"`
	Blocks   []mapBlock          `json:"blocks"`
	Pos      map[string]mapPoint `json:"pos"`
}

// sevRank orders severities the way the map sorts them: red first.
var sevRank = map[string]int{mapRed: 0, mapAmb: 1, mapOK: 2, "": 3}

// foldHome folds each device type past homeMaxPerType into «+N more», which
// stands for the devices it hides and carries the worst of their colours.
func (m *mapModel) foldHome(more func(n int) string) {
	if m.Home == nil {
		return
	}
	for i := range m.Home.Types {
		g := &m.Home.Types[i]
		if len(g.Items) <= homeMaxPerType {
			g.More = nil
			continue
		}
		n := &mapNode{ID: "home-more-" + g.ID, Label: more(len(g.Items) - homeMaxPerType + 1), Kind: mapMore, Kicker: g.Label}
		for _, d := range g.Items[homeMaxPerType-1:] {
			n.Hidden = append(n.Hidden, d.ID)
			n.Sev = worseSev(orOK(n.Sev), d.Sev)
		}
		g.More = n
	}
}

// orOK is s, or ok when s is empty.
func orOK(s string) string {
	if s == "" {
		return mapOK
	}
	return s
}

// homeDrawn are a device type's drawn devices: all of them, or the first
// ones and the «+N more».
func homeDrawn(g mapGroup) []mapNode {
	if g.More == nil {
		return g.Items
	}
	return append(append([]mapNode{}, g.Items[:homeMaxPerType-1]...), *g.More)
}

// nodes is every element of the model by id, drawn or folded, and for each
// the id of the element drawn for it: itself, or its «+N more».
func (m *mapModel) nodes() (map[string]*mapNode, map[string]string) {
	all, vis := map[string]*mapNode{}, map[string]string{}
	add := func(n *mapNode) { all[n.ID], vis[n.ID] = n, n.ID }
	for i := range m.Agents {
		add(&m.Agents[i])
	}
	for i := range m.Outside {
		add(&m.Outside[i])
	}
	for i := range m.Groups {
		for j := range m.Groups[i].Items {
			add(&m.Groups[i].Items[j])
		}
	}
	if m.Home != nil {
		for i := range m.Home.Types {
			g := &m.Home.Types[i]
			for j := range g.Items {
				add(&g.Items[j])
			}
			if g.More != nil {
				add(g.More)
			}
		}
	}
	for id, n := range all {
		for _, h := range n.Hidden {
			vis[h] = id
		}
	}
	return all, vis
}

// drawnLines are the lines as drawn: between drawn ends, merged when a «+N
// more» stands for several elements, red last so it is drawn on top.
func (m *mapModel) drawnLines(vis map[string]string) []mapDrawn {
	var list []mapDrawn
	at := map[string]int{}
	for _, l := range m.Lines {
		f, to := vis[l.From], vis[l.To]
		if f == "" || to == "" {
			continue
		}
		k := f + ">" + to
		i, ok := at[k]
		if !ok {
			i = len(list)
			at[k] = i
			list = append(list, mapDrawn{ID: "d" + strconv.Itoa(i), From: f, To: to})
		}
		list[i].Sev = worseSev(orOK(list[i].Sev), l.Sev)
		list[i].Lines = append(list[i].Lines, l.ID)
		list[i].Fixed = list[i].Fixed || l.Fixed
		for _, id := range l.Findings {
			list[i].Fixable = list[i].Fixable || m.Findings[id].Guard
		}
	}
	for i := range list {
		list[i].Fixed = list[i].Fixed && list[i].Sev == mapOK
	}
	// Drawn in this order, the last on top: fine, fixed, amber, red.
	rank := func(d mapDrawn) int {
		r := 2 * (3 - sevRank[d.Sev])
		if d.Fixed {
			r++
		}
		return r
	}
	sort.SliceStable(list, func(i, j int) bool { return rank(list[i]) < rank(list[j]) })
	return list
}

// litSets is what stays lit for every choice the person can make: an
// element ("n:" and its id, folded or not), a line of the model ("l:") or a
// finding ("f:").
func (m *mapModel) litSets(all map[string]*mapNode, vis map[string]string, drawn []mapDrawn) map[string]mapLit {
	out := map[string]mapLit{}
	sets := func(nodes map[string]bool, lines map[string]bool) mapLit {
		l := mapLit{Nodes: []string{}, Lines: []string{}}
		for id := range nodes {
			l.Nodes = append(l.Nodes, id)
		}
		for id := range lines {
			l.Lines = append(l.Lines, id)
		}
		sort.Strings(l.Nodes)
		sort.Strings(l.Lines)
		return l
	}
	for id := range all {
		v := vis[id]
		nodes, lines := map[string]bool{v: true}, map[string]bool{}
		for _, d := range drawn {
			if d.From == v || d.To == v {
				lines[d.ID], nodes[d.From], nodes[d.To] = true, true, true
			}
		}
		out["n:"+id] = sets(nodes, lines)
	}
	// The drawn lines a set of model lines lights, and their ends.
	light := func(ls []string, nodes, lines map[string]bool) {
		for _, d := range drawn {
			for _, id := range ls {
				for _, x := range d.Lines {
					if x == id {
						lines[d.ID], nodes[d.From], nodes[d.To] = true, true, true
					}
				}
			}
		}
	}
	for _, l := range m.Lines {
		nodes, lines := map[string]bool{}, map[string]bool{}
		light([]string{l.ID}, nodes, lines)
		out["l:"+l.ID] = sets(nodes, lines)
	}
	finding := func(id string, f mapFinding) {
		var ls []string
		for _, l := range m.Lines {
			for _, x := range l.Findings {
				if x == id {
					ls = append(ls, l.ID)
				}
			}
		}
		nodes, lines := map[string]bool{}, map[string]bool{}
		for _, e := range []string{f.From, f.To} {
			if e != "" && vis[e] != "" {
				nodes[vis[e]] = true
			}
		}
		light(ls, nodes, lines)
		out["f:"+id] = sets(nodes, lines)
	}
	for id, f := range m.Findings {
		finding(id, f)
	}
	if m.Home != nil {
		for id, f := range m.Home.Findings {
			finding(id, f)
		}
	}
	return out
}

// layout is the geometry of both views for a map width.
func (m *mapModel) layout(w float64, drawn []mapDrawn) mapLayout {
	return mapLayout{Computer: m.computerLayout(w, drawn), Home: m.homeLayout(w)}
}

// computerLayout places the computer view for a map width: the services
// outside in rows above the screen, the folder windows on it, one or two to
// a row, the agents spread over the bar at its bottom, and a curve for each
// drawn line, from the agent up to what it reaches.
func (m *mapModel) computerLayout(w float64, drawn []mapDrawn) mapComputerLayout {
	narrow := w < mapNarrowBelow
	pick := func(n, wide float64) float64 {
		if narrow {
			return n
		}
		return wide
	}
	out := mapComputerLayout{W: w, Narrow: narrow, Pos: map[string]mapPoint{}, Curves: map[string]mapCurve{}, Windows: []mapWindow{}}
	nOut := float64(len(m.Outside))
	cols := math.Max(1, math.Min(nOut, pick(3, 5)))
	orow := pick(86, 96)
	orows := math.Ceil(nOut / cols)
	top := 16.0
	if len(m.Outside) > 0 {
		top = 14 + orows*orow
	}
	l := math.Max(8, w*.03)
	r := w - l
	pad := pick(12, 18)
	gcols := 1.0
	if !narrow {
		gcols = math.Min(math.Max(float64(len(m.Groups)), 1), 2)
	}
	gw := (r - l - 2*pad - (gcols-1)*pad) / gcols
	iw, ih := pick(86, 110), pick(76, 84)
	y := top + pad + 10
	type place struct {
		g   *mapGroup
		win mapWindow
		per float64
	}
	var places []place
	for start := 0; start < len(m.Groups); start += int(gcols) {
		h := 0.0
		for j := 0; j < int(gcols) && start+j < len(m.Groups); j++ {
			g := &m.Groups[start+j]
			per := math.Max(1, math.Floor((gw-16)/iw))
			n := math.Ceil(float64(len(g.Items)) / per)
			gh := 30 + n*ih + 6
			win := mapWindow{ID: g.ID, X: l + pad + float64(j)*(gw+pad), Y: y, W: gw, H: gh, TitleMax: int(math.Floor(gw / 7.5))}
			places = append(places, place{g: g, win: win, per: per})
			h = math.Max(h, gh)
		}
		y += h + pad
	}
	if len(m.Groups) == 0 {
		y += 40
	}
	dockY := y + pick(34, 46)
	dockH := pick(76, 84)
	bottom := dockY + dockH + 12
	out.H = bottom + 56
	out.Top, out.L, out.R, out.Pad, out.Bottom, out.DockY, out.DockH = top, l, r, pad, bottom, dockY, dockH

	for i, n := range m.Outside {
		row, c, cw := math.Floor(float64(i)/cols), math.Mod(float64(i), cols), w/cols
		out.Pos[n.ID] = mapPoint{X: cw * (c + .5), Y: 14 + row*orow + 30, Top: true}
	}
	for _, p := range places {
		out.Windows = append(out.Windows, p.win)
		cw := (p.win.W - 16) / math.Min(p.per, float64(len(p.g.Items)))
		for i, n := range p.g.Items {
			row, c := math.Floor(float64(i)/p.per), math.Mod(float64(i), p.per)
			out.Pos[n.ID] = mapPoint{X: p.win.X + 8 + cw*(c+.5), Y: p.win.Y + 30 + row*ih + ih/2 - 4}
		}
	}
	dw := (r - l - 2*pad) / math.Max(float64(len(m.Agents)), 1)
	for i, n := range m.Agents {
		out.Pos[n.ID] = mapPoint{X: l + pad + dw*(float64(i)+.5), Y: dockY + dockH/2 - pick(6, 8)}
	}
	for _, d := range drawn {
		a, okA := out.Pos[d.From]
		b, okB := out.Pos[d.To]
		if !okA || !okB {
			continue
		}
		x1, y1, x2, y2 := a.X, a.Y-pick(18, 22), b.X, b.Y+20
		if b.Top {
			out.Curves[d.ID] = mapCurve{x1, y1, x1, top - 6, x2, top - 6, x2, y2}
		} else {
			out.Curves[d.ID] = mapCurve{x1, y1, x1, y1 - 60, x2, y2 + 60, x2, y2}
		}
	}
	return out
}

// homeLayout places the home view for a map width: a block per device type,
// side by side while they fit in the house, a type to a row on a phone.
func (m *mapModel) homeLayout(w float64) mapHomeLayout {
	narrow := w < mapNarrowBelow
	pick := func(n, wide float64) float64 {
		if narrow {
			return n
		}
		return wide
	}
	l := math.Max(8, w*.03)
	r := w - l
	pad := pick(12, 20)
	cloudY := pick(30, 34)
	roofTop := cloudY + pick(44, 50)
	eave := roofTop + pick(56, 72)
	cw, rh := pick(78, 104), pick(84, 92)
	per := math.Max(1, math.Floor((r-l-2*pad)/cw))
	inner := r - l - 2*pad
	bmax := math.Max(1, math.Min(pick(per, 4), per))
	out := mapHomeLayout{
		W: w, Narrow: narrow, L: l, R: r, Pad: pad, CloudY: cloudY, RoofTop: roofTop, Eave: eave,
		CloudMax: int(math.Floor((r - l) / 6.4)), Blocks: []mapBlock{}, Pos: map[string]mapPoint{},
	}
	type block struct {
		b     mapBlock
		items []mapNode
		h     float64
	}
	var blocks []*block
	if m.Home != nil {
		for _, g := range m.Home.Types {
			items := homeDrawn(g)
			c := math.Max(math.Min(float64(len(items)), bmax), 1)
			bw := c * cw
			ids := make([]string, len(items))
			for i, d := range items {
				ids[i] = d.ID
			}
			blocks = append(blocks, &block{
				b: mapBlock{ID: g.ID, W: bw, Cols: int(c), TitleMax: int(math.Max(9, math.Floor((bw-4)/7))), Items: ids}, items: items,
				h: 24 + math.Ceil(float64(len(items))/c)*rh,
			})
		}
	}
	type row struct {
		w  float64
		bs []*block
	}
	var rows []*row
	gap := pick(10, 16)
	for _, b := range blocks {
		if len(rows) == 0 || rows[len(rows)-1].w+gap+b.b.W > inner {
			rows = append(rows, &row{w: b.b.W, bs: []*block{b}})
			continue
		}
		cur := rows[len(rows)-1]
		cur.w += gap + b.b.W
		cur.bs = append(cur.bs, b)
	}
	y := eave + 16
	for _, rw := range rows {
		x, h := w/2-rw.w/2, 0.0
		for _, b := range rw.bs {
			b.b.X, b.b.Y = x, y
			x += b.b.W + gap
			h = math.Max(h, b.h)
		}
		y += h + 6
	}
	out.Floor = math.Max(y+6, eave+120)
	out.H = out.Floor + 24
	for _, b := range blocks {
		out.Blocks = append(out.Blocks, b.b)
		for i, d := range b.items {
			c := float64(b.b.Cols)
			out.Pos[d.ID] = mapPoint{
				X: b.b.X + cw*(math.Mod(float64(i), c)+.5),
				Y: b.b.Y + 24 + math.Floor(float64(i)/c)*rh + rh/2 - 14,
			}
		}
	}
	return out
}

// finish computes, once the model is built, everything the page and the
// window draw it with: the home's folding, which element is drawn for each,
// the drawn lines, what each choice lights and the page's layouts.
func (m *mapModel) finish(more func(n int) string) {
	m.foldHome(more)
	all, vis := m.nodes()
	drawn := m.drawnLines(vis)
	if drawn == nil {
		drawn = []mapDrawn{}
	}
	m.Vis, m.Drawn, m.Lit = vis, drawn, m.litSets(all, vis, drawn)
	m.Layouts = make([]mapLayout, 0, len(mapPageWidths))
	for _, w := range mapPageWidths {
		m.Layouts = append(m.Layouts, m.layout(w, drawn))
	}
}
