package report

import (
	"html"
	"sort"
	"strings"
	"sync"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/rules"
)

// «Where text reaches it from»: in each agent's detail of «How your agents
// work», below its other blocks, a short table of the surfaces of text the
// agent takes as context, whether it reads each and who can write it. The
// texts are the catalog's html.surfaces.* keys.

// surfacesCSS is the table's style: three columns and the surface as the row
// header; below 600 px each row becomes a block with the column names above
// the values.
const surfacesCSS = `
.ovsf{margin-top:16px}
.ovsf h3{font-size:15px;font-weight:700;margin:0 0 4px}
.ovsf .ovsfi{font-size:14px;color:var(--mut);margin:0 0 8px;max-width:880px}
table.ovsft{width:100%;border-collapse:collapse}
.ovsft th,.ovsft td{font-size:14px;text-align:left;vertical-align:top;padding:8px 12px 8px 0;border-bottom:1px solid var(--line)}
.ovsft thead th{font-size:13px;font-weight:700;color:var(--mut)}
.ovsft tbody th{font-weight:600}
.ovsft a{color:var(--ink)}
.ovsf .ovsff{font-size:13px;color:var(--mut);margin:8px 0 0}
@media (max-width:599px){table.ovsft thead{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);clip-path:inset(50%);white-space:nowrap}.ovsft tbody tr{display:block;border-bottom:1px solid var(--line);padding:8px 0}.ovsft tbody th,.ovsft td{display:block;border:0;padding:2px 0}.ovsft td::before{content:attr(data-col);display:block;font-size:12px;font-weight:700;color:var(--mut)}.ovsft td:empty{display:none}}`

// surfaceRowKey are the catalog keys of the rows.
var surfaceRowKey = map[string]string{
	rules.SurfaceInstructions: "html.surfaces.row.instructions",
	rules.SurfaceSkills:       "html.surfaces.row.skills",
	rules.SurfaceMemory:       "html.surfaces.row.memory",
	rules.SurfaceHistory:      "html.surfaces.row.history",
	rules.SurfaceServices:     "html.surfaces.row.services",
	rules.SurfaceOutside:      "html.surfaces.row.outside",
}

// SurfacesKeys are every catalog key the block can show.
func SurfacesKeys() []string {
	keys := []string{
		"html.surfaces.title", "html.surfaces.intro", "html.surfaces.foot", "html.surfaces.unknown",
		"html.surfaces.col.reads", "html.surfaces.col.writers", "html.surfaces.col.finding",
		"html.surfaces.reads.yes", "html.surfaces.reads.ask", "html.surfaces.reads.no", "html.surfaces.reads.resume", "html.surfaces.reads.factory",
		"html.surfaces.writers.you", "html.surfaces.writers.you_evaluated", "html.surfaces.writers.agents",
		"html.surfaces.writers.internet", "html.surfaces.writers.service",
	}
	for _, s := range rules.AllSurfaces {
		keys = append(keys, surfaceRowKey[s])
	}
	sort.Strings(keys)
	return keys
}

var (
	catalogNamesOnce sync.Once
	catalogNames     map[string]string
)

// catalogServiceName is a catalog service's display name, by its id; the id when
// the catalog does not know it.
func catalogServiceName(id string) string {
	catalogNamesOnce.Do(func() {
		catalogNames = map[string]string{}
		if c, err := knowledge.LoadMCPCatalog(); err == nil {
			for _, e := range append(c.Entries, c.OutsideText...) {
				catalogNames[e.ID] = e.Service
			}
		}
	})
	if n, ok := catalogNames[id]; ok {
		return n
	}
	return id
}

// SurfaceReadsText is the «Reads it» value of a surface.
func SurfaceReadsText(cat catalog.Catalog, s rules.ContextSurface) string {
	if s.Reads == rules.ReadsUnknown {
		return cat.Text("html.surfaces.unknown", nil)
	}
	v := cat.Text("html.surfaces.reads."+s.Reads, nil)
	if s.Factory {
		v = cat.Text("html.surfaces.reads.factory", map[string]string{"value": v})
	}
	return v
}

// SurfaceWritersText is the «Who can write it» value of a surface: the
// agents' names, from names (node id → name), together in one «{agents}
// too»; one line per service; empty when nobody's text is read.
func SurfaceWritersText(cat catalog.Catalog, s rules.ContextSurface, names map[string]string) string {
	var agents, parts []string
	for _, w := range s.Writers {
		switch w.Kind {
		case rules.WriterAgent:
			n := names[w.AgentID]
			if n == "" {
				n = w.AgentID
			}
			agents = append(agents, n)
		case rules.WriterService:
			parts = append(parts, cat.Text("html.surfaces.writers.service", map[string]string{"service": catalogServiceName(w.Service)}))
		case rules.WriterUnknown:
			parts = append(parts, cat.Text("html.surfaces.unknown", nil))
		default:
			parts = append(parts, cat.Text("html.surfaces.writers."+w.Kind, nil))
		}
	}
	if len(agents) > 0 {
		sort.Strings(agents)
		parts = append([]string{cat.Text("html.surfaces.writers.agents", map[string]string{"agents": listNames(cat, agents)})}, parts...)
	}
	return strings.Join(parts, "; ")
}

// renderSurfaces writes an agent's «Where text reaches it from»; nothing for
// an agent without surfaces.
func (c htmlCtx) renderSurfaces(a rules.OverviewAgent) {
	if len(a.ContextSurfaces) == 0 {
		return
	}
	byID := map[string]rules.Finding{}
	for _, f := range c.v.Findings {
		byID[f.ID] = f
	}
	reads, writers, finding := c.t("html.surfaces.col.reads", nil), c.t("html.surfaces.col.writers", nil), c.t("html.surfaces.col.finding", nil)
	c.w(`<div class="ovsf"><h3><b>%s</b> · %s</h3><p class="ovsfi">%s</p>`,
		html.EscapeString(a.Agent), c.t("html.surfaces.title", nil), c.t("html.surfaces.intro", nil))
	c.w(`<table class="ovsft"><thead><tr><td></td><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>`, reads, writers, finding)
	internet := false
	for _, s := range a.ContextSurfaces {
		for _, w := range s.Writers {
			internet = internet || w.Kind == rules.WriterInternet
		}
		var links []string
		for _, id := range s.FindingIDs {
			if f, ok := byID[id]; ok {
				links = append(links, `<a href="#`+html.EscapeString(id)+`">`+c.title(f)+`</a>`)
			}
		}
		c.w(`<tr><th>%s</th><td data-col="%s">%s</td><td data-col="%s">%s</td><td data-col="%s">%s</td></tr>`,
			c.t(surfaceRowKey[s.Surface], nil),
			reads, html.EscapeString(SurfaceReadsText(c.cat, s)),
			writers, html.EscapeString(SurfaceWritersText(c.cat, s, c.v.agentNames)),
			finding, strings.Join(links, "<br>"))
	}
	c.w(`</tbody></table>`)
	if internet {
		c.w(`<p class="ovsff">%s</p>`, c.t("html.surfaces.foot", nil))
	}
	c.w(`</div>`)
}
