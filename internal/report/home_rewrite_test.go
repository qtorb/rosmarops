package report_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
)

// homeRewriteV2 is the golden page's review, with its code.
func homeRewriteV2(t *testing.T) report.V2 {
	t.Helper()
	g := v2Graph(t)
	v1 := report.Build("t", nil, nil, 0, 0, 0, 0, nil)
	v1.GeneratedAt = "2026-10-25T12:00:00Z"
	v := buildV2(t, &g, v1)
	v.OS = "windows"
	v.ScanCode = goldenScanCode
	return v
}

// TestHomeRewriteIsTheSamePage: drawing «My home» in a page the review
// wrote gives, byte for byte, the page the review would have written with
// that home; opening it on «My home» changes only the map's first view.
// Rewriting a page that already has a home replaces it the same way.
func TestHomeRewriteIsTheSamePage(t *testing.T) {
	v := homeRewriteV2(t)
	for _, lang := range []string{"en", "es"} {
		empty := renderHTML(t, lang, v)
		if !strings.Contains(empty, `id="map-data"`) {
			t.Fatalf("%s: the page has no map: the test would be vacuous", lang)
		}
		withHome := v
		withHome.Home = report.SampleHome()
		want := renderHTML(t, lang, withHome)
		if want == empty {
			t.Fatalf("%s: a home changes nothing: the test would be vacuous", lang)
		}
		got, err := report.RewriteHomePage([]byte(empty), report.SampleHome(), time.UTC, false)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			i := 0
			for i < len(got) && i < len(want) && got[i] == want[i] {
				i++
			}
			t.Fatalf("%s: differs at %d:\ngot  %.300s\nwant %.300s", lang, i, got[i:], want[i:])
		}
		opened, err := report.RewriteHomePage([]byte(empty), report.SampleHome(), time.UTC, true)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(want, `"view":"computer"`) != 1 || string(opened) != strings.Replace(want, `"view":"computer"`, `"view":"home"`, 1) {
			t.Errorf("%s: opening on «My home» changes more than the map's first view", lang)
		}
		again, err := report.RewriteHomePage([]byte(want), nil, time.UTC, false)
		if err != nil {
			t.Fatal(err)
		}
		if string(again) != empty {
			t.Errorf("%s: rewriting a page with a home does not replace it", lang)
		}
	}
}

// TestHomeRewriteNeedsTheMarks: a page without the marks of «My home» (an
// older version's) is not rewritten.
func TestHomeRewriteNeedsTheMarks(t *testing.T) {
	v := homeRewriteV2(t)
	page := strings.Replace(renderHTML(t, "en", v), "<!--rosmarops:home-list-->", "", 1)
	if _, err := report.RewriteHomePage([]byte(page), report.SampleHome(), time.UTC, true); !errors.Is(err, report.ErrNoHomeReport) {
		t.Errorf("a page without the marks: %v", err)
	}
	if _, err := report.RewriteHomePage([]byte("<html>"), report.SampleHome(), time.UTC, true); !errors.Is(err, report.ErrNoHomeReport) {
		t.Errorf("not a page: %v", err)
	}
}

// TestHomeRerenderWritesOnlyReports: drawing «My home» writes only the
// review's HTML pages, inside the reports folder; nothing else in it, and
// nothing outside it, changes. With no report to draw in, nothing is written.
func TestHomeRerenderWritesOnlyReports(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "reports")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside.html")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if b, _ := os.ReadFile(outside); string(b) != "x" {
			t.Error("a file outside the reports folder changed")
		}
		if es, _ := os.ReadDir(root); len(es) != 2 {
			t.Errorf("something was written outside the reports folder: %v", es)
		}
	}()
	if _, err := report.RewriteHome(dir, report.SampleHome(), time.UTC); !errors.Is(err, report.ErrNoHomeReport) {
		t.Fatalf("no report: %v", err)
	}
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Fatalf("no report, yet it wrote %v", es)
	}
	v := homeRewriteV2(t)
	if _, err := report.WriteHTMLPages(v, "es", "/h", time.UTC, dir); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "data")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "report.v2.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			before[p] = b
		}
		return nil
	})
	path, err := report.RewriteHome(dir, report.SampleHome(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, report.HTMLFileName) {
		t.Errorf("opens %s", path)
	}
	after := 0
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		after++
		b, _ := os.ReadFile(p)
		page := strings.HasSuffix(p, ".html")
		if changed := !bytes.Equal(b, before[p]); changed != page {
			t.Errorf("%s: changed %v", p, changed)
		}
		if page && !bytes.Contains(b, []byte(`"view":"home"`)) {
			t.Errorf("%s does not open on «My home»", p)
		}
		return nil
	})
	if after != len(before) {
		t.Errorf("%d files before, %d after", len(before), after)
	}
	run, _ := os.ReadFile(filepath.Join(dir, report.HTMLFileName))
	es, _ := os.ReadFile(filepath.Join(dir, report.LangFileName("es")))
	if !bytes.Equal(run, es) {
		t.Error("report.html is no longer the page in the review's language")
	}
	if len(catalog.Langs()) < 2 {
		t.Fatal("one language only: the test would be vacuous")
	}
}
