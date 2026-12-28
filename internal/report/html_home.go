package report

import (
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/homestore"
)

// The «My home» view of the map, and its list. Built here from Home, the
// last scan the person made; the page's script only draws it. A device
// shows what it announced about itself and what its hardware address says
// of its maker, nothing else: the computer does not see who a device talks
// to, so the map draws no line from it and says why.

// mapHomeView is the home view's model.
type mapHomeView struct {
	// On: a network the person confirmed has a scan. Off, the view
	// explains what the home is and how to turn it on.
	On    bool       `json:"on"`
	Scan  string     `json:"scan,omitempty"`
	Count int        `json:"count"`
	Types []mapGroup `json:"types"`
	// NotRead names the methods the last scan could not use (mDNS, SSDP):
	// what they would have found is missing, not absent.
	NotRead []string `json:"not_read,omitempty"`
	// Unfinished is the catalog key of the line that says the last scan
	// ended before it finished, and why; empty when it finished.
	Unfinished string `json:"unfinished,omitempty"`
	// Findings are the home's warnings: shown, never counted in a score.
	Findings map[string]mapFinding `json:"findings"`
	Text     map[string]string     `json:"text"`
	// Link is the link of the button an empty home shows, which opens the
	// «Scan my network» window; empty without a code. It is kept once
	// there is a scan too, so that the page keeps its review's code when a
	// scan draws the home in it.
	Link string `json:"link,omitempty"`
}

// mapDevice is a device's card: level 2.
type mapDevice struct {
	Address string   `json:"address"`
	MAC     string   `json:"mac,omitempty"`
	Maker   string   `json:"maker,omitempty"`
	New     bool     `json:"new,omitempty"`
	Room    string   `json:"room,omitempty"`
	Because string   `json:"because"`
	Signals []string `json:"signals"`
	Since   string   `json:"since"`
	Seen    string   `json:"seen"`
	Name    string   `json:"name"` // the command that names it
	Unknown []string `json:"unknown"`
}

// homeTextKeys are the catalog codes the home view's script shows.
var homeTextKeys = []string{
	"home.aria", "home.dns", "home.note", "home.not_read", "home.new", "home.more",
	"home.unfinished.stopped", "home.unfinished.limit",
	"home.off.title", "home.off.body", "home.off.opens", "home.off.console", "network.window.scan", "home.again",
	"home.level1", "home.level1.counts", "home.level1.hint", "home.level1.warnings", "home.level1.none", "home.level1.devices",
	"home.card.why", "home.card.addr", "home.card.mac", "home.card.since", "home.card.seen", "home.card.room",
	"home.card.name", "home.card.name.how", "home.card.unknown", "home.card.warnings", "home.copy",
	"home.legend.dot", "map.tab.computer", "map.tab.home",
}

// homeKeys are every catalog code of the home view and its list.
func homeKeys() []string {
	keys := append([]string{}, homeTextKeys...)
	keys = append(keys, "map.tab.aria", "home.list.title",
		"home.signal.router", "home.signal.name", "home.signal.service", "home.signal.model", "home.signal.maker",
		"home.signal.private", "home.signal.none", "home.because", "home.because.router", "home.because.none",
		"home.unknown.talks", "home.unknown.room", "home.unknown.updates",
		"home.f.new.title", "home.f.new.where", "home.f.new.meaning", "home.f.new.fix",
		"home.f.unidentified.title", "home.f.unidentified.where", "home.f.unidentified.meaning", "home.f.unidentified.fix",
	)
	for _, k := range homeTypeOrder {
		keys = append(keys, "home.type."+k, "home.kind."+k)
	}
	return keys
}

// homeWhen is a scan's time as the report shows times: local, to the
// minute.
func (c htmlCtx) homeWhen(stamp string) string {
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return stamp
	}
	loc := c.local.Location()
	if loc == nil {
		loc = time.Local
	}
	return t.In(loc).Format("2006-01-02 15:04")
}

// homeNameCmd is the command that names a device.
func homeNameCmd(d HomeDevice) string {
	return `rosmarops network name ` + d.ID + ` "…"`
}

// The marks around the parts of a page that are «My home», so that after a
// scan the program can write them again in the page the review wrote and
// leave every other byte of it as it was (RewriteHome). They are HTML
// comments: the page shows nothing of them.
const (
	homeListStart   = `<!--rosmarops:home-list-->`
	homeListEnd     = `<!--/rosmarops:home-list-->`
	homeLegendStart = `<!--rosmarops:home-legend-->`
	homeLegendEnd   = `<!--/rosmarops:home-legend-->`
)

// homeOffHow is how to turn «My home» on: the button that opens the «Scan
// my network» window, with what it does, and below it the command for a
// console, for a computer where the button does not open RosmarOps. The
// button needs the code of this review (ScanCode); a page without one, such
// as a sample, shows the command only.
func (c htmlCtx) homeOffHow() string {
	var b strings.Builder
	if u, ok := guard.NetworkScanURL(c.v.ScanCode); ok {
		b.WriteString(`<p class="fixgo"><a class="fixbtn" href="` + html.EscapeString(u) + `">` + c.t("network.window.scan", nil) + `</a></p>`)
		b.WriteString(`<p class="how">` + c.t("home.off.opens", nil) + `</p>`)
	}
	b.WriteString(`<p class="how">` + c.t("home.off.console", nil) + `</p>` + c.homeCmdHTML("rosmarops network scan"))
	return b.String()
}

// homeLegend is the home view's legend: only once there is a scan, since an
// empty home draws no device.
func (c htmlCtx) homeLegend() string {
	if c.v.Home == nil {
		return homeLegendStart + homeLegendEnd
	}
	return homeLegendStart + fmt.Sprintf(`<p class="rmap-legend hlegend"><span class="lg-amb">%s</span><span class="lg-ok">%s</span><span>%s</span></p>`,
		c.t("map.legend.amb", nil), c.t("map.legend.ok", nil), c.t("home.legend.dot", nil)) + homeLegendEnd
}

// homeCmdHTML is a command with its copy button.
func (c htmlCtx) homeCmdHTML(cmd string) string {
	return `<div class="hcmd"><pre>` + html.EscapeString(cmd) + `</pre><button type="button" class="b2" data-copied="` +
		c.t("map.copied", nil) + `">` + c.t("home.copy", nil) + `</button><span class="live" aria-live="polite"></span></div>`
}

// homeSignals are what a device announced and what its address says, as
// plain sentences.
func (c htmlCtx) homeSignals(d HomeDevice) []string {
	var out []string
	if d.Router {
		out = append(out, c.cat.Text("home.signal.router", nil))
	}
	for _, n := range d.Names {
		out = append(out, c.cat.Text("home.signal.name", map[string]string{"name": n}))
	}
	for _, s := range d.Services {
		out = append(out, c.cat.Text("home.signal.service", map[string]string{"service": s}))
	}
	if d.Model != "" {
		out = append(out, c.cat.Text("home.signal.model", map[string]string{"model": d.Model}))
	}
	switch {
	case d.Manufacturer != "":
		out = append(out, c.cat.Text("home.signal.maker", map[string]string{"maker": d.Manufacturer}))
	case privateMAC(d.MAC):
		out = append(out, c.cat.Text("home.signal.private", nil))
	}
	if len(out) == 0 {
		out = append(out, c.cat.Text("home.signal.none", nil))
	}
	return out
}

// homeFindings are a device's warnings: new since the scan before, and
// nothing to say what it is. Both are to review; neither is urgent, since
// the computer cannot see what the device does.
func (c htmlCtx) homeFindings(d HomeDevice, node string) map[string]mapFinding {
	out := map[string]mapFinding{}
	p := map[string]string{"address": d.Address, "mac": d.MAC, "date": c.homeWhen(d.FirstSeen), "previous": c.homeWhen(c.v.Home.PreviousScan)}
	if d.MAC == "" {
		p["mac"] = "—"
	}
	add := func(code string) {
		out[node+"-"+code] = mapFinding{
			Sev: mapAmb, Title: c.cat.Text("home.f."+code+".title", p), From: node,
			Where:   `<p class="where">` + c.t("home.f."+code+".where", p) + `</p>`,
			Meaning: c.t("home.f."+code+".meaning", p),
			Unknown: `<li>` + c.t("home.unknown.talks", nil) + `</li><li>` + c.t("home.unknown.updates", nil) + `</li>`,
			Fix:     `<p>` + c.t("home.f."+code+".fix", p) + `</p>` + c.homeCmdHTML(homeNameCmd(d)),
		}
	}
	if d.New {
		add("new")
	}
	if homeUnidentified(d) {
		add("unidentified")
	}
	return out
}

// homeTexts are the home view's texts in the page's language.
func (c htmlCtx) homeTexts() map[string]string {
	out := make(map[string]string, len(homeTextKeys))
	for _, k := range homeTextKeys {
		out[k] = c.cat.Text(k, nil)
	}
	return out
}

// buildHome is the home view's model; off when there is no home.
func (c htmlCtx) buildHome() *mapHomeView {
	m := &mapHomeView{Findings: map[string]mapFinding{}, Text: c.homeTexts(), Types: []mapGroup{}}
	m.Link, _ = guard.NetworkScanURL(c.v.ScanCode)
	h := c.v.Home
	if h == nil {
		return m
	}
	m.On, m.Scan, m.Count = true, c.homeWhen(h.LastScan), len(h.Devices)
	m.NotRead = homeMethodNames(h.NotRead)
	m.Unfinished = homeUnfinishedKey(h.Unfinished)
	byType := map[string]*mapGroup{}
	for i, d := range sortedHomeDevices(h) {
		kind, sign := homeType(d)
		g := byType[kind]
		if g == nil {
			m.Types = append(m.Types, mapGroup{ID: kind, Label: c.cat.Text("home.type."+kind, nil)})
			g = &m.Types[len(m.Types)-1]
			byType[kind] = g
		}
		id := "home-d" + strconv.Itoa(i+1)
		fs := c.homeFindings(d, id)
		sev := mapOK
		var fids []string
		for fid, f := range fs {
			m.Findings[fid] = f
			fids = append(fids, fid)
			sev = worseSev(sev, f.Sev)
		}
		sort.Strings(fids)
		because := c.cat.Text("home.because", map[string]string{"sign": sign})
		switch {
		case d.Router:
			because = c.cat.Text("home.because.router", nil)
		case sign == "":
			because = c.cat.Text("home.because.none", nil)
		}
		unknown := []string{c.cat.Text("home.unknown.talks", nil)}
		if d.Room == "" {
			unknown = append(unknown, c.cat.Text("home.unknown.room", nil))
		}
		unknown = append(unknown, c.cat.Text("home.unknown.updates", nil))
		// The card's line under the name: the maker and the address, without
		// repeating the address when it is already the name.
		var parts []string
		if d.Manufacturer != "" {
			parts = append(parts, d.Manufacturer)
		}
		if homeLabel(d) != d.Address {
			parts = append(parts, d.Address)
		}
		sum := strings.Join(parts, " · ")
		g.Items = append(g.Items, mapNode{
			ID: id, Label: homeLabel(d), Kind: kind, Sev: sev,
			Kicker: c.cat.Text("home.kind."+kind, nil), Sum: sum, Findings: fids,
			Home: &mapDevice{
				Address: d.Address, MAC: d.MAC, Maker: d.Manufacturer, New: d.New, Room: d.Room,
				Because: because, Signals: c.homeSignals(d),
				Since: c.homeWhen(d.FirstSeen), Seen: c.homeWhen(d.LastSeen),
				Name: homeNameCmd(d), Unknown: unknown,
			},
		})
	}
	return m
}

// renderHomeList is «Your home» in the list: what the map's home view
// shows, for a page without JavaScript and for the «List» button.
func (c htmlCtx) renderHomeList() {
	c.w(`%s<section class="home-list" id="home-list"><h2>%s</h2>`, homeListStart, c.t("home.list.title", nil))
	defer c.w(`%s`, homeListEnd)
	m := c.buildHome()
	if !m.On {
		c.w(`<p><b>%s</b></p><p>%s</p>%s</section>`, c.t("home.off.title", nil), c.t("home.off.body", nil), c.homeOffHow())
		return
	}
	c.w(`<p class="home-sub">%s</p><p class="home-sub">%s</p>`,
		c.t("home.level1.counts", map[string]string{"n": strconv.Itoa(m.Count), "date": m.Scan}), c.t("home.dns", nil))
	var ids []string
	for id := range m.Findings {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) > 0 {
		c.w(`<h3>%s</h3><ul class="home-warn">`, c.t("home.level1.warnings", nil))
		for _, id := range ids {
			f := m.Findings[id]
			c.w(`<li><details id="%s"><summary><b>%s</b> · %s</summary>%s<p>%s</p><h4>%s</h4><ul>%s</ul><h4>%s</h4>%s</details></li>`,
				html.EscapeString(id), html.EscapeString(c.homeNodeLabel(m, f.From)), html.EscapeString(f.Title), f.Where, f.Meaning,
				c.t("map.level3.unknown", nil), f.Unknown, c.t("map.level3.fix", nil), f.Fix)
		}
		c.w(`</ul>`)
	}
	for _, g := range m.Types {
		c.w(`<h3>%s</h3><ul class="home-dev">`, html.EscapeString(g.Label))
		for _, n := range g.Items {
			d := n.Home
			var bits []string
			if d.Maker != "" {
				bits = append(bits, html.EscapeString(d.Maker))
			}
			if n.Label != d.Address {
				bits = append(bits, html.EscapeString(d.Address))
			}
			if d.Room != "" {
				bits = append(bits, c.t("home.card.room", map[string]string{"room": d.Room}))
			}
			if d.New {
				bits = append(bits, `<span class="hnew">`+c.t("home.new", nil)+`</span>`)
			}
			line := `<b>` + html.EscapeString(n.Label) + `</b>`
			if len(bits) > 0 {
				line += ` · ` + strings.Join(bits, " · ")
			}
			c.w(`<li>%s</li>`, line)
		}
		c.w(`</ul>`)
	}
	// Scanning again, from the home already drawn: the same button and
	// command as an empty home.
	c.w(`<h3>%s</h3>%s`, c.t("home.again", nil), c.homeOffHow())
	if m.Unfinished != "" {
		c.w(`<p class="home-sub">%s</p>`, c.t(m.Unfinished, nil))
	}
	for _, method := range m.NotRead {
		c.w(`<p class="home-sub">%s</p>`, c.t("home.not_read", map[string]string{"method": method}))
	}
	c.w(`<p class="home-sub">%s</p></section>`, c.t("home.note", map[string]string{"date": m.Scan}))
}

// homeUnfinishedKey is the catalog key of the line that says why the last
// scan ended before it finished; "" when it finished.
func homeUnfinishedKey(why string) string {
	switch why {
	case homestore.UnfinishedStopped:
		return "home.unfinished.stopped"
	case homestore.UnfinishedLimit:
		return "home.unfinished.limit"
	}
	return ""
}

// homeMethodNames are the protocols' own names of the methods a scan could
// not use, the same in every language; an unknown one is left out.
func homeMethodNames(methods []string) []string {
	var out []string
	for _, m := range methods {
		switch m {
		case "mdns":
			out = append(out, "mDNS")
		case "ssdp":
			out = append(out, "SSDP")
		}
	}
	return out
}

// homeNodeLabel is a device's label by its node id.
func (c htmlCtx) homeNodeLabel(m *mapHomeView, id string) string {
	for _, g := range m.Types {
		for _, n := range g.Items {
			if n.ID == id {
				return n.Label
			}
		}
	}
	return ""
}
