package report_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/homestore"
	"github.com/qtorb/rosmarops/internal/report"
)

// TestHomeUnfinishedLine: a scan the person stopped, or one that reached
// its limit, says so in both views, just before the methods it could not
// use, with their classes: in the list a home-sub paragraph, in the map's
// data the text's key, which the script draws as a sum paragraph. A scan
// that finished says nothing.
func TestHomeUnfinishedLine(t *testing.T) {
	for why, key := range map[string]string{
		homestore.UnfinishedStopped: "home.unfinished.stopped",
		homestore.UnfinishedLimit:   "home.unfinished.limit",
		"":                          "",
	} {
		for _, lang := range []string{"en", "es"} {
			cat, err := catalog.Load(lang)
			if err != nil {
				t.Fatal(err)
			}
			v := homeRewriteV2(t)
			v.Home = report.SampleHome()
			v.Home.Unfinished = why
			v.Home.NotRead = []string{"mdns"}
			page := renderHTML(t, lang, v)
			notRead := `<p class="home-sub">` + htmlEscape(cat.Text("home.not_read", map[string]string{"method": "mDNS"})) + `</p>`
			if !strings.Contains(page, notRead) {
				t.Fatalf("%s %q: no not_read line to compare with", lang, why)
			}
			for _, k := range []string{"home.unfinished.stopped", "home.unfinished.limit"} {
				line := `<p class="home-sub">` + htmlEscape(cat.Text(k, nil)) + `</p>`
				if got, want := strings.Contains(page, line+notRead), k == key; got != want {
					t.Errorf("%s %q: list has %s just before not_read: %v, want %v", lang, why, k, got, want)
				}
				if got, want := strings.Contains(page, `"unfinished":"`+k+`"`), k == key; got != want {
					t.Errorf("%s %q: map data has %s: %v, want %v", lang, why, k, got, want)
				}
			}
		}
	}
	// The script draws the key as a sum paragraph, just before the methods
	// it could not use.
	js, err := os.ReadFile("map.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), `if(H.unfinished)h+='<p class="sum">'+esc(t(H.unfinished))+'</p>';`+"\n"+` (H.not_read||[]).forEach(`) {
		t.Error("map.js does not draw the unfinished line just before the not_read lines")
	}
}

// TestHomeScanAgain: with devices drawn, both views end with «Scan again»
// and the same block as an empty home: in the list an h3 after the last
// group of devices and before the home-sub paragraphs; in the map an h4
// after the device lists, drawn by the same function as the empty home's,
// with the same link.
func TestHomeScanAgain(t *testing.T) {
	for _, lang := range []string{"en", "es"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		tx := func(k string) string { return htmlEscape(cat.Text(k, nil)) }
		v := homeRewriteV2(t)
		empty := renderHTML(t, lang, v)
		block := `<p class="fixgo"><a class="fixbtn" href="rosmarops://network/scan/` + goldenScanCode + `">` + tx("network.window.scan") + `</a></p>` +
			`<p class="how">` + tx("home.off.opens") + `</p><p class="how">` + tx("home.off.console") + `</p>` +
			`<div class="hcmd"><pre>rosmarops network scan</pre>`
		if !strings.Contains(empty, block) {
			t.Fatalf("%s: the empty home's block is not the one compared with", lang)
		}
		v.Home = report.SampleHome()
		page := renderHTML(t, lang, v)
		list := page[strings.Index(page, `id="home-list"`):]
		list = list[:strings.Index(list, `</section>`)]
		again := `<h3>` + tx("home.again") + `</h3>` + block
		i := strings.Index(list, again)
		if i < 0 {
			t.Fatalf("%s: the list has no «Scan again» block", lang)
		}
		if last := strings.LastIndex(list, `</ul>`); last > i {
			t.Errorf("%s: «Scan again» is before the last group of devices", lang)
		}
		if note := strings.LastIndex(list, `<p class="home-sub">`); note < i {
			t.Errorf("%s: «Scan again» is after the closing paragraphs", lang)
		}
		if !strings.Contains(page, `"link":"rosmarops://network/scan/`+goldenScanCode+`"`) {
			t.Errorf("%s: the map's data lost the link once there is a scan", lang)
		}
		noCode := v
		noCode.ScanCode = ""
		if p := renderHTML(t, lang, noCode); strings.Contains(p, "rosmarops://network/scan/") ||
			!strings.Contains(p, `<h3>`+tx("home.again")+`</h3><p class="how">`+tx("home.off.console")+`</p>`) {
			t.Errorf("%s: without a code, «Scan again» shows a button or lost the command", lang)
		}
	}
	js, err := os.ReadFile("map.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(js)
	for _, want := range []string{
		`+scanHow();return}`, // the empty home
		`h+='<h4>'+esc(t('home.again'))+'</h4>'+scanHow();` + "\n" + ` panel.innerHTML=h}`, // after the devices
	} {
		if !strings.Contains(s, want) {
			t.Errorf("map.js lacks %q", want)
		}
	}
	if !regexp.MustCompile(`function scanHow\(\)\{return\(H\.link\?'<p class="fixgo"><a class="fixbtn" href="'\+esc\(H\.link\)\+'">'`).MatchString(s) {
		t.Error("scanHow does not draw the button from H.link")
	}
}
