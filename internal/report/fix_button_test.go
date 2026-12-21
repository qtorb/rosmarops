package report_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
)

// fixLinkRe matches the list view's «Fix it» links of a page: the finding id of
// each (the map's script, which builds its link from a variable, is not one).
var fixLinkRe = regexp.MustCompile(`<a class="fixbtn" href="rosmarops://fix/([^"'+]*)">`)

// «Fix it» in the list: under the fix box of a finding Guard fixes with one
// click, a plain link (it works without JavaScript) to rosmarops://fix/<id>,
// then the line that says what it does, then the command; a finding Guard
// cannot fix has no link.
func TestFixButtonInList(t *testing.T) {
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	f := guardFinding(t, v)
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		page := renderHTML(t, lang, v)
		want := `<p class="fixgo"><a class="fixbtn" href="rosmarops://fix/` + f.ID + `">` + htmlEscape(cat.Text("guard.fix.button", nil)) + `</a></p>` +
			`<p class="how">` + htmlEscape(cat.Text("guard.html.opens", nil)) + `</p>` +
			`<p class="how">` + htmlEscape(cat.Text("guard.html.console.button", map[string]string{"id": f.ID})) + `</p>`
		i := strings.Index(page, want)
		if i < 0 {
			t.Fatalf("%s: no «Fix it», line and command for %s in that order", lang, f.ID)
		}
		// «Fix it» comes first in its box: the instructions to copy and «by
		// hand» follow it, as the second choice.
		box := page[strings.LastIndex(page[:i], `<details class="fix"`):]
		box = box[:strings.Index(box, `<div class="after">`)]
		g := strings.Index(box, `<p class="fixgo">`)
		for _, m := range []string{"<ol>", `<button type="button" data-copied=`, `<details class="manual">`} {
			if j := strings.Index(box, m); j < 0 || j < g {
				t.Errorf("%s: %s is not below «Fix it» in the box of %s", lang, m, f.ID)
			}
		}
		if strings.Contains(page, htmlEscape(cat.Text("guard.html.console", map[string]string{"id": f.ID}))) {
			t.Errorf("%s: the command without a button shows beside «Fix it»", lang)
		}
		links := fixLinkRe.FindAllStringSubmatch(page, -1)
		if len(links) == 0 {
			t.Fatalf("%s: no «Fix it» link", lang)
		}
		for _, l := range links {
			if id, ok := guard.ParseLink("rosmarops://fix/" + l[1]); !ok || id != l[1] {
				t.Errorf("%s: the program does not read the link to %q", lang, l[1])
			}
			found := false
			for _, x := range v.Findings {
				if x.ID == l[1] {
					found = true
					if _, err := guard.PlanFor(x, "/h", os.Getenv); err != nil {
						t.Errorf("%s: «Fix it» on %s, which Guard cannot fix: %v", lang, x.ID, err)
					}
				}
			}
			if !found {
				t.Errorf("%s: «Fix it» on %q, not a finding of the report", lang, l[1])
			}
		}
	}
}

// Without a home folder Guard plans nothing, so the report shows no «Fix it»
// and no command.
func TestFixButtonNeedsAPlan(t *testing.T) {
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	cat, _ := catalog.Load("en")
	page := report.RenderHTML(v, cat, "", nil)
	if fixLinkRe.MatchString(page) {
		t.Error("«Fix it» with no home folder")
	}
}

// The map's level 3 shows the same link from its own data: the script has the
// two texts and builds the link only from a finding id of the report's form.
func TestFixButtonInMap(t *testing.T) {
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		page := renderHTML(t, lang, v)
		texts, _ := mapData(t, page)["text"].(map[string]any)
		for _, k := range []string{"guard.fix.button", "guard.html.opens"} {
			if texts[k] != cat.Text(k, nil) {
				t.Errorf("%s: the map's script lacks %s", lang, k)
			}
		}
		if !strings.Contains(page, `if(/^f_[0-9a-f]{16}$/.test(id))go='<p class="gfgo">'`) || !strings.Contains(page, `href="rosmarops://fix/'+id+'"`) {
			t.Errorf("%s: the map's level 3 has no «Fix it»", lang)
		}
	}
}

// The link carries a finding id and nothing else, in the one form the
// program reads back: guard.ParseLink gives the same id.
func TestFixURL(t *testing.T) {
	if u, ok := report.FixURL("f_0123456789abcdef"); !ok || u != "rosmarops://fix/f_0123456789abcdef" {
		t.Errorf("valid id: %q %v", u, ok)
	} else if id, ok := guard.ParseLink(u); !ok || id != "f_0123456789abcdef" {
		t.Errorf("the program reads %q back as %q %v", u, id, ok)
	}
	for _, id := range []string{"", "f_0123456789ABCDEF", "f_0123456789abcde", "f_0123456789abcdef0", "x_0123456789abcdef", `f_0123456789abcd"x`, "f_0123456789abc/..", "f_0123456789abcdef?x=1"} {
		if u, ok := report.FixURL(id); ok || u != "" {
			t.Errorf("%q: %q %v", id, u, ok)
		}
	}
}
