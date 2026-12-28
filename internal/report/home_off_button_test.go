package report_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
)

// TestEmptyHomeButton: an empty «My home» shows, in this order, its title,
// what it is, the button that opens the «Scan my network» window with the
// review's code, the same classes as «Fix it», what the button does, and
// the command for a console with its copy button. The old two lines are
// gone. Without a code there is no button and the command stays.
func TestEmptyHomeButton(t *testing.T) {
	v := homeRewriteV2(t)
	for _, lang := range []string{"en", "es"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		tx := func(k string) string { return htmlEscape(cat.Text(k, nil)) }
		page := renderHTML(t, lang, v)
		want := `<p><b>` + tx("home.off.title") + `</b></p><p>` + tx("home.off.body") + `</p>` +
			`<p class="fixgo"><a class="fixbtn" href="rosmarops://network/scan/` + goldenScanCode + `">` + tx("network.window.scan") + `</a></p>` +
			`<p class="how">` + tx("home.off.opens") + `</p><p class="how">` + tx("home.off.console") + `</p>` +
			`<div class="hcmd"><pre>rosmarops network scan</pre>`
		if !strings.Contains(page, want) {
			t.Errorf("%s: the empty home's list is not as signed", lang)
		}
		for _, k := range []string{"home.off.how", "home.off.then"} {
			if cat.Has(k) {
				t.Errorf("%s: %s is still in the catalog", lang, k)
			}
		}
		// The map's panel draws the same, from the model's link.
		if !strings.Contains(page, `"link":"rosmarops://network/scan/`+goldenScanCode+`"`) {
			t.Errorf("%s: the map's model lacks the button's link", lang)
		}
		noCode := v
		noCode.ScanCode = ""
		if p := renderHTML(t, lang, noCode); strings.Contains(p, "rosmarops://network/scan/") || !strings.Contains(p, `<p class="how">`+tx("home.off.console")+`</p><div class="hcmd"><pre>rosmarops network scan</pre>`) {
			t.Errorf("%s: without a code the page shows a button, or lost the command", lang)
		}
	}
}

// TestHomeLegendOnlyWithAScan: the home's legend is written only once there
// is a scan.
func TestHomeLegendOnlyWithAScan(t *testing.T) {
	v := homeRewriteV2(t)
	if strings.Contains(renderHTML(t, "en", v), `<p class="rmap-legend hlegend">`) {
		t.Error("an empty home has a legend")
	}
	v.Home = report.SampleHome()
	if strings.Count(renderHTML(t, "en", v), `<p class="rmap-legend hlegend">`) != 1 {
		t.Error("a home with a scan has no legend")
	}
}

// TestMethodologyInTheFold: the footer keeps only html.r3.footer; the
// methodology is the last paragraph of «How the score is worked out».
func TestMethodologyInTheFold(t *testing.T) {
	v := homeRewriteV2(t)
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		page := renderHTML(t, lang, v)
		foot := regexp.MustCompile(`<footer class="r3-foot">(.*?)</footer>`).FindStringSubmatch(page)
		if foot == nil || foot[1] != `<span>`+htmlEscape(cat.Text("html.r3.footer", nil))+`</span>` {
			t.Errorf("%s: footer %v", lang, foot)
		}
		how := regexp.MustCompile(`<div class="r3-folds"><details><summary>` + regexp.QuoteMeta(htmlEscape(cat.Text("html.r3.how", nil))) + `</summary><div class="r3-fold">(.*?)</div></details>`).FindStringSubmatch(page)
		method := `<p class="starnote">` + htmlEscape(cat.Text("html.r3.method", map[string]string{"method": "weighted_v1"})) + `</p>`
		if how == nil || !strings.HasSuffix(how[1], method) || strings.Count(page, method) != 1 {
			t.Errorf("%s: the methodology is not the fold's last paragraph", lang)
		}
	}
}
