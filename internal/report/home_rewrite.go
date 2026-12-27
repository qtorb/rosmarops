package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
)

// After a network scan the program draws «My home» in the report without a
// new review: it writes again, in the pages the last review wrote, only the
// parts that are «My home», and every other byte of them stays as the review
// wrote it. A page cannot be rendered again from the saved review, which
// does not keep everything the page shows (the space, the problem list, the
// company, the program's version…), so the page itself is the source.

// ErrNoHomeReport says there is no page of a review in which to draw «My
// home»: no report.html, or a page without the marks of «My home» (written
// by an older version). Nothing is written.
var ErrNoHomeReport = errors.New("no report to draw the home in")

// mapDataStart and mapDataEnd delimit the map's model in a page.
const (
	mapDataStart = `<script type="application/json" id="map-data">`
	mapDataEnd   = `</script>`
)

// RewriteHome draws home in «My home» of the pages of the last review in
// the reports directory dir: report.html and report.<lang>.html for every
// language whose page is there. Each page opens on «My home» when its
// address has no fragment. It writes only those pages, in dir, and only when
// every one of them can be rewritten; it returns report.html's path. loc is
// the time zone of the dates, as for the review (time.Local).
func RewriteHome(dir string, home *Home, loc *time.Location) (string, error) {
	names := []string{HTMLFileName}
	for _, l := range catalog.Langs() {
		names = append(names, LangFileName(l))
	}
	pages := map[string][]byte{}
	for _, name := range names {
		page, err := os.ReadFile(filepath.Join(dir, name))
		switch {
		case errors.Is(err, os.ErrNotExist) && name != HTMLFileName:
			continue
		case errors.Is(err, os.ErrNotExist):
			return "", ErrNoHomeReport
		case err != nil:
			return "", fmt.Errorf("read html report: %w", err)
		}
		out, err := rewriteHomePage(page, home, loc, true)
		if err != nil {
			return "", err
		}
		pages[name] = out
	}
	for _, name := range names {
		page, ok := pages[name]
		if !ok {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), page, 0o600); err != nil {
			return "", fmt.Errorf("write html report: %w", err)
		}
	}
	return filepath.Join(dir, HTMLFileName), nil
}

// rewriteHomePage is page with «My home» drawn from home: the home list, the
// home's legend and the home's part of the map's model, in the page's own
// language. With openHome the map opens on «My home». A page without the
// marks, or whose model cannot be read, is ErrNoHomeReport.
func rewriteHomePage(page []byte, home *Home, loc *time.Location, openHome bool) ([]byte, error) {
	lang, ok := pageLang(page)
	if !ok {
		return nil, ErrNoHomeReport
	}
	cat, err := catalog.Load(lang)
	if err != nil {
		return nil, ErrNoHomeReport
	}
	if loc == nil {
		loc = time.Local
	}
	i := bytes.Index(page, []byte(mapDataStart))
	if i < 0 || bytes.Count(page, []byte(mapDataStart)) != 1 {
		return nil, ErrNoHomeReport
	}
	from := i + len(mapDataStart)
	n := bytes.Index(page[from:], []byte(mapDataEnd))
	if n < 0 {
		return nil, ErrNoHomeReport
	}
	var m mapModel
	if err := json.Unmarshal(page[from:from+n], &m); err != nil {
		return nil, ErrNoHomeReport
	}
	// The review's code, which an empty home's button carries, stays.
	var code string
	if m.Home != nil {
		code, _ = guard.ParseNetworkScanLink(m.Home.Link)
	}
	var sb strings.Builder
	c := htmlCtx{v: V2{Home: home, ScanCode: code}, cat: cat, sb: &sb, local: time.Now().In(loc)}
	m.replaceHome(c.buildHome(), func(n int) string { return cat.Text("home.more", map[string]string{"n": strconv.Itoa(n)}) })
	if openHome {
		m.View = mapViewHome
	}
	data, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("map model: %w", err)
	}
	out := make([]byte, 0, len(page)+len(data))
	out = append(out, page[:from]...)
	out = append(out, data...)
	out = append(out, page[from+n:]...)

	c.renderHomeList()
	out, ok = replaceBetween(out, homeListStart, homeListEnd, sb.String())
	if !ok {
		return nil, ErrNoHomeReport
	}
	if out, ok = replaceBetween(out, homeLegendStart, homeLegendEnd, c.homeLegend()); !ok {
		return nil, ErrNoHomeReport
	}
	return out, nil
}

// replaceHome puts home in the model in place of the home it had: the
// home's devices, what is drawn for each, what each choice of the home
// lights and where the home goes at every width. The home has no line to
// the computer's elements, so nothing of the computer's view changes.
func (m *mapModel) replaceHome(home *mapHomeView, more func(n int) string) {
	old := map[string]bool{}
	if m.Home != nil {
		for i := range m.Home.Types {
			g := &m.Home.Types[i]
			for _, d := range g.Items {
				old["n:"+d.ID] = true
				delete(m.Vis, d.ID)
			}
			if g.More != nil {
				old["n:"+g.More.ID] = true
				delete(m.Vis, g.More.ID)
			}
		}
		for id := range m.Home.Findings {
			old["f:"+id] = true
		}
	}
	for k := range old {
		delete(m.Lit, k)
	}
	h := mapModel{Home: home}
	h.foldHome(more)
	all, vis := h.nodes()
	lit := h.litSets(all, vis, nil)
	m.Home = h.Home
	if m.Vis == nil {
		m.Vis = map[string]string{}
	}
	for k, v := range vis {
		m.Vis[k] = v
	}
	if m.Lit == nil {
		m.Lit = map[string]mapLit{}
	}
	for k, v := range lit {
		m.Lit[k] = v
	}
	for i, w := range mapPageWidths {
		if i < len(m.Layouts) {
			m.Layouts[i].Home = h.homeLayout(w)
		}
	}
}

// replaceBetween replaces what is between start and end, the marks
// included, with with: false unless each mark is in page exactly once, start
// first.
func replaceBetween(page []byte, start, end, with string) ([]byte, bool) {
	if bytes.Count(page, []byte(start)) != 1 || bytes.Count(page, []byte(end)) != 1 {
		return nil, false
	}
	i := bytes.Index(page, []byte(start))
	j := bytes.Index(page, []byte(end))
	if j < i {
		return nil, false
	}
	out := make([]byte, 0, len(page)+len(with))
	out = append(out, page[:i]...)
	out = append(out, with...)
	return append(out, page[j+len(end):]...), true
}

// pageLang is the language of a page, from its <html lang>.
func pageLang(page []byte) (string, bool) {
	const tag = `<!DOCTYPE html><html lang="`
	if !bytes.HasPrefix(page, []byte(tag)) {
		return "", false
	}
	rest := page[len(tag):]
	i := bytes.IndexByte(rest, '"')
	if i <= 0 || i > 8 {
		return "", false
	}
	return string(rest[:i]), true
}
