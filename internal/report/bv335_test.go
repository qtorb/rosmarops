package report_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/report"
)

// problemSections are the detail's problems: number and HTML inside.
var problemSections = regexp.MustCompile(`(?s)<section class="r3-p" id="p-(\d+)">(.*?)</section></details>`)

// Inside a problem only the first «How to fix it» is open: in the noise
// report, a problem with several boxes (one per agent) opens the first only.
func TestFoldedDetailFirstFixOpen(t *testing.T) {
	v := noiseReport(t)
	for _, lang := range []string{"en", "es"} {
		page := renderHTML(t, lang, v)
		many := false
		for _, sec := range problemSections.FindAllStringSubmatch(page, -1) {
			boxes := strings.Split(sec[2], `<details class="fix"`)[1:]
			if len(boxes) >= 3 {
				many = true
			}
			for i, b := range boxes {
				if open := strings.HasPrefix(b, ` open>`); open != (i == 0) {
					t.Errorf("%s: problem %s, box %d open %v", lang, sec[1], i+1, open)
				}
			}
		}
		if !many {
			t.Fatalf("%s: no problem with three «How to fix it» or more", lang)
		}
	}
}

// Every link to a problem («See the steps ›» in the table and in «Start
// here», «See the warning ›», the other problems' row) leads to a problem
// that is in the page.
func TestFoldedDetailLinksExist(t *testing.T) {
	g := v2Graph(t)
	pages := map[string]report.V2{"noise": noiseReport(t), "one agent": buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))}
	for name, v := range pages {
		for _, lang := range []string{"en", "es"} {
			page := renderHTML(t, lang, v)
			links := regexp.MustCompile(`href="#(p-\d+)"`).FindAllStringSubmatch(page, -1)
			if len(links) == 0 {
				t.Fatalf("%s %s: no link to a problem", name, lang)
			}
			for _, l := range links {
				if !strings.Contains(page, `<section class="r3-p" id="`+l[1]+`">`) {
					t.Errorf("%s %s: #%s leads nowhere", name, lang, l[1])
				}
			}
		}
	}
}

// Folded is not removed: without JavaScript each problem's steps are still
// in the page, inside its <details>, with nothing hidden by a style or an
// attribute.
func TestFoldedDetailWithoutJS(t *testing.T) {
	g := v2Graph(t)
	one := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	for name, v := range map[string]report.V2{"noise": noiseReport(t), "one agent": one} {
		for _, lang := range []string{"en", "es"} {
			page := renderHTML(t, lang, v)
			secs := problemSections.FindAllStringSubmatch(page, -1)
			if len(secs) == 0 {
				t.Fatalf("%s %s: no problem in the detail", name, lang)
			}
			for _, sec := range secs {
				// Hidden before this change and not by the fold: the answer of
				// a help «i» and the text a copy button copies.
				for _, m := range regexp.MustCompile(`<[^>]*\shidden\b[^>]*>`).FindAllString(sec[2], -1) {
					if !strings.HasPrefix(m, `<span class="gl" id="`) && m != `<pre hidden>` {
						t.Errorf("%s %s: %q in problem %s is hidden", name, lang, m, sec[1])
					}
				}
				if !strings.Contains(sec[2], `<div class="rb`) {
					t.Errorf("%s %s: problem %s has no finding inside", name, lang, sec[1])
				}
			}
			for _, bad := range []string{`r3-fold{display:none`, `r3-p{display:none`, `fix{display:none`, `.js details`} {
				if strings.Contains(page, bad) {
					t.Errorf("%s %s: a style hides the folded detail: %s", name, lang, bad)
				}
			}
			if n, m := strings.Count(page, `<details class="fix"`), strings.Count(page, `<summary class="fix-t">`); n == 0 || n != m {
				t.Errorf("%s %s: %d «How to fix it» boxes, %d with their title", name, lang, n, m)
			}
		}
	}
	// The one-agent page: each finding's row is in its problem.
	for _, lang := range []string{"en", "es"} {
		page := renderHTML(t, lang, one)
		for _, f := range one.Findings {
			if !strings.Contains(page, `<div class="rb" id="`+f.ID+`">`) && !strings.Contains(page, `<div class="rb rb-sole" id="`+f.ID+`">`) {
				t.Errorf("%s: finding %s is not in the page", lang, f.ID)
			}
		}
	}
}
