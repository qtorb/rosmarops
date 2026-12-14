package report

import (
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
)

// The score image is something the person may post in public. It carries only
// the score, the class, the status, the version, the date and the web address:
// never anything read from the computer (no agent, server, project, machine or
// user name, no path, no finding). Every value below is a number, a fixed
// enum or a catalog text; nothing from the graph is drawn.

// ShareFileName is the score image of lang, next to the HTML pages.
func ShareFileName(lang string) string { return "rosmarops-score." + lang + ".svg" }

// shareStatusTone maps the report status to its text and fill colours (the
// report's light tokens: the image is posted where the dark mode of the
// person's browser does not apply).
var shareStatusTone = map[string]struct{ ink, fill, bg string }{
	"green":  {"#1A5532", "#2E8B57", "#E8F5EE"},
	"yellow": {"#6B4700", "#B07A00", "#FDF5DF"},
	"red":    {"#94200B", "#C2381C", "#FDECE7"},
}

// shareFont is the report's own font stack: no font is embedded or fetched.
const shareFont = `system-ui,-apple-system,&quot;Segoe UI&quot;,sans-serif`

// shareFacts are the only values the image shows.
type shareFacts struct {
	score   int
	class   string // "" without a class
	status  string // green, yellow or red
	version string
	date    string // the review's local date, YYYY-MM-DD
}

// shareFactsOf takes the image's values from the review: the score the
// report shows first, its class and the report status. ok is false when the
// review has no score: then there is nothing to share.
func shareFactsOf(v V2, loc *time.Location) (shareFacts, bool) {
	m := htmlCtx{v: v}.sheetScore()
	if m.Value == nil {
		return shareFacts{}, false
	}
	if _, known := shareStatusTone[v.Status]; !known {
		return shareFacts{}, false
	}
	if loc == nil {
		loc = time.Local
	}
	at, err := time.Parse(time.RFC3339, v.GeneratedAt)
	if err != nil {
		return shareFacts{}, false
	}
	f := shareFacts{score: *m.Value, status: v.Status, version: v.engineVersion, date: at.In(loc).Format("2006-01-02")}
	if m.Letter != nil && m.Letter.Class != nil {
		f.class = *m.Letter.Class
	}
	return f, true
}

// renderShareSVG draws the score image, 1200×630 (the size social networks
// show in full), in the catalog's language.
func renderShareSVG(f shareFacts, cat catalog.Catalog) string {
	tone := shareStatusTone[f.status]
	t := func(key string, p map[string]string) string { return html.EscapeString(cat.Text(key, p)) }
	status := t("share.image.status."+f.status, nil)
	score := strconv.Itoa(f.score)
	alt := "share.image.alt"
	p := map[string]string{"score": score, "class": f.class, "status": cat.Text("share.image.status."+f.status, nil)}
	if f.class == "" {
		alt = "share.image.alt.no_class"
	}
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630" viewBox="0 0 1200 630" role="img" aria-labelledby="t">`)
	fmt.Fprintf(&b, `<title id="t">%s</title>`, t(alt, p))
	fmt.Fprintf(&b, `<g font-family="%s">`, shareFont)
	b.WriteString(`<rect width="1200" height="630" fill="#F6F5F2"/>`)
	b.WriteString(`<rect x="48" y="48" width="1104" height="534" rx="24" fill="#FFFFFF" stroke="#D9D5CC" stroke-width="2"/>`)
	fmt.Fprintf(&b, `<rect x="48" y="48" width="16" height="534" rx="8" fill="%s"/>`, tone.fill)
	fmt.Fprintf(&b, `<text x="112" y="140" font-size="40" font-weight="600" fill="#1B1A18">%s</text>`, t("share.image.title", nil))
	fmt.Fprintf(&b, `<text x="112" y="350" fill="%s"><tspan font-size="200" font-weight="700">%s</tspan><tspan font-size="64" font-weight="600" dx="12">/100</tspan></text>`, tone.ink, score)
	y := 430
	if f.class != "" {
		fmt.Fprintf(&b, `<text x="112" y="%d" font-size="44" font-weight="600" fill="#1B1A18">%s</text>`, y, t("share.image.class", map[string]string{"class": f.class}))
	}
	// The status as a pill: its colour and its word, so it reads without colour.
	fmt.Fprintf(&b, `<rect x="760" y="250" width="320" height="84" rx="42" fill="%s"/>`, tone.bg)
	fmt.Fprintf(&b, `<circle cx="808" cy="292" r="16" fill="%s"/>`, tone.fill)
	fmt.Fprintf(&b, `<text x="840" y="306" font-size="38" font-weight="600" fill="%s">%s</text>`, tone.ink, status)
	fmt.Fprintf(&b, `<text x="112" y="530" font-size="30" fill="#4D4A45">%s</text>`, t("share.image.meta", map[string]string{"version": f.version, "date": f.date}))
	b.WriteString(`<text x="1088" y="530" font-size="34" font-weight="700" fill="#1B1A18" text-anchor="end">rosmarops.com</text>`)
	b.WriteString(`</g></svg>` + "\n")
	return b.String()
}

// WriteShareImages writes the score image in every language to dir, the
// reports folder, and reports whether it did. A review without a score
// removes the images of an earlier review, so the report never links an old
// score.
func WriteShareImages(v V2, loc *time.Location, dir string) (bool, error) {
	f, ok := shareFactsOf(v, loc)
	for _, l := range catalog.Langs() {
		path := filepath.Join(dir, ShareFileName(l))
		if !ok {
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false, fmt.Errorf("remove score image: %w", err)
			}
			continue
		}
		cat, err := catalog.Load(l)
		if err != nil {
			return false, fmt.Errorf("score image: %w", err)
		}
		if err := os.WriteFile(path, []byte(renderShareSVG(f, cat)), 0o600); err != nil {
			return false, fmt.Errorf("write score image: %w", err)
		}
	}
	return ok, nil
}
