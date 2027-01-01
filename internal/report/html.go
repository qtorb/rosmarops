package report

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/memory"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/scan"
	"github.com/qtorb/rosmarops/internal/untrusted"
)

// HTMLFileName is the visual report with a fixed name, replaced on every
// run, next to the per-run copy with the Markdown's base name (informe HTML
// v1, §1).
const HTMLFileName = "report.html"

// cssToken is one colour token of informe HTML v2 §1, in light and dark.
type cssToken struct{ Name, Light, Dark string }

// htmlTokens are the colour tokens of informe HTML v2 §1.
var htmlTokens = []cssToken{
	{"ink", "#1B1A18", "#EDEBE6"},
	{"mut", "#4D4A45", "#C4C1BA"},
	{"red", "#94200B", "#FF9A85"},
	{"amb", "#6B4700", "#F5C451"},
	{"grn", "#1A5532", "#6FD6A3"},
	{"redfill", "#C2381C", "#FF6A4D"},
	{"ambfill", "#B07A00", "#F0B429"},
	{"grnfill", "#2E8B57", "#4CC38A"},
	{"bg", "#F6F5F2", "#131311"},
	{"card", "#FFFFFF", "#1D1C1A"},
	{"line", "#D9D5CC", "#3A3833"},
	{"red-bg", "#FDECE7", "#2E1913"},
	{"amb-bg", "#FDF5DF", "#2A2310"},
	{"grn-bg", "#E8F5EE", "#12281D"},
	{"code", "#F0EEE8", "#2A2926"},
	{"focus", "#1F4FD1", "#8FB1FF"},
}

// textTokens and fillTokens are the text and fill colours of §1: text at
// least 7:1 on --card and --bg, fills at least 3:1.
var (
	textTokens = []string{"ink", "mut", "red", "amb", "grn"}
	fillTokens = []string{"redfill", "ambfill", "grnfill"}
)

// todayPill is the background of the today tag by severity, with white
// text, in both modes (§1).
var todayPill = map[string]string{rules.SeverityRed: "#9E2410", rules.SeverityYellow: "#6B4700"}

// htmlCSS is the style of informe HTML v3 (v1 and v2 where v3 does not
// change them): the tokens and accessibility of v2 §1–§2, the help of v2
// §4, the three-step layout of v3 §1–§7.
func htmlCSS() string {
	var light, dark strings.Builder
	for _, t := range htmlTokens {
		fmt.Fprintf(&light, "--%s:%s;", t.Name, t.Light)
		fmt.Fprintf(&dark, "--%s:%s;", t.Name, t.Dark)
	}
	return ":root{" + strings.TrimSuffix(light.String(), ";") + "}\n@media (prefers-color-scheme:dark){:root{" + strings.TrimSuffix(dark.String(), ";") + "}}\n" + htmlRules + overviewCSS + moreCSS
}

const htmlRules = `*{box-sizing:border-box}
svg{flex-shrink:0}
body{margin:0;background:var(--bg);color:var(--ink);font-family:system-ui,-apple-system,"Segoe UI",sans-serif;font-size:16px;line-height:1.5;overflow-wrap:anywhere}
main{max-width:1320px;margin:0 auto;padding:16px 32px 16px}
code,pre{font-family:ui-monospace,Consolas,monospace}
code{font-size:.88em}
a{color:var(--ink);text-decoration:underline}
:focus-visible{outline:3px solid var(--focus);outline-offset:2px;border-radius:6px}
.hdr{font-size:14px;font-weight:400;color:var(--mut);margin:0 0 16px;display:flex;justify-content:space-between;align-items:baseline;gap:16px;flex-wrap:wrap}
a.lang{font-size:14px;font-weight:400;color:var(--mut);text-decoration:underline;text-underline-offset:2px;white-space:nowrap}
a.lang:hover,a.lang:focus-visible{color:var(--ink)}
.flow{display:grid;grid-template-columns:minmax(0,.78fr) minmax(0,1.08fr) minmax(0,1.5fr);column-gap:36px;align-items:start}
.head{display:flex;align-items:center;gap:14px;margin-bottom:12px}
.num{width:48px;height:48px;flex:none;border-radius:50%;background:var(--ink);color:var(--bg);display:flex;align-items:center;justify-content:center;font-size:22px;font-weight:800;box-shadow:0 0 0 8px var(--bg)}
.now .num{box-shadow:0 0 0 5px var(--bg),0 0 0 8px var(--ink),0 0 0 14px var(--bg)}
.step{font-size:22px;font-weight:800;letter-spacing:-.01em;margin:0;line-height:1.25}
.hint{display:block;font-size:14px;font-weight:600;color:var(--mut);line-height:1.2}
.line{flex:1;min-width:24px;height:2px;background:var(--mut);opacity:.5;margin-right:-36px;position:relative}
.line::after{content:"";position:absolute;right:0;top:-5px;border-top:6px solid transparent;border-bottom:6px solid transparent;border-left:9px solid var(--mut)}
.iname{display:flex;align-items:center;gap:6px;flex-wrap:nowrap;font-size:13px;font-weight:700;text-transform:uppercase;letter-spacing:.05em;color:var(--mut)}
.score{font-size:84px;font-weight:800;line-height:.95;letter-spacing:-.03em;margin:2px 0 10px;white-space:nowrap;overflow-wrap:normal}
.score .of{font-size:26px;font-weight:600;color:var(--mut);letter-spacing:0}
.unavail{font-size:21px;font-weight:700;color:var(--mut);margin:2px 0 10px}
h1.hl{font-size:21px;font-weight:700;line-height:1.3;margin:0 0 12px}
.meta{font-size:15px;color:var(--mut);line-height:1.7;margin:0}
.sagent{font-size:15px;font-weight:600;color:var(--ink);margin:0 0 10px}
.scale{font-size:14px;color:var(--mut);margin:0 0 10px}
.tbox{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:18px 22px}
.tbox h2{font-size:20px;font-weight:700;line-height:1.3;margin:0 0 8px}
.lbl{font-size:13px;font-weight:700;text-transform:uppercase;letter-spacing:.05em;color:var(--mut)}
.tf{font-size:15px;font-weight:600;margin:0 0 6px}
.tf .tchip{margin-left:8px}
.tbox>p.imp{font-size:15px;margin:0 0 10px}
.proj{display:inline-block;font-size:14px;font-weight:600;border:1px solid var(--line);border-radius:999px;padding:3px 12px;margin:0 0 12px}
button{font-family:inherit;font-size:14px;font-weight:600;background:var(--ink);color:var(--bg);padding:8px 14px;border-radius:8px;border:0;cursor:pointer;min-height:44px}
button.wide{display:flex;width:100%;justify-content:center;align-items:center;min-height:48px;border-radius:10px;font-size:16px}
.space{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:18px 22px;margin:20px 0}
.space h2{font-size:18px;margin:0 0 8px}
.space p{margin:0 0 14px;font-size:15px;color:var(--ink)}
.space code{background:var(--code);padding:2px 6px;border-radius:6px;font-size:13px;word-break:break-all}
a.spacebtn{display:inline-flex;align-items:center;min-height:44px;padding:8px 14px;border-radius:8px;background:var(--ink);color:var(--bg);font-family:inherit;font-size:14px;font-weight:600;text-decoration:none}
p.fixgo{margin:12px 0 0}
a.fixbtn,.r3 a.fixbtn{display:inline-flex;align-items:center;min-height:44px;padding:0 18px;border-radius:10px;background:var(--ink);color:var(--bg);font-family:inherit;font-size:15px;font-weight:600;text-decoration:none}
.spacecard{background:var(--ink);color:var(--bg);border-radius:12px;padding:16px 18px;font-size:15px;line-height:1.5;font-weight:600;margin:0 0 12px}
p.spacelinkp{margin:0}
a.spacelink{color:var(--ink);font-size:14px;font-weight:600;text-decoration:underline}
.live{margin-left:10px;font-size:14px}
.how{font-size:14px;color:var(--mut);margin:10px 0 0}
.tbox details.manual{border-top:1px solid var(--line);margin-top:12px;padding-top:10px}
.manual{font-size:15px;margin-top:12px}
.manual>summary{min-height:44px;display:flex;align-items:center;gap:8px;cursor:pointer;color:var(--mut);list-style:none}
.tbox .manual>summary{font-size:14px}
.tbox .after{display:block;font-size:14px;color:var(--mut);margin:10px 0 0}
.tbox .live{display:block;margin:0}
.grp{display:flex;align-items:center;gap:8px;font-size:14px;font-weight:700}
.grp:not(:first-of-type){margin-top:10px}
.dot{width:10px;height:10px;flex:none;border-radius:50%}
details.row{border-bottom:1px solid var(--line)}
.grp+details.row{border-top:1px solid var(--line)}
details.row>summary{display:flex;gap:10px;align-items:center;min-height:44px;font-size:15px;list-style:none;cursor:pointer}
details>summary::-webkit-details-marker{display:none}
details.row>summary .t{flex:1;min-width:0;line-height:1.3;padding:6px 0}
details.row>summary .x{font-size:13px;color:var(--mut);min-width:86px;text-align:right;white-space:nowrap}
details.rest>summary{display:flex;gap:8px;align-items:center;min-height:44px;font-size:15px;font-weight:600;color:var(--ink);list-style:none;cursor:pointer}
.chev{color:var(--mut);transition:transform .15s}
details[open]>summary .chev{transform:rotate(90deg)}
.rb{padding:0 0 12px 20px;font-size:15px}
.tchip{font-size:12px;font-weight:600;color:var(--mut);border:1px solid var(--line);padding:1px 8px;border-radius:999px;white-space:nowrap}
.chip-any{display:inline-block;font-size:13px;font-weight:600;color:var(--red);background:var(--red-bg);padding:3px 9px;border-radius:999px}
.gain{font-size:15px;font-weight:600}
.where{font-size:14px;color:var(--mut);line-height:1.6;margin:0 0 12px}
.where code{background:var(--code);color:var(--ink);padding:2px 6px;border-radius:6px;font-size:13px;word-break:break-all;user-select:all}
.tech{font-size:14px;color:var(--mut);margin-top:12px}
.tech>summary{min-height:44px;display:flex;align-items:center;cursor:pointer}
.fix{background:var(--bg);border-radius:12px;padding:14px 16px;margin-top:12px}
.rb .fix{background:var(--card)}
.fix-t{font-weight:700;margin-bottom:6px}
details.fix>summary{list-style:none;cursor:pointer}
details.fix>summary::-webkit-details-marker{display:none}
details.fix:not([open])>summary{margin-bottom:0}
pre{background:var(--code);padding:10px 12px;font-size:13px;white-space:pre-wrap;word-break:break-all;border-radius:8px}
.after{display:flex;gap:8px;align-items:center;font-size:15px;color:var(--ink);margin-top:12px}
.none{font-size:17px;margin:0}
.empty{font-size:15px;color:var(--mut);margin:0}
.cov{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:14px 16px;margin-top:20px;font-size:14px}
.cov h3{font-size:15px;margin:0 0 4px}
.cov p.note{color:var(--mut)}
.sig{list-style:none;padding:0;margin:8px 0 0}
.sig li{display:flex;align-items:center;gap:8px;font-size:15px}
.sig .n{color:var(--mut)}
.rot{font-size:15px;margin:0 0 12px;padding-left:20px}
.cov p,.cov ul{margin:0}
.cov .cov-after+p{margin-top:12px}
.more{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:28px;border-top:1px solid var(--line);margin-top:20px;padding-top:14px}
.more h3{font-size:14px;font-weight:700;margin:0 0 6px}
.more p{font-size:14px;color:var(--mut);line-height:1.45;margin:0 0 8px}
.more details>summary{font-size:14px;color:var(--mut);min-height:44px;display:flex;align-items:center;cursor:pointer}
button.b2{display:inline-flex;align-items:center;min-height:44px;padding:0 14px;border-radius:10px;border:1px solid var(--line);background:transparent;color:var(--ink);font-size:14px;font-weight:600;margin:0 6px 6px 0}
.foot{font-size:13px;color:var(--mut);margin:12px 0 0}
button.i{width:28px;height:28px;min-height:28px;padding:0;margin:0 2px;border:2px solid var(--mut);background:transparent;color:var(--mut);border-radius:50%;position:relative;display:inline-flex;align-items:center;justify-content:center;vertical-align:middle;font:700 14px Georgia,serif;text-transform:none;letter-spacing:0}
button.i::after{content:"";position:absolute;inset:-8px}
.vh{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);clip-path:inset(50%);white-space:nowrap}
.gl{display:block;background:var(--bg);border-left:4px solid var(--mut);border-radius:6px;padding:8px 12px;margin:8px 0;font-size:15px;font-weight:400;line-height:1.5;color:var(--ink);text-transform:none;letter-spacing:normal}
.gl[hidden]{display:none}
@media (max-width:1099px){.flow{grid-template-columns:minmax(0,1fr);row-gap:36px}.line{display:none}.more{grid-template-columns:minmax(0,1fr);row-gap:20px}.tchip{white-space:normal}}
@media (prefers-reduced-motion:reduce){*{transition:none!important}details[open]>summary .chev{transform:none}}`

// htmlJS is the only script (informe HTML v1 §6, v2 §7): copy a prompt,
// with the aria-live notice of v2 §2; save the card the binary generated,
// from its templates, with a Blob; copy or download the export for your AI
// (copying falls back to downloading); open and close a help «i». No
// network, no storage, no timer but the copy notices'.
const htmlJS = `document.querySelectorAll('button[data-copied]').forEach(function(b){b.addEventListener('click',function(){var p=b.previousElementSibling;var l=b.nextElementSibling;function sel(){p.hidden=false;var r=document.createRange();r.selectNodeContents(p);var s=window.getSelection();s.removeAllRanges();s.addRange(r);l.textContent=document.querySelector('[data-copyfail]').getAttribute('data-copyfail')}try{navigator.clipboard.writeText(p.innerText).then(function(){l.textContent=b.dataset.copied;setTimeout(function(){l.textContent=''},1500)},sel)}catch(e){sel()}})});
var cb=document.getElementById('card-button');
function save(c,type,name){var a=document.createElement('a');a.href=URL.createObjectURL(new Blob([c],{type:type}));a.download=name;document.body.appendChild(a);a.click();a.remove()}
if(cb){cb.addEventListener('click',function(){save(document.getElementById('card-svg').innerHTML,'image/svg+xml',cb.dataset.svg);save(document.getElementById('card-txt').content.textContent,'text/plain',cb.dataset.txt)})}
var ac=document.getElementById('ai-copy'),ad=document.getElementById('ai-download');
function aiText(){return document.getElementById('ai-export').content.textContent}
function aiSave(){save(aiText(),'text/markdown',ad.dataset.file)}
if(ad){ad.addEventListener('click',aiSave)}
if(ac){ac.addEventListener('click',function(){var l=ac.nextElementSibling;try{navigator.clipboard.writeText(aiText()).then(function(){l.textContent=ac.dataset.done;setTimeout(function(){l.textContent=''},1500)},aiSave)}catch(e){aiSave()}})}
document.querySelectorAll('button.i').forEach(function(b){b.addEventListener('click',function(e){e.preventDefault();e.stopPropagation();var g=document.getElementById(b.getAttribute('aria-controls'));var open=b.getAttribute('aria-expanded')==='true';b.setAttribute('aria-expanded',open?'false':'true');g.hidden=open})});`

// Icons (§2): 22×22 by default, viewBox 0 0 24 24, in the group's colour.
func icon(kind, colour string, size int) string {
	s := strconv.Itoa(size)
	head := `<svg width="` + s + `" height="` + s + `" viewBox="0 0 24 24" aria-hidden="true">`
	switch kind {
	case "red":
		return head + `<path d="M12 2.5 1.5 21h21L12 2.5z" fill="` + colour + `"/><path d="M12 9v5.5" stroke="#fff" stroke-width="2.2" stroke-linecap="round"/><circle cx="12" cy="17.6" r="1.3" fill="#fff"/></svg>`
	case "yellow":
		return head + `<circle cx="12" cy="12" r="10" fill="` + colour + `"/><path d="M12 7v6" stroke="#fff" stroke-width="2.2" stroke-linecap="round"/><circle cx="12" cy="16.5" r="1.3" fill="#fff"/></svg>`
	}
	return head + `<circle cx="12" cy="12" r="10" fill="` + colour + `"/><path d="m7.5 12.5 3 3 6-6.5" stroke="#fff" stroke-width="2.2" fill="none" stroke-linecap="round" stroke-linejoin="round"/></svg>`
}

// bandVar is the colour token of a band.
var bandVar = map[string]string{
	index.BandExposed: "var(--red)", index.BandOpenGaps: "var(--amb)", index.BandContained: "var(--grn)",
}

// htmlCtx carries what the HTML renderer shares.
type htmlCtx struct {
	// soleRow draws a row with no header of its own: its body, open, under
	// its problem's header, which already says its title (soleRowOf).
	soleRow bool
	// inMap draws a piece for the map's panel, which shows the one-click
	// fix in its own block instead of under the fix box.
	inMap bool
	// fixes counts the «How to fix it» boxes drawn in the current problem
	// of the detail: only the first is open. nil outside a problem.
	fixes  *int
	v      V2
	cat    catalog.Catalog
	home   string
	sb     *strings.Builder
	score  map[string]*index.AgentIndex // agent id → its score
	gloss  *int                         // the last help id, g1, g2…
	exists func(name string) bool       // a file of the reports directory exists
	rows   map[string]*credRow          // finding id → its row (v3 §12.2)
	local  time.Time                    // the run's time in the report's timezone (BV-148)
}

// help is the «i» of term (§4): the button and, right after it, its hidden
// answer, with an id unique in the page.
func (c htmlCtx) help(term string) string {
	*c.gloss++
	id := "g" + strconv.Itoa(*c.gloss)
	q, a := c.t("html.gloss."+term+".q", nil), c.t("html.gloss."+term+".a", nil)
	return `<button type="button" class="i" aria-expanded="false" aria-controls="` + id + `"><span aria-hidden="true">i</span><span class="vh">` + q +
		`</span></button><span class="gl" id="` + id + `" hidden><b>` + q + `</b> ` + a + `</span>`
}

func (c htmlCtx) t(key string, p map[string]string) string {
	return html.EscapeString(c.cat.Text(key, p))
}

func (c htmlCtx) w(format string, a ...any) { fmt.Fprintf(c.sb, format, a...) }

// listNames joins names with ", " and html.list.and before the last (§3.2).
func listNames(cat catalog.Catalog, names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + cat.Text("html.list.and", nil) + names[len(names)-1]
}

// userPath replaces the user's folder at the start of file with repl
// ("%USERPROFILE%" for the agent prompt, "~" for the manual steps; §5).
func userPath(file, home, repl string) string {
	if home == "" {
		return untrusted.PlainText(file)
	}
	h := strings.TrimRight(graph.CanonicalPath(home), "/")
	if strings.HasPrefix(graph.CanonicalPath(file), h+"/") {
		return untrusted.PlainText(repl + file[len(h):])
	}
	return untrusted.PlainText(file)
}

// langLinks is the link to the same page in each other language (informe
// HTML v3 §19): the fixed-name page report.<lang>.html, which lives next to
// report.html in the reports directory (BV-183: no longer the dated page); the
// text is the page's own html.lang_switch, written in the target language.
func (c htmlCtx) langLinks() string {
	var b strings.Builder
	for _, l := range catalog.Langs() {
		if l == c.cat.Lang() {
			continue
		}
		fmt.Fprintf(&b, `<a class="lang" href="%s" hreflang="%s" lang="%s">%s</a>`,
			html.EscapeString(LangFileName(l)), html.EscapeString(l), html.EscapeString(l), c.t("html.lang_switch", nil))
	}
	return b.String()
}

// PageName is the dated page of a run in lang: <base>.<lang>.html
// (decision 2026-10-27, primer uso con un solo .exe, U7).
func PageName(base, lang string) string { return base + "." + lang + ".html" }

// RenderHTML renders the visual report (informe HTML v3 over v1 and v2):
// the header, the three steps, what we could not read, the «More» strip
// and the footer, from v and the catalog only. home is the user's folder,
// for the paths of the fix boxes.
func RenderHTML(v V2, cat catalog.Catalog, home string, loc *time.Location) string {
	return renderHTML(v, cat, home, loc, func(string) bool { return false })
}

// renderHTML is RenderHTML; exists says whether a file is in the reports
// directory (the memory's links, v2 §5).
func renderHTML(v V2, cat catalog.Catalog, home string, loc *time.Location, exists func(string) bool) string {
	if loc == nil {
		loc = time.Local
	}
	at, err := time.Parse(time.RFC3339, v.GeneratedAt)
	if err != nil {
		at = time.Now()
	}
	local := at.In(loc)
	var sb strings.Builder
	c := htmlCtx{v: v, cat: cat, home: home, sb: &sb, score: map[string]*index.AgentIndex{}, gloss: new(int), exists: exists, rows: credRows(v), local: local}
	for i := range v.Index.Agents {
		c.score[v.Index.Agents[i].AgentID] = &v.Index.Agents[i]
	}
	c.w(`<!DOCTYPE html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>%s</title><script>document.documentElement.classList.add('js')</script><style>%s</style></head><body>`,
		html.EscapeString(cat.Lang()), c.t("html.doc_title", nil), htmlCSS()+c.osCSS()+sheetCSS()+r3CSS()+mapCSS)

	// BV-236 §1: the top bar and the sheet replace the old header and step 1.
	c.renderBar()
	// The first screen in three blocks: result, findings by problem, template.
	iss := c.issues()
	c.renderR3(iss)
	// «Computer profile» and Claude Code in detail, views of the same page;
	// without JavaScript they show here, below the first screen.
	c.renderProfileViews()
	// BV-278: the frontier between the summary and the problems' steps, as
	// wide as main and just above it.
	c.renderDetail(iss)
	c.w(`<main class="rep">`)

	// Each problem's steps, behind the table's links, then the folded
	// dismissed and accepted findings.
	c.w(`<div id="todo">`)
	c.renderR3Steps(iss)
	c.renderDismissed()
	c.renderAccepted()
	c.w(`</div>`)

	// BV-158 part 3: below the flow, in this order.
	// a) «How to fix it»: the agent-fix block (always).
	c.renderHowFix(local)
	// b) «Your space» (always): connected status, or the pitch to connect.
	c.renderYourSpace()
	// «Your company», only with a company configuration: a section of the
	// body, before the footer notes.
	c.renderCompany()
	// BV-210 §2: the problem-notebook lines — sent this run (checkbox), and/or
	// still unsent (we'll ask next time).
	c.renderProblemsNote()
	// c) What we could not read, and other signals on this computer (always,
	// when there are any): never hidden.
	c.renderCoverage()
	c.renderSignals()
	// d) Only when not connected: a folded «More information» with the detail
	// that left the page (your agents, since the last check, how your agents
	// work, the automatic check, how this analysis was made). When connected,
	// all of that is in the space, so none of this is in the report, and the
	// footer and the old bottom strip are gone with it.
	if !c.v.SpaceConnected {
		c.renderMoreInfo(local)
		c.renderOverviewDialog()
		c.renderAssumeDialog()
	}
	c.w(`</main><script>%s</script></body></html>`+"\n", htmlJS+"\n"+dialogJS+"\n"+sheetJS+"\n"+foldJS+"\n"+mapJS)
	return sb.String()
}

// renderProblemsNote writes the one-line problem-notebook notes (BV-210 §2):
// «We sent {n} problems» when the checkbox sent some this run, and «There are
// {n} unsent problems…» when any remain. Nothing when there are none.
func (c *htmlCtx) renderProblemsNote() {
	if c.v.ProblemsSentThisRun > 0 {
		c.w(`<p class="problems-note">%s</p>`, c.cat.Plural("report.problems.sent", c.v.ProblemsSentThisRun, map[string]string{"n": strconv.Itoa(c.v.ProblemsSentThisRun)}))
	}
	if c.v.ProblemsUnsent > 0 && !c.v.ProblemsWillAsk {
		c.w(`<p class="problems-note">%s</p>`, c.cat.Plural("report.problems.unsent", c.v.ProblemsUnsent, map[string]string{"n": strconv.Itoa(c.v.ProblemsUnsent)}))
	}
	// Whether usage statistics are on, with how to change it.
	if c.v.UsageState != "" {
		c.w(`<p class="problems-note">%s</p>`, c.t(c.v.UsageState, nil))
	}
}

// scoredAgentsOf are the evaluated agents with a score, lowest first (ties by
// name; v3 §3 point 6). Free function so the report and the space view sort
// the same way (BV-203 point 9 / CTO-30 A1).
func scoredAgentsOf(v V2) []*index.AgentIndex {
	var out []*index.AgentIndex
	for i := range v.Index.Agents {
		if v.Index.Agents[i].Value != nil {
			out = append(out, &v.Index.Agents[i])
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if *out[i].Value != *out[j].Value {
			return *out[i].Value < *out[j].Value
		}
		return out[i].Agent < out[j].Agent
	})
	return out
}

// agentOfFinding resolves the agent whose score a finding moves — the single
// rule the report (agentScore) and the space view (findingWeightAndAfter)
// share (CTO-30 A1). A machine finding (cred_in_git)
// is in every agent's score and resolves to the lowest-scored agent, ties by
// name, exactly as the report's card does; any other finding resolves to the
// agent of its first evidence node. Returns false when no scored agent matches.
func agentOfFinding(v V2, f rules.Finding) (*index.AgentIndex, bool) {
	if rules.IsMachineFinding(f) {
		if s := scoredAgentsOf(v); len(s) > 0 {
			return s[0], true
		}
		return nil, false
	}
	if len(f.Evidence.Nodes) == 0 {
		return nil, false
	}
	agentID := f.Evidence.Nodes[0]
	for i := range v.Index.Agents {
		if v.Index.Agents[i].AgentID == agentID {
			return &v.Index.Agents[i], true
		}
	}
	return nil, false
}

// scoredAgents are the evaluated agents with a score, lowest first (ties
// by name; v3 §3 point 6).
func (c htmlCtx) scoredAgents() []*index.AgentIndex {
	return scoredAgentsOf(c.v)
}

// scored is the agent with the lowest score: the step 1 score and the card
// (v3 §3 point 6).
func (c htmlCtx) scored() (*index.AgentIndex, bool) {
	if s := c.scoredAgents(); len(s) > 0 {
		return s[0], true
	}
	return nil, false
}

// unknownBody is the key of an evaluated agent's «What we don't know»
// paragraph (v3 §3 point 6): Cursor has its own.
func unknownBody(agent string) string {
	switch agent {
	case graph.ClientDisplayName(knowledge.CursorProduct):
		return "html.unknown.body.cursor"
	case graph.ClientDisplayName(knowledge.GrokBuildProduct):
		// Grok Build inherits Claude Code's and Cursor's configuration
		// (BV-140, CTO-16 Grok §5).
		return "html.unknown.body.grok-build"
	}
	return "html.unknown.body"
}

// ofScoredAgent reports a finding of the score's agent: its agent's, or
// one with no agent, which weighs in every agent's score.
func (c htmlCtx) ofScoredAgent(f rules.Finding, a *index.AgentIndex) bool {
	return rules.IsMachineFinding(f) || slices.Contains(rules.FindingAgentIDs(f), a.AgentID)
}

// renderCoverage is «What we could not read» (§6.1), only when there are
// coverage gaps or projects whose check did not finish. The global time limit
// is not a code here (BV-155): step 1 carries the limit, so it is left out and
// the block is absent when nothing else remains.
//
// The projects that went over their own minute come first, by path, between
// a paragraph that says what that means and a line that says what to do; the
// findings line of block 2 links to that paragraph (timeoutAnchor). Each
// source not read then says why in words, not as its reason code.
func (c htmlCtx) renderCoverage() {
	cov := c.v.Coverage
	scanErrs := make([]string, 0, len(cov.ScanErrors))
	for _, s := range cov.ScanErrors {
		if s != scan.GlobalTimeoutScope {
			scanErrs = append(scanErrs, s)
		}
	}
	timedOut := timedOutRepos(c.v)
	gaps := len(cov.SourcesFailed)+len(cov.AgentsUnsupported)+len(scanErrs)+len(cov.Notes) > 0 || !cov.GraphBuilt || cov.BinarySkipped > 0
	if !gaps && len(timedOut) == 0 {
		return
	}
	c.w(`<div class="cov"><h3>%s</h3>`, c.t("html.coverage.title", nil))
	if k := len(timedOut); k > 0 {
		c.w(`<p id="%s">%s</p><ul>`, timeoutAnchor, c.t(c.cat.One("html.coverage.timeout", k), map[string]string{"k": strconv.Itoa(k)}))
		for _, r := range timedOut {
			c.w(`<li><code>%s</code></li>`, html.EscapeString(untrusted.PlainText(r)))
		}
		c.w(`</ul><p class="cov-after">%s</p>`, c.t("html.coverage.timeout.after", nil))
	}
	if !gaps {
		c.w(`</div>`)
		return
	}
	c.w(`<p>%s</p><ul>`, c.t("html.coverage.body", nil))
	// BV-193 D3: informational coverage notes render their full signed sentence.
	for _, n := range cov.Notes {
		c.w(`<li>%s</li>`, c.t(n, nil))
	}
	for _, f := range cov.SourcesFailed {
		c.w(`<li><code>%s</code> — %s</li>`, html.EscapeString(untrusted.PlainText(f.Path)), html.EscapeString(reasonText(c.cat, f.Reason)))
	}
	for _, a := range cov.AgentsUnsupported {
		c.w(`<li><code>%s</code> (%s)</li>`, html.EscapeString(untrusted.PlainText(a.ConfigPath)), html.EscapeString(untrusted.PlainText(a.Platform)))
	}
	for _, s := range scanErrs {
		c.w(`<li><code>%s</code></li>`, html.EscapeString(untrusted.PlainText(s)))
	}
	if !cov.GraphBuilt {
		c.w(`<li><code>%s</code></li>`, graph.FileName)
	}
	// BV-186: the binary files not opened, as one line.
	if cov.BinarySkipped > 0 {
		c.w(`<li>%s</li>`, html.EscapeString(c.cat.Plural("coverage.binary_skipped", cov.BinarySkipped, map[string]string{"n": strconv.Itoa(cov.BinarySkipped)})))
	}
	c.w(`</ul></div>`)
}

// timeoutAnchor is the id of the paragraph about the projects that did not
// finish, the target of the findings line's link.
const timeoutAnchor = "not-finished"

// reasonText is why a source was not read, in words: the catalog's text for
// its reason code (the part of the reason before ": "). A code with no text
// in the catalog keeps the code as it is.
func reasonText(cat catalog.Catalog, reason string) string {
	code, _, _ := strings.Cut(reason, ": ")
	if key := "html.coverage.reason." + code; cat.Has(key) {
		return cat.Text(key, nil)
	}
	return untrusted.PlainText(code)
}

// coverageReasonKeys are the texts of the five reason codes.
func coverageReasonKeys() []string {
	keys := make([]string, 0, len(graph.ReasonCodes))
	for _, code := range graph.ReasonCodes {
		keys = append(keys, "html.coverage.reason."+code)
	}
	return keys
}

// renderSignals is «Other signals on this computer» (§9.4): the red
// technical-report categories, not in the score. Never hidden.
func (c htmlCtx) renderSignals() {
	if len(c.v.Signals) == 0 {
		return
	}
	c.w(`<div class="cov"><h3>%s</h3><p class="note">%s</p><ul class="sig">`, c.t("html.signals.title", nil), c.t("html.signals.note", nil))
	for _, sg := range c.v.Signals {
		n := ""
		if sg.Count > 1 {
			n = ` <span class="n">· ` + strconv.Itoa(sg.Count) + `</span>`
		}
		fill := "var(--redfill)"
		if !sg.red {
			fill = "var(--ambfill)" // a yellow signal (own_task_changed)
		}
		c.w(`<li><span class="dot" style="background:%s"></span>%s%s</li>`, fill, c.t("html.signal."+sg.Category, nil), n)
	}
	c.w(`</ul></div>`)
}

// renderSheetNotes are the warnings the old step 1 carried, kept under the
// sheet (BV-236 §1 replaces step 1, not what the person must know): what
// this run sent (BV-142), test data and what the configuration hides, the time limit, the
// integrity check and an old knowledge base.
func (c htmlCtx) renderSheetNotes() {
	var sb strings.Builder
	cc := c
	cc.sb = &sb
	cc.renderNotes()
	c.w(`<div class="sheetnotes">%s</div>`, sb.String())
}

func (c htmlCtx) renderNotes() {
	v := c.v
	// BV-142: the promise line follows the real send result: «sent only your
	// encrypted results» only when this review's package was sent, else «sent
	// nothing».
	headerKey := "html.header"
	if v.SpaceSentDate != "" {
		headerKey = "html.header_sent"
	}
	c.w(`<p class="meta promise">%s</p>`, c.t(headerKey, map[string]string{"date": c.cat.DayLabel(c.local)}))
	// BV-158: the silenced counts are not dropped — they are warnings after the
	// two-line meta block, like the others (never in the block). Test data first,
	// then what the configuration hides; nothing when the count is 0.
	if n := v.Silenced.Count; n > 0 {
		c.w(`<p class="meta warn">%s</p>`, html.EscapeString(c.cat.Plural("html.silenced", n, map[string]string{"count": strconv.Itoa(n)})))
	}
	if n := v.HiddenCount(); n > 0 {
		c.w(`<p class="meta warn">%s</p>`, html.EscapeString(c.cat.Plural("html.silenced.config", n, map[string]string{"count": strconv.Itoa(n)})))
	}
	if v.limitReached { // BV-155: the global time limit expired before every project was checked
		c.w(`<p class="meta warn">%s</p>`, html.EscapeString(c.cat.Text(limitReachedKey(v.notReviewed, v.repos),
			map[string]string{"left": strconv.Itoa(v.notReviewed), "projects": strconv.Itoa(v.repos)})))
	}
	if v.integrityNotChecked { // v3 §17.5: the state could not be read (J1)
		c.w(`<p class="meta warn">%s</p>`, c.t("html.integrity.not_checked", nil))
	}
	if v.storeNew != "" { // BV-222: a Microsoft Store update accepted by the integrity check
		c.w(`<p class="meta">%s</p>`, html.EscapeString(c.cat.Text("report.integrity.binary_store", map[string]string{"old": v.storeOld, "new": v.storeNew})))
	}
	if v.adminNew != "" { // an update the administrator's fingerprint list accepted
		c.w(`<p class="meta">%s</p>`, html.EscapeString(c.cat.Text("report.integrity.binary_admin_list", map[string]string{"old": v.adminOld, "new": v.adminNew})))
	}
	// BV-148: the program's knowledge is more than 14 days older than its last
	// review — it may miss newer agent behaviour. Compared offline, against the
	// run's own local date; no URL (the report carries none).
	if knowledgeOld(c.local, knowledge.ReviewedOn) {
		c.w(`<p class="meta warn">%s</p>`, c.t("html.knowledge.old", map[string]string{"date": knowledgeDate(c.cat, knowledge.ReviewedOn)}))
	}
}

// knowledgeOld reports whether the run's local date is more than 14 days after
// reviewedOn (BV-148): 14 days exactly is not old, 15 is. Dates are compared as
// calendar days, so the time of day and the timezone offset do not matter.
func knowledgeOld(local time.Time, reviewedOn string) bool {
	r, err := time.Parse("2006-01-02", reviewedOn)
	if err != nil {
		return false
	}
	day := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return day(local).Sub(day(r)) > 14*24*time.Hour
}

// gitEnvHelp is the «i» env after cred_in_git's impact, only when the key
// is also in a .env* file (v3 §9.2).
func (c htmlCtx) gitEnvHelp(f rules.Finding) string {
	if f.Rule != rules.RuleCredInGit {
		return ""
	}
	for _, file := range graph.CredentialFiles(graph.Node{Locations: f.Evidence.Locations}) {
		if strings.HasPrefix(strings.ToLower(filepath.Base(filepath.FromSlash(strings.ReplaceAll(file, `\`, "/")))), ".env") {
			return c.help("env")
		}
	}
	return ""
}

// renderRotate is the body of rotate_credential (v3 §9.2, BV-314): the three
// steps, the second telling the person to mark the finding «I have changed
// it» in `rosmarops findings`; then, folded, «Other ways to record it»: its
// note, the button that copies html.agent.prompt.rotated with the
// configuration file and the entry, and «I'd rather do it by hand» with the
// same entry. wide is the step 2 button.
func (c htmlCtx) renderRotate(f rules.Finding, a rules.Action, wide bool) {
	p := c.params(f)
	c.w(`<ol class="rot"><li>%s</li><li>%s</li><li>%s</li></ol>`, c.t("html.fix.rotate.step1", p), codeTicks(c.t("html.fix.rotate.step2", p)), c.t("html.fix.rotate.step3", p))
	pp := copyParams(p)
	pp["file"] = userPath(a.File, c.home, c.v.homePrefix())
	class := ""
	if wide {
		class = ` class="wide"`
	}
	c.w(`<details class="manual"><summary><span class="chev" aria-hidden="true">›</span>%s</summary><p>%s</p>`, c.t("html.fix.rotate.other", p), c.t("html.fix.rotate.other.note", p))
	c.w(`<pre hidden>%s

%s</pre><button type="button"%s data-copied="%s">%s</button><span class="live" aria-live="polite"></span>`,
		c.t("html.agent.prompt.rotated", pp), html.EscapeString(untrusted.VisiblePaste(a.Value)), class, c.t("html.fix.copied", p), c.t("html.fix.copy.rotated", p))
	mp := copyParams(p)
	mp["file"] = userPath(a.File, c.home, "~")
	// By hand, the entry inside its list, nested in full (v3 §14.3).
	c.w(`<details class="manual"><summary><span class="chev" aria-hidden="true">›</span>%s</summary><ol><li>%s</li><li>%s<pre>%s</pre></li><li>%s</li></ol></details></details>`,
		c.t("html.fix.manual", p), c.manualOpen(mp), c.t("html.fix.manual.rotated", p), html.EscapeString(rotatedNested(untrusted.VisiblePaste(a.Value))), c.t("html.fix.manual.save", p))
}

// codeTicks puts each `…` of an already escaped text inside <code> (BV-314:
// the command in html.fix.rotate.step2). An unpaired backtick is left as it is.
func codeTicks(escaped string) string {
	parts := strings.Split(escaped, "`")
	if len(parts) < 3 {
		return escaped
	}
	var b strings.Builder
	for i, part := range parts {
		switch {
		case i == 0:
		case i%2 == 1 && i < len(parts)-1:
			b.WriteString("<code>")
		case i%2 == 0:
			b.WriteString("</code>")
		default:
			b.WriteString("`")
		}
		b.WriteString(part)
	}
	return b.String()
}

// rotatedNested is the rotate_credential entry inside
// {"allow_list": {"rotated_credentials": [entry]}}, indented by 2 spaces
// as the entry is (v3 §14.3). An entry that is not a JSON object is
// returned as it is.
func rotatedNested(entry string) string {
	var e map[string]any
	if json.Unmarshal([]byte(entry), &e) != nil {
		return entry
	}
	out, err := json.MarshalIndent(map[string]any{"allow_list": map[string]any{"rotated_credentials": []any{e}}}, "", "  ")
	if err != nil {
		return entry
	}
	return string(out)
}

// renderDismissed is the folded «Dismissed by you» section (BV-184), after
// «what remains»: only when there is at least one dismissed finding this run,
// with its title and the list of their titles. The person removes them from
// the list with the «No me afecta» window, not from the report.
func (c htmlCtx) renderDismissed() {
	if len(c.v.Dismissed) == 0 {
		return
	}
	c.w(`<section aria-labelledby="dismissed"><details class="rest"><summary><span class="chev" aria-hidden="true">›</span><span id="dismissed">%s</span></summary><ul>`,
		html.EscapeString(c.cat.Text("report.dismissed.title", map[string]string{"n": strconv.Itoa(len(c.v.Dismissed))})))
	for _, f := range c.v.Dismissed {
		c.w(`<li>%s</li>`, c.title(f))
	}
	c.w(`</ul></details></section>`)
}

// renderAccepted is the folded «Accepted by you» group (BV-236 §5), below
// «Dismissed by you» and like it: each accepted finding with the date the
// person accepted it. They keep counting in the score.
func (c htmlCtx) renderAccepted() {
	var acc []rules.Finding
	for _, f := range c.v.Findings {
		if f.Accepted != nil {
			acc = append(acc, f)
		}
	}
	if len(acc) == 0 {
		return
	}
	c.w(`<section aria-labelledby="accepted"><details class="rest"><summary><span class="chev" aria-hidden="true">›</span><span id="accepted">%s</span></summary><ul>`,
		html.EscapeString(c.cat.Text("report.accepted.title", map[string]string{"n": strconv.Itoa(len(acc))})))
	for _, f := range acc {
		date := f.Accepted.Date
		if t, err := time.Parse("2006-01-02", date); err == nil {
			date = c.cat.LongDate(t)
		}
		c.w(`<li>%s <span class="mut">· %s</span></li>`, c.title(f), c.t("report.accepted.on", map[string]string{"date": date}))
	}
	c.w(`</ul></details></section>`)
}

// renderRow is one row of step 3 (v3 §5): the title and the memory's
// verdict as text; open, the card body of v1 §3.6.
func (c htmlCtx) renderRow(f rules.Finding) {
	p := c.params(f)
	if c.soleRow {
		c.w(`<div class="rb rb-sole" id="%s">`, html.EscapeString(f.ID))
	} else {
		c.w(`<details class="row"><summary><span class="chev" aria-hidden="true">›</span><span class="t">%s</span><span class="x">%s</span></summary><div class="rb" id="%s">`,
			c.rowTitle(f), c.verdict(f), html.EscapeString(f.ID))
	}
	// BV-153: the file each finding is in, on the card's first line, so a
	// person can check it without opening «Technical details» (which is
	// unchanged). Same locations the «Where» line shows there; for
	// cred_in_git, the commit and the file inside the project (BV-219).
	c.findingWhere(f)
	// A finding with no impact paragraph of its own says what it means here,
	// in the HTML report only.
	what := c.whatItMeansHTML(f)
	c.w(`<p>%s%s</p>`, what, c.configHelp(f)+c.gitEnvHelp(f))
	if o := c.others(f); o != "" {
		c.w(`<p>%s</p>`, o)
	}
	if f.Radius == rules.RadiusAnyProject {
		c.w(`<p><span class="chip-any">%s</span></p>`, c.t(c.cat.One("html.chip.any_project", c.v.repos), p))
	}
	if c.multi(f) {
		c.renderMultiRow(f)
		return
	}
	if g := c.gain(f, false); g != "" {
		c.w(`%s`, g)
	}
	c.renderRowFix(f)
	c.w(`<details class="tech"><summary>%s</summary><p>%s `, c.t("html.tech", nil), c.t("html.tech.where", nil))
	c.where(f.Evidence.Locations)
	c.w(`</p><p>%s</p><ul>`, c.t("html.tech.confidence."+f.Confidence, p))
	c.assumptions(f)
	c.w(`</ul></details></div>%s`, c.rowEnd())
}

// renderRowFix is a single finding's «what to do»: its fix box, its own step
// or the line that says there is none. The row and the map's panel share it.
func (c htmlCtx) renderRowFix(f rules.Finding) {
	p := c.params(f)
	if f.Rule == rules.RulePackageKnownMalicious {
		c.w(`<p>%s</p>`, html.EscapeString(c.cat.Text("finding.package_known_malicious.action", malParams(f)))) // BV-100
	} else if f.Rule == rules.RuleProjectHookRunsRepoScript {
		c.w(`<p>%s</p>`, html.EscapeString(c.cat.Text("finding.project_hook_runs_repo_script.fix", c.params(f)))) // BV-107
	} else if f.Rule == rules.RuleMCPExternalAction {
		c.w(`<p>%s</p>`, html.EscapeString(mcpAction(c.cat, f, c.params(f)))) // BV-124: the «what to do»
	} else if f.Rule == rules.RuleN8NMCPBridge || f.Rule == rules.RuleN8NKeyWithData {
		c.w(`%s`, c.n8nSteps(f)) // BV-175: the steps
	} else if a, ok := rules.BestAction(f, c.v.Findings); ok {
		c.renderFix(f, a, "html.fix.title")
	} else if key := orchestratorFixKey(f); key != "" {
		c.w(`<p>%s</p>`, html.EscapeString(c.cat.Text(key, sentenceParams(c.cat, f)))) // BV-264: its one step
	} else {
		c.w(`<p>%s</p>`, c.t("html.fix.none", p)) // v3 §15.3
	}
	if src := c.sourceText(f); src != "" {
		c.w(`<p>%s</p>`, html.EscapeString(src))
	}
}

// rowEnd closes a row: its details, unless it is drawn as its problem's sole
// row (soleRow).
func (c htmlCtx) rowEnd() string {
	if c.soleRow {
		return ""
	}
	return `</details>`
}

// gain is the p.gain line of f (v3 §15.3), html.gain.agent… in a merged
// row's agent block: with a full action, the score of f's agent without f;
// with a radius_only action, the score after that action, projected as
// today's (I6); with a partial action or none, html.gain.if_gone with the
// score without f.
func (c htmlCtx) gain(f rules.Finding, agent bool) string {
	a, ok := c.agentScore(f)
	if !ok || a.Value == nil {
		return ""
	}
	key := "html.gain"
	if agent {
		key = "html.gain.agent"
	}
	for _, wt := range a.Weights {
		if wt.FindingID != f.ID {
			continue
		}
		then := wt.Without
		act, has := rules.BestAction(f, c.v.Findings)
		switch {
		case has && act.Completeness == rules.CompletenessFull:
		case has && act.Completeness == rules.CompletenessRadiusOnly:
			v, ok := c.v.radiusProj[a.AgentID][act.ID]
			if !ok {
				return ""
			}
			then = v
		default:
			key += ".if_gone"
		}
		return `<p class="gain">` + c.t(key, map[string]string{"agent": f.Params.Agent, "now": strconv.Itoa(*a.Value), "then": strconv.Itoa(then)}) + `</p>`
	}
	return ""
}

// countRule is the number of findings of rule.
func (c htmlCtx) countRule(rule string) int {
	n := 0
	for _, f := range c.v.Findings {
		if f.Rule == rule {
			n++
		}
	}
	return n
}

// renderMultiRow is the rest of a merged row's body (v3 §14.1): a fix box
// per agent with its own action, gain and texts; one details.tech with the
// locations joined and each agent's confidence and assumptions.
func (c htmlCtx) renderMultiRow(f rules.Finding) {
	ms := c.members(f)
	for _, m := range ms {
		if a, ok := rules.BestAction(m, c.v.Findings); ok {
			c.renderFixBox(m, a, c.t("html.fix.title.agent", map[string]string{"agent": m.Params.Agent}), c.gain(m, true))
		} else if isFolderRowRule(m.Rule) {
			// Its one step, for each agent (it names the agent
			// whose settings block or trust the folder).
			c.w(`<p>%s</p>`, html.EscapeString(c.cat.Text(orchestratorFixKey(m), sentenceParams(c.cat, m))))
		}
	}
	var locs []string
	for _, m := range ms {
		locs = append(locs, m.Evidence.Locations...)
	}
	c.w(`<details class="tech"><summary>%s</summary><p>%s `, c.t("html.tech", nil), c.t("html.tech.where", nil))
	c.where(uniqueSorted(locs))
	c.w(`</p>`)
	for _, m := range ms {
		c.w(`<p><b>%s</b></p><p>%s</p><ul>`, html.EscapeString(m.Params.Agent), c.t("html.tech.confidence."+m.Confidence, c.params(m)))
		c.assumptions(m)
		c.w(`</ul>`)
	}
	c.w(`</details></div>%s`, c.rowEnd())
}

// rowLocations are the locations the card's «Found in» line shows for a
// finding (BV-153): a merged row's combined, deduplicated list (the same one
// renderMultiRow builds for «Technical details»), or a single finding's own.
func (c htmlCtx) rowLocations(f rules.Finding) []string {
	if c.multi(f) {
		var locs []string
		for _, m := range c.members(f) {
			locs = append(locs, m.Evidence.Locations...)
		}
		return uniqueSorted(locs)
	}
	return f.Evidence.Locations
}

// whereLine writes the card's «Found in» line: the first location in a
// <code>, then how many more (BV-153). Nothing when there is no location.
func (c htmlCtx) whereLine(locs []string) {
	if len(locs) == 0 {
		return
	}
	c.w(`<p class="where">%s <code>%s</code>`, c.t("html.where", nil), html.EscapeString(untrusted.PlainText(locs[0])))
	if len(locs) > 1 {
		c.w(` %s`, c.t("html.tech.more", map[string]string{"count": strconv.Itoa(len(locs) - 1)}))
	}
	c.w(`</p>`)
}

// where is the «Where» line's locations: the first five, then how many
// more.
func (c htmlCtx) where(locs []string) {
	for i, l := range locs {
		if i == 5 {
			c.w(` %s`, c.t("html.tech.more", map[string]string{"count": strconv.Itoa(len(locs) - 5)}))
			break
		}
		c.w(`<code>%s</code> `, html.EscapeString(untrusted.PlainText(l)))
	}
}

// assumptions are f's own assumptions as list items, with f's params.
func (c htmlCtx) assumptions(f rules.Finding) {
	p := c.params(f)
	for _, a := range f.Evidence.Assumptions {
		if !sharedAssumption[a] {
			c.w(`<li>%s</li>`, c.t("unknown."+a, p))
		}
	}
}

// withHTML is key's text, escaped, with the parameter name replaced by the
// markup raw.
func (c htmlCtx) withHTML(key string, p map[string]string, name, raw string) string {
	q := copyParams(p)
	q[name] = "\x00"
	parts := strings.SplitN(c.cat.Text(key, q), "\x00", 2)
	if len(parts) != 2 {
		return c.t(key, p)
	}
	return html.EscapeString(parts[0]) + raw + html.EscapeString(parts[1])
}

// verdict is the memory verdict of a row, as text (v3 §5); none on the
// first run and for not_comparable.
func (c htmlCtx) verdict(f rules.Finding) string {
	if !c.v.memoryPrev || f.Memory == nil {
		return ""
	}
	switch f.Memory.Verdict {
	case memory.VerdictNew:
		return c.t("html.verdict.new", nil)
	case memory.VerdictStillObserved:
		date := f.Memory.OpenSince
		if d, err := time.Parse("2006-01-02", f.Memory.OpenSince); err == nil {
			date = c.cat.DayMonthLabel(d)
		}
		return c.t("html.verdict.still", map[string]string{"date": date})
	case memory.VerdictObservedAgain:
		return c.t("html.verdict.again", nil)
	case memory.VerdictNotChecked:
		return c.t("html.verdict.not_checked", nil)
	}
	return ""
}

// renderFix is the fix box of v1 §5 for action a, titled titleKey: the
// body of a step 3 row (v3 §5), whose only «i» is config.
func (c htmlCtx) renderFix(f rules.Finding, a rules.Action, titleKey string) {
	c.renderFixBox(f, a, c.t(titleKey, c.params(f)), "")
}

// renderFixBox is renderFix with its title, and a gain line after it (the
// boxes of a merged row, v3 §14.1), already escaped.
//
// The box folds under its title: in a problem of the detail only the first is
// open, so a problem with a box per agent shows one step to take, not all.
func (c htmlCtx) renderFixBox(f rules.Finding, a rules.Action, title, gain string) {
	p := c.params(f)
	open := " open"
	if c.fixes != nil {
		if *c.fixes > 0 {
			open = ""
		}
		*c.fixes++
	}
	c.w(`<details class="fix"%s><summary class="fix-t"><span class="chev" aria-hidden="true">›</span>%s</summary>%s`, open, title, gain)
	if a.Code == rules.ActionRotateCredential {
		c.renderRotate(f, a, false)
		c.w(`<div class="after">%s<span>%s</span></div></details>`, icon("green", "var(--grnfill)", 22), c.t("html.after.rotate", p)) // v3 §13.2
		return
	}
	if a.Code == rules.ActionRemoveFromDisk {
		c.w(`<p>%s</p><ul>`, c.t("html.fix.remove", p))
		for _, l := range a.Locations {
			c.w(`<li><code>%s</code></li>`, html.EscapeString(untrusted.PlainText(l)))
		}
		c.w(`</ul>`)
		c.w(`<div class="after">%s<span>%s</span></div></details>`, icon("green", "var(--grnfill)", 22), c.t("html.after.full", p))
		return
	}
	after := map[string]string{
		rules.CompletenessFull: "html.after.full", rules.CompletenessRadiusOnly: "html.after.radius", rules.CompletenessPartial: "html.after.partial",
	}[a.Completeness]
	if howOnly(a) {
		// BV-229 §2: nothing to paste, so no copy button and no empty «by
		// hand» block: the action's own .how text, as the box of today.
		mp := copyParams(p)
		mp["file"] = userPath(a.File, c.home, c.v.homePrefix())
		// «Fix it» first, when this one is also a fix RosmarOps applies.
		c.renderGuardConsole(f, a)
		c.w(`<p class="how">%s</p>`, c.t(howKey(c.cat, a.Code), mp))
		c.w(`<div class="after">%s<span>%s</span></div></details>`, icon("green", "var(--grnfill)", 22), c.t(after, p))
		return
	}
	prompt := "html.agent.prompt.merge"
	if !a.FileExists {
		prompt = "html.agent.prompt.create"
	}
	pp := copyParams(p)
	pp["file"] = userPath(a.File, c.home, c.v.homePrefix())
	// «Fix it» first; copying the instructions for the agent and doing it by
	// hand are the second choice, below it.
	c.renderGuardConsole(f, a)
	c.w(`<ol><li>%s</li><li>%s</li><li>%s</li></ol>`, c.t("html.fix.step1", p), c.t("html.fix.step2", p), c.t("html.fix.step3", p))
	c.w(`<pre>%s

%s</pre><button type="button" data-copied="%s">%s</button><span class="live" aria-live="polite"></span>`, c.t(prompt, pp), html.EscapeString(untrusted.VisiblePaste(a.Value)), c.t("html.fix.copied", p), c.t("html.fix.copy", p))
	mp := copyParams(p)
	mp["file"] = userPath(a.File, c.home, "~")
	add := "html.fix.manual.add"
	if !a.FileExists {
		add = "html.fix.manual.create"
	}
	c.w(`<details class="manual"><summary><span class="chev" aria-hidden="true">›</span>%s</summary><ol><li>%s</li><li>%s<pre>%s</pre></li><li>%s</li></ol></details>`,
		c.t("html.fix.manual", p), c.manualOpen(mp), c.t(add, p), html.EscapeString(untrusted.VisiblePaste(a.Value)), c.t("html.fix.manual.save", p))
	c.w(`<div class="after">%s<span>%s</span></div></details>`, icon("green", "var(--grnfill)", 22), c.t(after, p))
}

// renderGuardConsole is, under the fix box of an action that `rosmarops fix`
// applies with one click, first in the box: the «Fix it» button, the line
// that says what it does (guard.html.opens), and the command to run if the
// button opens nothing (guard.html.console.button; guard.html.console where
// there is no button).
//
// The report itself never changes anything. The button is a plain link to
// rosmarops://fix/<finding id>: it carries only the finding's id, never the
// change, and only opens RosmarOps's own window on this computer, which looks
// the finding up in its own last report and shows the exact change before
// the person applies it. Without JavaScript it is still a working link; on a
// computer where nothing handles rosmarops:// the command below it does the
// same.
//
// «Fix it» is only for a change that makes the finding go away. A change
// that only lowers the exposure has the same link under another name
// (guard.reduce.button) and says that the finding stays; a change that is
// already in the file has no button, only the line that says so.
func (c htmlCtx) renderGuardConsole(f rules.Finding, a rules.Action) {
	o, ok := c.guardOffer(f)
	if !ok || o.Plan.Recipe != a.Code {
		return
	}
	switch o.Kind {
	case guard.OfferApplied:
		if key := appliedKey(o.Plan.Recipe); key != "" {
			c.w(`<p class="how">%s</p>`, c.t(key, map[string]string{"agent": o.Plan.Agent}))
		}
	case guard.OfferReduce:
		// No link, no offer: the command alone would promise a fix.
		if u, ok := FixURL(f.ID); ok {
			c.w(`<p class="fixgo"><a class="fixbtn" href="%s">%s</a></p><p class="how">%s</p><p class="how">%s</p><p class="how">%s</p>`,
				html.EscapeString(u), c.t("guard.reduce.button", nil), c.t("guard.html.opens", nil), c.t("guard.reduce.confirm", nil),
				c.t("guard.html.console.button", map[string]string{"id": f.ID}))
		}
	default:
		if c.inMap {
			return // the map's panel shows it in its own block
		}
		console := "guard.html.console" // no button: the command is the way to fix it
		if u, ok := FixURL(f.ID); ok {
			c.w(`<p class="fixgo"><a class="fixbtn" href="%s">%s</a></p><p class="how">%s</p>`,
				html.EscapeString(u), c.t("guard.fix.button", nil), c.t("guard.html.opens", nil))
			console = "guard.html.console.button" // the command, if the button opens nothing
		}
		c.w(`<p class="how">%s</p>`, c.t(console, map[string]string{"id": f.ID}))
	}
}

// appliedKey is the text that says a recipe's change is already in the file;
// "" for a recipe with no text for it.
func appliedKey(recipe string) string {
	switch recipe {
	case rules.ActionAskEditRule:
		return "guard.applied"
	case rules.ActionAskReadRule:
		return "guard.applied.read"
	}
	return ""
}

// guardOffer is what RosmarOps offers for finding f in this home folder
// (guard.OfferFor): the same test the findings window and `rosmarops fix`
// use. It only reads.
func (c htmlCtx) guardOffer(f rules.Finding) (guard.Offer, bool) {
	if c.home == "" {
		return guard.Offer{}, false
	}
	o, err := guard.OfferFor(f, c.home, os.Getenv)
	return o, err == nil
}

// FixURL is the link the «Fix it» button opens: rosmarops://fix/ and the
// finding's id, the one form the program reads back (guard.ParseLink). It
// answers false for anything that is not a finding id, so the link never
// carries anything else and needs no escaping.
func FixURL(findingID string) (string, bool) {
	if !guard.IsFindingID(findingID) {
		return "", false
	}
	return guard.LinkScheme + "://fix/" + findingID, true
}

// guardFixable reports whether «Fix it» makes finding f go away with one
// click: Guard has a change for it in this home folder, not yet made, that
// removes the finding. A change that only lowers the exposure, or one that
// is already in the file, does not count.
func (c htmlCtx) guardFixable(f rules.Finding) bool {
	o, ok := c.guardOffer(f)
	return ok && o.Kind == guard.OfferFix
}

// shellWhyRules are the findings about a file an agent can change. When one
// rests on console commands the agent may run without asking, the finding
// says so and where those permissions are: asking before the agent's own
// file tools edit the file does not close that way.
var shellWhyRules = map[string]bool{
	rules.RuleForeignAgentConfigWritable:       true,
	rules.RuleForeignAgentInstructionsWritable: true,
	rules.RuleOwnInstructionsWritable:          true,
	rules.RuleOwnConfigWritable:                true,
}

// shellWhyMaxFiles is how many settings files the line names.
const shellWhyMaxFiles = 3

// shellWhyFiles are the settings files the console permissions a finding
// rests on come from: the files of the finding's edges that carry
// shell_write_unchecked or code_launcher_rule, as the person reads them
// (~ for the home folder), in order. Never a rule's text: only where it is.
// Empty without the review's graph, or when no such edge comes from a file.
func (c htmlCtx) shellWhyFiles(f rules.Finding) []string {
	if !shellWhyRules[f.Rule] || len(c.v.shellSources) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var files []string
	for _, id := range f.Evidence.Edges {
		file := c.v.shellSources[id]
		if file == "" {
			continue
		}
		file = userPath(file, c.home, "~")
		if file != "" && !seen[file] {
			seen[file] = true
			files = append(files, file)
		}
	}
	sort.Strings(files)
	return files
}

// shellSourcesOf are, by edge id, the settings files of the graph's edges
// that carry shell_write_unchecked or code_launcher_rule and come from a
// file (not from the knowledge base): the file alone, without the place of
// the rule inside it.
func shellSourcesOf(g *graph.Graph) map[string]string {
	if g == nil {
		return nil
	}
	out := map[string]string{}
	for _, e := range g.Edges {
		if e.Source == "" || strings.HasPrefix(e.Source, "kb:") {
			continue
		}
		shell := false
		for _, a := range e.Assumptions {
			shell = shell || a == graph.AssumeShellWriteUnchecked || a == graph.AssumeCodeLauncherRule
		}
		if !shell {
			continue
		}
		file := e.Source
		if i := strings.Index(file, "#"); i >= 0 {
			file = file[:i]
		}
		out[e.ID] = file
	}
	return out
}

// whyShellText is the line that says a finding still stands because of
// console commands the agent may run without asking, and in which settings
// files those permissions are (finding.why.shell); "" when it does not
// apply. It names at most shellWhyMaxFiles files and says how many more
// there are.
func (c htmlCtx) whyShellText(f rules.Finding) string {
	files := c.shellWhyFiles(f)
	if len(files) == 0 {
		return ""
	}
	names := listNames(c.cat, files)
	if more := len(files) - shellWhyMaxFiles; more > 0 {
		names = c.cat.Text("finding.why.shell.more", map[string]string{"files": listNames(c.cat, files[:shellWhyMaxFiles]), "n": strconv.Itoa(more)})
	}
	return c.cat.Text("finding.why.shell", map[string]string{"agent": untrusted.PlainText(f.Params.Agent), "files": names})
}

// howOnlyActions are the actions with nothing to paste (BV-229 §2): their
// change is told in words, by the action's .how text, never as a copy button
// or a «by hand» block with an empty content.
var howOnlyActions = map[string]bool{
	rules.ActionHermesIsolatedBackend: true,
	rules.ActionCodexWorkspaceSandbox: true,
	rules.ActionCodexUntrustedProject: true,
}

// howOnly reports whether action a has nothing to paste.
func howOnly(a rules.Action) bool { return howOnlyActions[a.Code] }

// howKey is the .how text of action code: the report's own when there is
// one (html.action.<code>.how), else the one the Markdown report shows
// (action.<code>.how).
func howKey(cat catalog.Catalog, code string) string {
	if k := "html.action." + code + ".how"; cat.Has(k) {
		return k
	}
	return "action." + code + ".how"
}

// oneOf is key's form for exactly one (key + ".one") when the text's {count}
// is 1 and the catalog has it (BV-232 §6), else key.
func oneOf(cat catalog.Catalog, key string, p map[string]string) string {
	if p["count"] == "1" && cat.Has(key+".one") {
		return key + ".one"
	}
	return key
}

// limitReachedKey is html.limit.reached's form (BV-232 §6): your one project,
// one of several, or several of several.
func limitReachedKey(left, projects int) string {
	switch {
	case projects == 1:
		return "html.limit.reached.one_project"
	case left == 1:
		return "html.limit.reached.one_left"
	}
	return "html.limit.reached"
}

// manualOpen is html.fix.manual.open with the path in code.
func (c htmlCtx) manualOpen(p map[string]string) string {
	return c.withHTML(c.v.osKey("html.fix.manual.open"), p, "file", "<code>"+html.EscapeString(p["file"])+"</code>")
}

func copyParams(p map[string]string) map[string]string {
	q := make(map[string]string, len(p))
	for k, v := range p {
		q[k] = v
	}
	return q
}

// agentScore is the score of a finding's agent, resolved by the one rule the
// report and the space view share (agentOfFinding): a machine finding is in
// every agent's score and resolves to the step 1 (lowest-scored) agent.
func (c htmlCtx) agentScore(f rules.Finding) (*index.AgentIndex, bool) {
	return agentOfFinding(c.v, f)
}

// params are the HTML texts' params of a finding: agent, target_agent,
// count, repos, cred_name and family.
func (c htmlCtx) params(f rules.Finding) map[string]string {
	p := findingParams(f)
	p["repos"] = strconv.Itoa(c.v.repos)
	p["cred_name"] = c.cat.Text("html.cred."+c.credKey(f)+".name", nil)
	p["family"] = familyName(f)
	p["projects"] = listNames(c.cat, c.projects(f))
	p["date"] = declaredDay(&c.cat, f.Params.DeclaredOn) // BV-248
	if IsHomeFolderRule(f.Rule) {
		p["folder"] = folderLabel(c.cat, f.Params.Scope)
	}
	return p
}

// projects are the folder names of the repositories the finding's
// locations are in, sorted, each once (v3 §15.2); a location outside every
// repository gives its folder's name.
func (c htmlCtx) projects(f rules.Finding) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range f.Evidence.Locations {
		files := graph.CredentialFiles(graph.Node{Locations: []string{l}})
		if len(files) != 1 {
			continue
		}
		file, best := strings.ReplaceAll(files[0], `\`, "/"), ""
		for _, r := range c.v.repoRoots {
			if graph.Within(r, files[0]) && len(r) > len(best) {
				best = r
			}
		}
		dir := best
		if dir == "" {
			if i := strings.LastIndex(file, "/"); i > 0 {
				dir = file[:i]
			}
		}
		name := path.Base(strings.ReplaceAll(dir, `\`, "/"))
		name = untrusted.PlainText(name) // B7: a folder name read from disk
		if name != "" && name != "." && name != "/" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// familyName is the name of the family of the finding's first member, or
// the folder of its first location (§5, html.after.radius).
func familyName(f rules.Finding) string { return untrusted.PlainText(familyFolder(f)) }

// familyFolder is familyName as read, before PlainText.
func familyFolder(f rules.Finding) string {
	if len(f.Group.Members) > 0 && f.Group.Members[0].Family != "" {
		return filepath.Base(filepath.FromSlash(strings.ReplaceAll(f.Group.Members[0].Family, `\`, "/")))
	}
	for _, l := range f.Evidence.Locations {
		files := graph.CredentialFiles(graph.Node{Locations: []string{l}})
		if len(files) == 1 {
			dir := strings.ReplaceAll(files[0], `\`, "/")
			if i := strings.LastIndex(dir, "/"); i > 0 {
				dir = dir[:i]
			}
			if i := strings.LastIndex(dir, "/"); i >= 0 {
				return dir[i+1:]
			}
			return dir
		}
	}
	return ""
}

// modelAPIs are the services whose impact is html.cred.model_api.impact.
var modelAPIs = map[string]bool{"openai": true, "openrouter": true, "anthropic": true, "google": true, "aws_bedrock": true}

// credKey resolves <k> of html.cred.<k> (§4): db for a db_credential;
// <service>.<scope> when the key exists; <service> when it exists (model
// APIs have a name, and the model_api impact); else generic.
func (c htmlCtx) credKey(f rules.Finding) string {
	svc, scope := f.Params.Service, f.Params.Scope
	switch {
	case f.CredType() == graph.CredentialDBCredential:
		return "db"
	case f.CredType() == graph.CredentialPrivateKey:
		return "private_key"
	// A Stripe webhook secret signs events, it does not move money:
	// the Stripe key's texts would say it does, so it reads as a secret.
	case f.CredType() == graph.CredentialWebhookSecret && svc == "stripe":
		return "generic"
	case scope != "" && c.cat.Has("html.cred."+svc+"."+scope+".name"):
		return svc + "." + scope
	case c.cat.Has("html.cred." + svc + ".name"):
		return svc
	}
	return "generic"
}

// title is the finding's title (§4), escaped.
func (c htmlCtx) title(f rules.Finding) string { return html.EscapeString(c.titleText(f)) }

// n8nSteps is the «what to do» of an n8n finding (BV-175) as an HTML list: two
// steps for n8n_mcp_bridge, one for n8n_key_with_data. Each step text is
// escaped by c.t.
func (c htmlCtx) n8nSteps(f rules.Finding) string {
	p := c.params(f)
	out := `<ul><li>` + c.t("finding."+f.Rule+".step1", p) + `</li>`
	if f.Rule == rules.RuleN8NMCPBridge {
		out += `<li>` + c.t("finding."+f.Rule+".step2", p) + `</li>`
	}
	return out + `</ul>`
}

// malParams are the catalog params of a package_known_malicious finding (BV-100).
func malParams(f rules.Finding) map[string]string { return findingParams(f) }

// computerUseKey is the catalog key of a computer_use_app_allowed finding
// (BV-193): red for a terminal/interpreter or default_app_access allow, yellow
// otherwise. Its title says which agent and sums up the list: every app when
// the list holds "*", the apps by name up to three, how many from four on.
func computerUseKey(f rules.Finding) string {
	key := "finding.computer_use_app_allowed.yellow"
	if f.Severity == rules.SeverityRed {
		key = "finding.computer_use_app_allowed.red"
		if slices.Contains(f.Evidence.Locations, computerUseAllApps) {
			return key + ".all"
		}
	}
	if len(f.Evidence.Locations) >= computerUseManyApps {
		return key + ".many"
	}
	return key
}

// computerUseKeys are the catalog codes of a desktop finding's title and
// «where» line.
var computerUseKeys = []string{
	"finding.computer_use_app_allowed.red", "finding.computer_use_app_allowed.red.all",
	"finding.computer_use_app_allowed.red.many", "finding.computer_use_app_allowed.yellow",
	"finding.computer_use_app_allowed.yellow.many", "html.where", "html.where.all_apps",
}

// computerUseManyApps is from how many apps a desktop finding's title says
// how many instead of naming them; the «where» line still names them all.
const computerUseManyApps = 4

// computerUseParams fills {agent}, {n} and {app}/{apps} from the finding's
// app list (its Evidence.Locations), joined; config-derived, sanitized when
// rendered.
func computerUseParams(f rules.Finding) map[string]string {
	apps := strings.Join(f.Evidence.Locations, ", ")
	return map[string]string{"agent": f.Params.Agent, "app": apps, "apps": apps, "n": strconv.Itoa(len(f.Evidence.Locations))}
}

// computerUseWhere is a desktop finding's «where» line: every app, by name,
// with no «and n more», and "*" said as all apps (the technical details keep
// the raw "*").
func (c htmlCtx) computerUseWhere(f rules.Finding) string {
	var parts []string
	for _, a := range f.Evidence.Locations {
		if a == computerUseAllApps {
			parts = append(parts, c.t("html.where.all_apps", nil))
			continue
		}
		parts = append(parts, `<code>`+html.EscapeString(untrusted.PlainText(a))+`</code>`)
	}
	return `<p class="where">` + c.t("html.where", nil) + ` ` + strings.Join(parts, ", ") + `</p>`
}

// titleText is the finding's title (§4).
func (c htmlCtx) titleText(f rules.Finding) string {
	if f.Rule == rules.RulePackageKnownMalicious {
		return c.cat.Text("finding.package_known_malicious.title", malParams(f))
	}
	if f.Rule == rules.RuleProjectHookRunsRepoScript { // BV-107
		return c.cat.Text(projectHookKey(f, "title"), c.params(f))
	}
	if f.Rule == rules.RuleMCPExternalAction { // BV-117/BV-121
		return c.cat.Text(mcpTitleKey(f), c.params(f))
	}
	if f.Rule == rules.RuleN8NMCPBridge || f.Rule == rules.RuleN8NKeyWithData { // BV-175
		return c.cat.Text("finding."+f.Rule+".title", c.params(f))
	}
	if f.Rule == rules.RuleComputerUseAppAllowed { // BV-193
		return c.cat.Text(computerUseKey(f), computerUseParams(f))
	}
	if f.Rule == rules.RuleActsWithoutYou { // BV-251
		return c.cat.Text("finding.acts_without_you.title", map[string]string{"agent": f.Params.Agent})
	}
	if isHeadlineTitleRule(f.Rule) { // BV-264, BV-268: one signed sentence
		return OrchestratorTitle(c.cat, f)
	}
	p := c.params(f)
	if f.Rule == rules.RuleCredReadAndSend || f.Rule == rules.RuleCredReadable {
		return c.cat.Text("html.f.cred.title", p)
	}
	if f.Rule == rules.RuleCredInGit {
		if c.gitHistoryOnly(f) { // BV-219: no repository tracks it today
			return c.cat.Text("html.f.cred_in_git.title.history", p)
		}
		return c.cat.Text("html.f.cred_in_git.title", p)
	}
	return c.cat.Text(execVariant(f, "html.f."+f.Rule+".title"), p)
}

// rowTitle is the title of the finding's row (v3 §12.2): with the agents
// of its credential and rule joined, escaped.
func (c htmlCtx) rowTitle(f rules.Finding) string {
	r := c.rows[f.ID]
	if r == nil || len(r.agents) < 2 {
		return c.title(f)
	}
	if isFolderRowRule(f.Rule) { // Its sentence in the plural, the agents joined
		p := sentenceParams(c.cat, f)
		p["agent"] = listNames(c.cat, r.agents)
		return html.EscapeString(c.cat.Text(multiKey(f.Rule), p))
	}
	p := c.params(f)
	p["agent"] = listNames(c.cat, r.agents)
	return html.EscapeString(c.cat.Text("html.f.cred.title.multi", p)) // v3 §14.1
}

// members are the findings of f's row, in the row's order (v3 §12.2).
func (c htmlCtx) members(f rules.Finding) []rules.Finding {
	r := c.rows[f.ID]
	if r == nil {
		return []rules.Finding{f}
	}
	byID := map[string]rules.Finding{}
	for _, x := range c.v.Findings {
		byID[x.ID] = x
	}
	out := make([]rules.Finding, 0, len(r.ids))
	for _, id := range r.ids {
		out = append(out, byID[id])
	}
	return out
}

// multi reports a row of more than one agent (v3 §14.1).
func (c htmlCtx) multi(f rules.Finding) bool {
	r := c.rows[f.ID]
	return r != nil && len(r.agents) > 1
}

// configHelp is the «i» of config at the end of the impact of
// foreign_agent_config_writable (§4).
func (c htmlCtx) configHelp(f rules.Finding) string {
	if f.Rule == rules.RuleForeignAgentConfigWritable {
		return c.help("config")
	}
	return ""
}

// others is the pill after a credential finding's title with the other keys
// of the merged finding (M12, BV-43); empty when there are none.
func (c htmlCtx) others(f rules.Finding) string {
	n := f.OthersCount()
	if n == 0 || (f.Rule != rules.RuleCredReadAndSend && f.Rule != rules.RuleCredReadable) {
		return ""
	}
	return `<span class="tchip">` + html.EscapeString(c.cat.Plural("html.f.cred.others", n, map[string]string{"count": strconv.Itoa(n)})) + `</span>`
}

// whatItMeansHTML is a finding's «What it means» paragraph in the HTML
// report, escaped: its impact, else its meaning sentence, and for
// home_folder_trusted the personal-data apps inside the folder.
func (c htmlCtx) whatItMeansHTML(f rules.Finding) string {
	what := c.impact(f)
	if what == "" {
		what = html.EscapeString(c.meaningText(f))
	}
	if apps := homeAppsText(c.cat, f); apps != "" {
		what = withSentence(what, html.EscapeString(apps))
	}
	return what
}

// impact is the finding's impact (§4), escaped.
func (c htmlCtx) impact(f rules.Finding) string { return html.EscapeString(c.impactText(f)) }

// impactText is the finding's impact (§4).
func (c htmlCtx) impactText(f rules.Finding) string {
	out := c.impactBase(f)
	// A finding that rests on console commands the agent may run without
	// asking says so, and where those permissions are.
	if why := c.whyShellText(f); why != "" {
		if out != "" {
			out += " "
		}
		out += why
	}
	return out
}

// impactBase is impactText without the line that says why the finding still
// stands, for the window, which shows that line on its own.
func (c htmlCtx) impactBase(f rules.Finding) string {
	if f.Rule == rules.RulePackageKnownMalicious {
		return c.cat.Text("finding.package_known_malicious.why", malParams(f))
	}
	if f.Rule == rules.RuleProjectHookRunsRepoScript { // BV-107
		return c.cat.Text("finding.project_hook_runs_repo_script.impact", c.params(f))
	}
	if f.Rule == rules.RuleMCPExternalAction { // BV-117/BV-121/BV-124
		return mcpWhatItMeans(c.cat, f, c.params(f))
	}
	if f.Rule == rules.RuleN8NMCPBridge || f.Rule == rules.RuleN8NKeyWithData { // BV-175
		return c.cat.Text("finding."+f.Rule+".what", c.params(f))
	}
	if f.Rule == rules.RuleComputerUseAppAllowed || isHeadlineTitleRule(f.Rule) { // BV-193, BV-264: the one signed sentence is the title; no separate impact
		return ""
	}
	if f.Rule == rules.RuleActsWithoutYou { // BV-251: the detail line(s)
		return strings.Join(ActsDetail(c.cat, f), " ")
	}
	p := c.params(f)
	if f.Rule == rules.RuleCredInGit {
		if f.Params.HasRemote != nil && *f.Params.HasRemote {
			return c.cat.Text("html.f.cred_in_git.impact.remote", p)
		}
		return c.cat.Text("html.f.cred_in_git.impact.local", p)
	}
	if f.Rule != rules.RuleCredReadAndSend && f.Rule != rules.RuleCredReadable {
		return c.cat.Text(oneOf(c.cat, execVariant(f, "html.f."+f.Rule+".impact"), p), p)
	}
	k := c.credKey(f)
	key := "html.cred." + k + ".impact"
	if modelAPIs[f.Params.Service] && k == f.Params.Service {
		key = "html.cred.model_api.impact"
	}
	out := c.cat.Text(key, p)
	if f.Rule == rules.RuleCredReadable {
		if c.multi(f) { // v3 §14.1: the agents of the row
			pm := copyParams(p)
			pm["agent"] = listNames(c.cat, c.rows[f.ID].agents)
			out += " " + c.cat.Text("html.f.cred_readable.extra.multi", pm)
		} else {
			out += " " + c.cat.Text("html.f.cred_readable.extra", p)
		}
	}
	return out
}

// HTMLKeys are the catalog codes the HTML can emit (§9): html.*, band.*,
// the unknown.* of the technical details and the memory's codes.
func HTMLKeys() []string {
	keys := []string{
		"html.doc_title", "html.header", "html.header_sent", "html.status.green", "html.status.yellow", "html.status.red", "html.list.and",
		"html.index.of", "html.index.name", "html.index.perfect", "html.index.unavailable",
		"html.index.reason.coverage", "html.index.reason.not_applicable", "html.index.reason.agents_not_evaluated",
		"html.card.button", "html.card.counts", "html.card.counts.one", "html.card.method",
		"html.none",
		"html.meta.projects.one", "html.meta.projects.other", // BV-158: the step-1 projects/limit line
		"html.meta.projects.nolimit.one", "html.meta.projects.nolimit.other",
		"html.limit.one", "html.limit.other", "html.limit.reached",
		"html.knowledge.reviewed", "html.knowledge.old", // BV-148
		"html.today.reach",
		"html.group.red", "html.group.yellow", "html.chip.any_project", "html.gain",
		"html.where",
		// BV-249 §5: the environment's tag and sentences (sheet and Markdown)
		"env.tag", "env.container", "env.engine.unidentified", "env.container.mounts", "env.container.nomounts",
		"env.container.dockersock", "env.wsl", "env.vm", "env.wsb",
		"report.integrity.binary_store", "report.weekly.points_to_old_exe", // BV-222
		// CTO-38 §4.2: «Projects checked»
		"html.projects.title", "html.projects.summary", "html.projects.item", "cc.P2.old",
		"usage.state.on", "usage.state.off", "usage.state.undecided", "usage.state.dev_build",
		"html.projects.source.home", "html.projects.source.root", "html.projects.source.claude",
		"html.projects.source.workspace", "html.projects.source.previous", "html.projects.source.listed",
		"html.projects.new", "html.projects.gone", "html.projects.not_searched.title",
		"html.projects.not_searched.hidden", "html.projects.not_searched.system", "html.projects.not_searched.forced",
		"html.projects.not_searched.links", "html.projects.not_searched.other_fs", "html.projects.not_searched.network",
		"html.projects.not_searched.cloud", "html.projects.not_searched.unreadable", "html.projects.not_searched.depth",
		"html.projects.not_searched.user_skip", "html.projects.not_searched.over_max", "html.projects.not_searched.incomplete",
		"html.projects.not_searched.hidden.one",
		"html.projects.not_searched.system.one",
		"html.projects.not_searched.forced.one",
		"html.projects.not_searched.links.one",
		"html.projects.not_searched.other_fs.one",
		"html.projects.not_searched.network.one",
		"html.projects.not_searched.cloud.one",
		"html.projects.not_searched.unreadable.one",
		"html.projects.not_searched.depth.one",
		"html.projects.not_searched.user_skip.one",
		"html.projects.not_searched.over_max.one",
		"html.projects.not_searched.incomplete.one",
		"html.tech", "html.tech.where", "html.tech.more", "html.tech.confidence.high", "html.tech.confidence.medium",
		"html.unknown.body", "html.coverage.title", "html.coverage.body",
		"html.coverage.timeout", "html.coverage.timeout.one", "html.coverage.timeout.after",
		"html.f.cred.title", "html.f.cred_readable.extra", "html.cred.model_api.impact",
		"html.fix.title", "html.fix.step1", "html.fix.step2", "html.fix.step3", "html.fix.copy", "html.fix.copied",
		"html.fix.manual", "html.fix.manual.open", "html.fix.manual.open.macos", "html.fix.manual.open.other", "html.fix.manual.add", "html.fix.manual.create", "html.fix.manual.save",
		"html.fix.remove", "html.agent.prompt.merge", "html.agent.prompt.create",
		"html.after.full", "html.after.radius", "html.after.partial",
		"html.today.projection",
		"html.f.cred.others.one", "html.f.cred.others.other",
		// v2
		"html.legacy.pointer",
		"html.ai.copy", "html.ai.download",
		"ai.instruction", "ai.what", "ai.untrusted_data", "ai.today", "ai.findings", "ai.limits", "ai.limits.macos", "ai.limits.linux", "ai.more",
		"html.memory.first", "html.memory.lost", // B8
		"memory.counts", "memory.not_comparable", "memory.moved", "memory.no_longer_observed.line",
		"memory.reason." + memory.ReasonRulesChanged, "memory.reason." + memory.ReasonScopeChanged, "memory.reason." + memory.ReasonSaltChanged,
		"memory.reason." + memory.ReasonMemoryLost,
		"severity.red", "severity.yellow",
		"html.verdict.new", "html.verdict.still", "html.verdict.again", "html.verdict.not_checked",
	}
	keys = append(keys, r3Keys()...)
	keys = append(keys, mapKeys()...) // the report as a map
	keys = append(keys, MeaningKeys...)
	keys = append(keys, homeAppsKey)
	keys = append(keys, SourceKeys...)
	keys = append(keys, fleetKeys()...)
	// v3
	keys = append(keys, "html.step.1", "html.step.1.counts",
		"html.today.incomplete",
		"html.step.1.other", "html.unknown.body.cursor", "html.unknown.body.grok-build", "html.today.projection.agent")
	// v3 §9 (BV-50)
	keys = append(keys, "html.f.cred_in_git.title", "html.f.cred_in_git.impact.remote", "html.f.cred_in_git.impact.local",
		"html.f.cred_in_git.title.history", "html.f.cred_in_git.where.tracked", "html.f.cred_in_git.where.history", // BV-219
		"html.fix.rotate.step1", "html.fix.rotate.step2", "html.fix.rotate.step3", "html.fix.rotate.other", "html.fix.rotate.other.note", "html.agent.prompt.rotated", "html.fix.copy.generic", "html.fix.copy.rotated",
		"html.silenced.one", "html.silenced.other", "html.card.silenced", "html.card.silenced.one", "html.memory.new_agent",
		// BV-232 §6: the forms for one.
		"html.today.reach.one", "html.chip.any_project.one", "html.limit.reached.one_left", "html.limit.reached.one_project",
		"html.projects.summary.one_project_one_folder", "html.projects.summary.one_project", "html.projects.summary.one_folder",
		"html.projects.new.one", "html.projects.gone.one", "html.f.own_instructions_writable.impact.one",
		"html.signals.title", "html.signals.note")
	// v3 §12 (BV-54)
	keys = append(keys, "html.testdata.one", "html.testdata.other")
	keys = append(keys, CompanyHTMLKeys...) // «Your company» and the administrator's list
	// BV-94, B9: what the configuration hides (shown as a warning in step 1,
	// BV-158)
	keys = append(keys, "html.silenced.config.one", "html.silenced.config.other")
	// BV-55: the memory fold's label (v3 §6.2)
	keys = append(keys, "html.memory.more.one", "html.memory.more.other")
	// v3 §13 (BV-56)
	keys = append(keys, "html.index.scale", "html.step.1.coverage", "html.step.1.coverage.all", "html.step.1.coverage.none", "html.after.rotate", "html.memory.new_mcp")
	// BV-91 (D4): the new/changed MCP lines and the destination fragment.
	keys = append(keys, "html.memory.mcp_changed", "html.mcp.dest.remote", "html.mcp.dest.local")
	// v3 §14 (BV-57)
	keys = append(keys, "html.f.cred.title.multi", "html.f.cred_readable.extra.multi", "html.fix.title.agent", "html.gain.agent", "html.fix.manual.rotated")
	// v3 §17 (BV-68)
	keys = append(keys, moreKeys()...)
	// v3 §15 (BV-63)
	keys = append(keys, "html.gain.if_gone", "html.gain.agent.if_gone", "html.fix.none", "html.step.1.counts.multi",
		"html.headline.cred_in_git.one", "html.ov.data.ignore_env.also", "html.ov.cell.changes", "ai.no_secrets", "ai.counts.total", "ai.counts.total.one", "ai.same_as_today")
	// v3 §11 (BV-61)
	keys = append(keys, overviewKeys()...)
	// BV-121: the agents_overview services list (§11).
	keys = append(keys, "report.services_h", "report.services_none")
	// BV-119: the «Your space» section (AP-17 §2); BV-132: shown only with a
	// key, so report.space_no_kit is gone.
	keys = append(keys, "report.space_h2", "report.space_sent", "report.space_pending", "report.space_rejected", "report.space_button")
	// BV-210 §2: the problem-notebook report lines.
	keys = append(keys, "report.problems.unsent.one", "report.problems.unsent.other",
		"report.problems.sent.one", "report.problems.sent.other")
	// BV-158 part 3: the always-shown «Your space» copy (connected and not) and
	// the folded «More information» (not connected).
	keys = append(keys, "report.space_has", "report.space_keep", "report.space_keep.console", "report.space_open_link",
		"html.more.title", "html.more.agents", "html.more.analysis")
	// BV-226 §5, §4: RosmarOps inside Claude Code, and what it has installed.
	keys = append(keys, "html.agenthooks.title", "html.agenthooks.pitch", "html.agenthooks.statusline", "html.agenthooks.statusline_taken",
		"html.agenthooks.ask", "html.agenthooks.prompt", "html.agenthooks.copy",
		"html.installed.title", "html.installed.session", "html.installed.statusline")
	// BV-128b: the space-view's «fixed» change line (parameterless).
	keys = append(keys, "space.change_fixed")
	for _, c := range knowledge.AllMCPCategories {
		keys = append(keys, "category."+c)
	}
	for _, a := range []string{rules.MCPApprovalPerson, rules.MCPApprovalAnotherModel, rules.MCPApprovalNobody, rules.MCPApprovalDeny, "read_only"} {
		keys = append(keys, "approval."+a)
	}
	for _, sg := range SignalOrder {
		keys = append(keys, "html.signal."+sg)
	}
	for _, r := range rules.AllRules {
		if r == rules.RulePackageKnownMalicious || r == rules.RuleProjectHookRunsRepoScript || r == rules.RuleMCPExternalAction ||
			r == rules.RuleN8NMCPBridge || r == rules.RuleN8NKeyWithData || r == rules.RuleComputerUseAppAllowed ||
			r == rules.RuleActsWithoutYou {
			continue // renders with finding.* title, no html.headline key (BV-100, BV-107, BV-117, BV-175, BV-193)
		}
		keys = append(keys, "html.headline."+r)
	}
	for _, a := range rules.AllActions {
		keys = append(keys, "html.action."+a+".title")
	}
	// BV-264: a vulnerable version found in npm's cache has its own sentence.
	keys = append(keys, "html.headline.orchestrator_vulnerable_version.npm_cache")
	keys = append(keys, orchestratorFixKeys...)
	keys = append(keys, subagentUserFolderKey) // BV-268
	keys = append(keys, walletMultiKey, homeFolderMultiKey)
	keys = append(keys, FolderKeys...)
	// BV-111: the isolated-backend action also has a «how» line in the HTML.
	keys = append(keys, "html.action.hermes_isolated_backend.how")
	for _, g := range glossTerms {
		keys = append(keys, "html.gloss."+g+".q", "html.gloss."+g+".a")
	}
	for _, b := range index.AllBands {
		keys = append(keys, "band."+b)
	}
	for _, r := range []string{rules.RuleForeignAgentConfigWritable, rules.RuleForeignAgentInstructionsWritable, rules.RuleOwnConfigWritable, rules.RuleOwnInstructionsWritable} {
		keys = append(keys, "html.f."+r+".title", "html.f."+r+".impact")
	}
	// BV-103: the executable-resource variants of the two config-writable rules.
	keys = append(keys, "html.f.foreign_agent_config_writable.title.executable",
		"html.f.foreign_agent_config_writable.impact.executable",
		"html.f.own_config_writable.title.executable")
	for _, k := range []string{"db", "private_key", "generic", "supabase", "supabase.service_role", "supabase.secret", "github", "npm", "railway", "stripe", "aws", "slack"} {
		keys = append(keys, "html.cred."+k+".name", "html.cred."+k+".impact")
	}
	for _, k := range []string{"openai", "openrouter", "anthropic", "google", "aws_bedrock"} {
		keys = append(keys, "html.cred."+k+".name")
	}
	for _, a := range rules.AllAssumptions {
		if !sharedAssumption[a] {
			keys = append(keys, "unknown."+a)
		}
	}
	// BV-100: the threat-intel finding renders with its finding.* texts (not
	// html.f.*), plus the foot stamp.
	keys = append(keys, "finding.package_known_malicious.title", "finding.package_known_malicious.why",
		"finding.package_known_malicious.action", "report.intel_stamp")
	// BV-193: the Computer Use finding renders with its one signed sentence as
	// the title (red or yellow), no separate impact.
	keys = append(keys, computerUseKeys...)
	keys = append(keys, coverageReasonKeys()...)
	// BV-107: the project-hook finding also renders with its finding.* texts.
	keys = append(keys, "finding.project_hook_runs_repo_script.title", "finding.project_hook_runs_repo_script.title.large",
		"finding.project_hook_runs_repo_script.what", "finding.project_hook_runs_repo_script.what.large",
		"finding.project_hook_runs_repo_script.impact", "finding.project_hook_runs_repo_script.fix")
	// BV-175: the two n8n findings render with their finding.* texts (title,
	// what, and the steps). Translated, so not in LegacyHTMLKeys.
	keys = append(keys, "finding.n8n_mcp_bridge.title", "finding.n8n_mcp_bridge.what",
		"finding.n8n_mcp_bridge.step1", "finding.n8n_mcp_bridge.step2",
		"finding.n8n_key_with_data.title", "finding.n8n_key_with_data.what",
		"finding.n8n_key_with_data.step1")
	sort.Strings(keys)
	keys = append(keys, sheetKeys()...)  // BV-236
	keys = append(keys, guidedKeys()...) // BV-238
	return keys
}

// glossTerms are the terms of the help «i» (informe HTML v2, §4).
var glossTerms = []string{"agent", "score", "master", "auto", "env", "config", "settings"}

// LegacyHTMLKeys are the HTML keys allowed to fall back to English (v1 §9):
// none since the legacy section left the HTML (v2 §3, CTO-7 M5).
var LegacyHTMLKeys = map[string]bool{
	// BV-100: the threat-intel foot stamp; ES/CA fall back to English until the
	// owner supplies a translation. The package_known_malicious and
	// project_hook_runs_repo_script finding texts, which fell back here before,
	// are translated into Spanish since 0.11.0 (release note v0.11.0, part B),
	// so they are no longer allowed to fall back.
	"report.intel_stamp": true,
	// `rosmarops repo`: its help texts are signed in English only; the
	// other languages fall back to English until the owner supplies them.
	"cli.cmd.repo.short": true,
	"cli.flag.repo_out":  true,
	// BV-102: the macOS preview's texts; ES/CA fall back to English until
	// the owner supplies translations (decision 2026-10-29, point 5).
	"html.assume.scope.macos":    true,
	"ai.limits.macos":            true,
	"html.fix.manual.open.macos": true,
	"html.na.title":              true,
	"html.na.intro":              true,
	"html.na.scheduledtasks":     true,
	"html.na.avexclusions":       true,
	"html.na.shellprofile":       true,
	"html.na.python_cross":       true,
	"html.na.weekly":             true,
	"html.na.display_language":   true,
	// BV-111: the two Hermes Agent premises and the isolated-backend action;
	// ES/CA fall back to English until the owner supplies translations
	// (contract point 8).
	"unknown.aux_model_permits":                 true,
	"unknown.hermes_backend_unknown":            true,
	"html.action.hermes_isolated_backend.title": true,
	"html.action.hermes_isolated_backend.how":   true,
	// BV-118: the kit command's help; ES/CA fall back to English until the
	// owner supplies translations (point 5).
	"cli.cmd.kit.short":            true,
	"cli.cmd.kit.long":             true,
	"cli.cmd.kit.create.short":     true,
	"cli.cmd.kit.import.short":     true,
	"cli.cmd.kit.new_phrase.short": true,
	// BV-117/BV-121: the mcp_external_action finding's texts; ES/CA fall back
	// to English until the owner supplies translations (brief: the services[]
	// texts are translated, the finding texts are not).
	"finding.mcp_external_action.title.money":             true,
	"finding.mcp_external_action.title.money.asking":      true,
	"finding.mcp_external_action.title.infrastructure":    true,
	"finding.mcp_external_action.title.database":          true,
	"finding.mcp_external_action.title.messaging":         true,
	"finding.mcp_external_action.title.email_drafts":      true,
	"finding.mcp_external_action.title.code_repo":         true,
	"finding.mcp_external_action.title.cloud_docs":        true,
	"finding.mcp_external_action.title.calendar":          true,
	"finding.mcp_external_action.title.issue_tracker":     true,
	"finding.mcp_external_action.title.crm":               true,
	"finding.mcp_external_action.another_model":           true,
	"finding.mcp_external_action.action":                  true,
	"finding.mcp_external_action.vendor_note":             true,
	"finding.mcp_external_action.vendor.stripe":           true,
	"finding.mcp_external_action.vendor.shopify_checkout": true,
	"finding.mcp_external_action.vendor.hubspot":          true,
	"finding.mcp_external_action.vendor.supabase":         true,
}

// WriteHTMLPages writes the visual report to dir in every catalog language
// (decision 2026-10-27, primer uso con un solo .exe, U7; BV-183): the
// fixed-name report.<lang>.html for each language, and report.html in the
// run's language, the page that opens. The dated <base>.<lang>.html copies are
// no longer written, so the reports directory shows only the three pages. It
// returns report.html's path. All of them are in the reports directory.
func WriteHTMLPages(v V2, runLang, home string, loc *time.Location, dir string) (string, error) {
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, filepath.Base(name)))
		return err == nil
	}
	write := func(name string, page []byte) error {
		if err := os.WriteFile(filepath.Join(dir, name), page, 0o600); err != nil {
			return fmt.Errorf("write html report: %w", err)
		}
		return nil
	}
	var run []byte
	for _, l := range catalog.Langs() {
		cat, err := catalog.Load(l)
		if err != nil {
			return "", fmt.Errorf("html report: %w", err)
		}
		page := []byte(renderHTML(v, cat, home, loc, exists))
		if err := write(LangFileName(l), page); err != nil {
			return "", err
		}
		if l == runLang {
			run = page
		}
	}
	if run == nil {
		return "", fmt.Errorf("html report: no catalog for %q", runLang)
	}
	if err := write(HTMLFileName, run); err != nil {
		return "", err
	}
	return filepath.Join(dir, HTMLFileName), nil
}

// LangFileName is the fixed-name page of lang, report.<lang>.html.
func LangFileName(lang string) string { return "report." + lang + ".html" }

// ListNames joins names as the report does: ", " and html.list.and before
// the last.
func ListNames(cat catalog.Catalog, names []string) string { return listNames(cat, names) }
