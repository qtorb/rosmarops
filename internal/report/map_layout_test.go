package report

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// pageMapWidths is the map's width in the report's page for each window
// width from 320 to 1920 points, in steps of 10, measured in Chromium on
// the page's own CSS: the window less its margins up to 860, half of a two
// column grid from 870, and 599 from 1040.
const pageMapWidths = `320:286 330:296 340:306 350:316 360:326 370:336 380:346 390:356 400:366 410:376
420:386 430:396 440:406 450:416 460:426 470:436 480:446 490:456 500:466 510:476 520:486 530:496 540:506
550:516 560:526 570:536 580:546 590:556 600:566 610:576 620:586 630:596 640:606 650:616 660:626 670:636
680:646 690:656 700:666 710:676 720:686 730:696 740:706 750:716 760:726 770:736 780:746 790:756 800:766
810:776 820:786 830:796 840:806 850:816 860:826 870:495 880:501 890:507 900:513 910:520 920:526 930:532
940:538 950:544 960:550 970:556 980:562 990:568 1000:574 1010:580 1020:586 1030:592`

// mapWidthFor is the map's width in the page for a window width.
func mapWidthFor(t *testing.T, window int) float64 {
	t.Helper()
	if window >= 1040 {
		return mapWideWidth
	}
	for _, f := range strings.Fields(pageMapWidths) {
		w, m, _ := strings.Cut(f, ":")
		if w == strconv.Itoa(window) {
			n, err := strconv.Atoi(m)
			if err != nil {
				t.Fatal(err)
			}
			return float64(n)
		}
	}
	t.Fatalf("no map width measured for a window %d wide", window)
	return 0
}

// For every window from 320 to 1920 points wide, in steps of 10, the page
// draws the map with a layout whose scale stays between 0.95 and 1.05, and
// on the same side of 560 points (narrow or wide) as the map's width.
func TestMapPageScale(t *testing.T) {
	lo, hi := 2.0, 0.0
	for window := 320; window <= 1920; window += 10 {
		w := mapWidthFor(t, window)
		l := pageLayoutWidth(w)
		s := w / l
		lo, hi = math.Min(lo, s), math.Max(hi, s)
		if s < 0.95 || s > 1.05 {
			t.Errorf("window %d: map %v drawn with the layout for %v, scale %.4f", window, w, l, s)
		}
		if (l < mapNarrowBelow) != (w < mapNarrowBelow) {
			t.Errorf("window %d: map %v drawn with the layout for %v, the other side of %d", window, w, l, mapNarrowBelow)
		}
	}
	// Every width the map can have in between, too.
	for w := 286.0; w <= 826; w++ {
		if s := w / pageLayoutWidth(w); s < 0.95 || s > 1.05 {
			t.Errorf("map %v: scale %.4f", w, s)
		}
	}
	t.Logf("scale from %.4f to %.4f with %d layouts", lo, hi, len(mapPageWidths))
	if len(mapPageWidths) > 13 {
		t.Errorf("%d layouts, at most 13", len(mapPageWidths))
	}
}

// On the windows of the CI's screenshots (1280 and 390 points) and on a
// 1920-point screen, the page draws the map with a layout computed for its
// exact width: no scaling, the same drawing as before the layouts moved
// into the program.
func TestMapPageExactWidths(t *testing.T) {
	for _, window := range []int{1280, 390, 1920} {
		w := mapWidthFor(t, window)
		if l := pageLayoutWidth(w); l != w {
			t.Errorf("window %d: map %v drawn with the layout for %v", window, w, l)
		}
	}
}

// The model carries a layout for each page width, in order, both views
// placed for that width, and the same model gives the same layouts.
func TestMapLayouts(t *testing.T) {
	m := mapFixture(t, 6, 13, true)
	if len(m.Layouts) != len(mapPageWidths) {
		t.Fatalf("%d layouts, want %d", len(m.Layouts), len(mapPageWidths))
	}
	for i, y := range m.Layouts {
		w := mapPageWidths[i]
		if y.Computer.W != w || y.Home.W != w {
			t.Errorf("layout %d: widths %v and %v, want %v", i, y.Computer.W, y.Home.W, w)
		}
		if y.Computer.Narrow != (w < mapNarrowBelow) || y.Home.Narrow != (w < mapNarrowBelow) {
			t.Errorf("layout %v: narrow %v", w, y.Computer.Narrow)
		}
		// Every drawn element of the computer has a place, and every drawn
		// line a curve.
		for _, n := range m.Agents {
			if _, ok := y.Computer.Pos[n.ID]; !ok {
				t.Errorf("layout %v: agent %s has no place", w, n.ID)
			}
		}
		for _, n := range m.Outside {
			if _, ok := y.Computer.Pos[n.ID]; !ok {
				t.Errorf("layout %v: service %s has no place", w, n.ID)
			}
		}
		for _, d := range m.Drawn {
			if _, ok := y.Computer.Curves[d.ID]; !ok && !strings.HasPrefix(d.To, "home-") {
				t.Errorf("layout %v: line %s has no curve", w, d.ID)
			}
		}
		for _, b := range y.Home.Blocks {
			for _, id := range b.Items {
				if _, ok := y.Home.Pos[id]; !ok {
					t.Errorf("layout %v: device %s has no place", w, id)
				}
			}
		}
	}
	a, _ := json.Marshal(m.Layouts)
	b, _ := json.Marshal(mapFixture(t, 6, 13, true).Layouts)
	if string(a) != string(b) {
		t.Error("the same model gives different layouts")
	}
}

// A line is drawn once between the elements drawn for its ends, merged with
// the others between the same two, coloured by the worst, red last.
func TestMapDrawnLines(t *testing.T) {
	m := mapFixture(t, 6, 13, true)
	seen := map[string]int{}
	for i, d := range m.Drawn {
		k := d.From + ">" + d.To
		if _, dup := seen[k]; dup {
			t.Errorf("two drawn lines from %s to %s", d.From, d.To)
		}
		seen[k] = i
		worst := mapOK
		for _, id := range d.Lines {
			for _, l := range m.Lines {
				if l.ID == id {
					if m.Vis[l.From] != d.From || m.Vis[l.To] != d.To {
						t.Errorf("line %s (%s>%s) drawn as %s", id, l.From, l.To, k)
					}
					worst = worseSev(worst, l.Sev)
				}
			}
		}
		if d.Sev != worst {
			t.Errorf("drawn line %s: %s, worst of its lines %s", d.ID, d.Sev, worst)
		}
		if i > 0 && sevRank[m.Drawn[i-1].Sev] < sevRank[d.Sev] {
			t.Errorf("drawn line %s (%s) after a %s one: red goes last", d.ID, d.Sev, m.Drawn[i-1].Sev)
		}
	}
	// Every line of the model between drawn ends is in exactly one.
	n := 0
	for _, d := range m.Drawn {
		n += len(d.Lines)
	}
	want := 0
	for _, l := range m.Lines {
		if m.Vis[l.From] != "" && m.Vis[l.To] != "" {
			want++
		}
	}
	if n != want {
		t.Errorf("%d lines in drawn lines, want %d", n, want)
	}
	merged := false
	for _, d := range m.Drawn {
		merged = merged || len(d.Lines) > 1
	}
	if !merged {
		t.Error("the fixture merges no line: it no longer tests merging")
	}
}

// Choosing an element lights it, or its «+N more», with its drawn lines and
// their ends; a folded device of the home lights the same as its «+N more»; a finding
// lights its ends and the lines it is on.
func TestMapLitSets(t *testing.T) {
	m := mapFixture(t, 6, 13, true)
	has := func(list []string, id string) bool {
		for _, x := range list {
			if x == id {
				return true
			}
		}
		return false
	}
	// The home keeps every device in the model, folded or not; the computer
	// keeps only what it draws (its «+N more» lists the rest by id).
	home := map[string]bool{}
	for _, g := range m.Home.Types {
		for _, d := range g.Items {
			home[d.ID] = true
		}
	}
	folded := 0
	for id, v := range m.Vis {
		if v != id && !home[id] {
			continue
		}
		s, ok := m.Lit["n:"+id]
		if !ok {
			t.Errorf("no lit set for %s", id)
			continue
		}
		if !has(s.Nodes, v) {
			t.Errorf("%s does not light %s, drawn for it", id, v)
		}
		if v != id {
			folded++
			if !reflect.DeepEqual(s, m.Lit["n:"+v]) {
				t.Errorf("folded %s lights differently from its %s", id, v)
			}
		}
		for _, d := range m.Drawn {
			if (d.From == v || d.To == v) && (!has(s.Lines, d.ID) || !has(s.Nodes, d.From) || !has(s.Nodes, d.To)) {
				t.Errorf("%s does not light its line %s", id, d.ID)
			}
		}
	}
	if folded == 0 {
		t.Error("the fixture folds nothing")
	}
	for id, f := range m.Findings {
		s, ok := m.Lit["f:"+id]
		if !ok {
			t.Errorf("no lit set for finding %s", id)
			continue
		}
		for _, e := range []string{f.From, f.To} {
			if e != "" && m.Vis[e] != "" && !has(s.Nodes, m.Vis[e]) {
				t.Errorf("finding %s does not light %s", id, e)
			}
		}
	}
	for id := range m.Home.Findings {
		if _, ok := m.Lit["f:"+id]; !ok {
			t.Errorf("no lit set for home finding %s", id)
		}
	}
	for _, l := range m.Lines {
		if _, ok := m.Lit["l:"+l.ID]; !ok {
			t.Errorf("no lit set for line %s", l.ID)
		}
	}
}

// A device type of the home with more devices than the view draws keeps
// its first ones and folds the rest into «+N more», with their worst colour.
func TestMapHomeFolds(t *testing.T) {
	m := mapFixture(t, 0, 0, true)
	var g *mapGroup
	for i := range m.Home.Types {
		if len(m.Home.Types[i].Items) == 15 {
			g = &m.Home.Types[i]
		}
	}
	if g == nil || g.More == nil {
		t.Fatalf("the type of fifteen devices is not folded: %+v", g)
	}
	hidden := 15 - (homeMaxPerType - 1)
	if len(g.More.Hidden) != hidden || g.More.Label != "+"+strconv.Itoa(hidden)+" more" || g.More.Kind != mapMore {
		t.Errorf("«more»: %+v", g.More)
	}
	worst := mapOK
	for _, d := range g.Items[homeMaxPerType-1:] {
		worst = worseSev(worst, d.Sev)
		if m.Vis[d.ID] != g.More.ID {
			t.Errorf("%s is drawn as %s", d.ID, m.Vis[d.ID])
		}
	}
	if g.More.Sev != worst {
		t.Errorf("«more» is %s, its worst device %s", g.More.Sev, worst)
	}
	for _, y := range m.Layouts {
		for _, b := range y.Home.Blocks {
			if b.ID == g.ID && len(b.Items) != homeMaxPerType {
				t.Errorf("layout %v: %d devices drawn, want %d", y.Home.W, len(b.Items), homeMaxPerType)
			}
		}
	}
	for _, g := range m.Home.Types {
		if len(g.Items) <= homeMaxPerType && g.More != nil {
			t.Errorf("type %s folded with %d devices", g.ID, len(g.Items))
		}
	}
}

// A map with no folders, no services or no lines still carries lists, not
// null: the page's script goes through them.
func TestMapRegionsNeverNull(t *testing.T) {
	m := mapFixture(t, 0, 0, false)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"agents", "groups", "outside", "drawn", "layouts"} {
		if strings.Contains(string(b), `"`+k+`":null`) {
			t.Errorf("%s is null", k)
		}
	}
}

// The map's data in the page stays small: the largest fixture is under
// 200 KB with every layout.
func TestMapDataSize(t *testing.T) {
	b, err := json.Marshal(mapFixture(t, 6, 13, true))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("map data: %d bytes", len(b))
	if len(b) > 200*1024 {
		t.Errorf("map data: %d bytes, over 200 KB", len(b))
	}
}
