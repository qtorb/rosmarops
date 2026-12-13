package report_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/report"
)

var mapDataRe = regexp.MustCompile(`(?s)<script type="application/json" id="map-data">(.*?)</script>`)

// The page with a map: the map's section above the list, the list wrapped in
// the block the «Map»/«List» buttons show and hide, and the CSS that shows
// the map only with JavaScript, so without it the page is the list. The
// map's data names only what the page knows: every line goes from an agent
// of the map, every finding of the map is a finding of the review, with its
// row in the list.
func TestRenderHTML_Map(t *testing.T) {
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	page := renderHTML(t, "en", v)
	for _, want := range []string{
		`<div class="r3 has-map" id="top">`, `<section class="rmap" id="map"`, `<div class="r3-list" id="list">`,
		`.rmap{display:none}`, `.js .has-map .rmap{display:block}`, `.js:not(.list-on) .has-map .r3-list{display:none}`,
		`data-mapview="map" aria-pressed="true"`, `data-mapview="list" aria-pressed="false"`, `<aside class="rmap-panel" aria-live="polite">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if strings.Index(page, `id="map"`) > strings.Index(page, `id="list"`) {
		t.Error("the map is not above the list")
	}
	data := mapDataRe.FindStringSubmatch(page)
	if data == nil {
		t.Fatal("no map data")
	}
	var m struct {
		View   string `json:"view"`
		Agents []struct {
			ID, Kind string
		} `json:"agents"`
		Lines []struct {
			From, To string
			Findings []string
		} `json:"lines"`
		Findings map[string]struct{ Sev, Title, Fix string } `json:"findings"`
		Text     map[string]string                           `json:"text"`
	}
	if err := json.Unmarshal([]byte(data[1]), &m); err != nil {
		t.Fatal(err)
	}
	if m.View != "computer" || len(m.Agents) == 0 || len(m.Findings) == 0 {
		t.Fatalf("map: view %q, %d agents, %d findings", m.View, len(m.Agents), len(m.Findings))
	}
	agents := map[string]bool{}
	for _, a := range m.Agents {
		agents[a.ID] = a.Kind == "agent"
	}
	ids := map[string]bool{}
	for _, f := range v.Findings {
		ids[f.ID] = true
	}
	for _, l := range m.Lines {
		if !agents[l.From] {
			t.Errorf("a line from %s, not an agent of the map", l.From)
		}
		for _, f := range l.Findings {
			if m.Findings[f].Title == "" {
				t.Errorf("line finding %s is not in the map's findings", f)
			}
		}
	}
	for id, f := range m.Findings {
		if !ids[id] {
			t.Errorf("finding %s is not a finding of the review", id)
		}
		if !strings.Contains(page, `id="`+id+`"`) {
			t.Errorf("finding %s has no row in the list", id)
		}
		if f.Fix == "" || (f.Sev != "red" && f.Sev != "amb" && f.Sev != "ok") {
			t.Errorf("finding %s: %+v", id, f)
		}
	}
	for k, s := range m.Text {
		if s == "" || strings.HasPrefix(s, "map.") {
			t.Errorf("text %s unresolved: %q", k, s)
		}
	}
}

// A report read back from its JSON has no graph: the page is the list, with
// no map and nothing that hides it.
func TestRenderHTML_MapNeedsTheGraph(t *testing.T) {
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	raw, err := report.RenderV2JSON(v)
	if err != nil {
		t.Fatal(err)
	}
	var back report.V2
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	page := renderHTML(t, "en", back)
	if strings.Contains(page, `id="map"`) || strings.Contains(page, `class="r3 has-map"`) || strings.Contains(page, `id="map-data"`) {
		t.Error("a map without the graph")
	}
	if !strings.Contains(page, `<div class="r3-list" id="list">`) {
		t.Error("the list's block is missing")
	}
}
