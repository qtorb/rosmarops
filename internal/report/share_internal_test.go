package report

import (
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
)

func TestShareSVGHoldsOnlyItsFacts(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []shareFacts{
		{score: 42, class: "C", status: "red", version: "0.25.0", date: "2026-12-12"},
		{score: 100, status: "green", version: "0.25.0", date: "2026-12-12"},
	} {
		svg := renderShareSVG(f, cat)
		// Well-formed XML, so any viewer or upload form opens it.
		d := xml.NewDecoder(strings.NewReader(svg))
		for {
			if _, err := d.Token(); err != nil {
				if !errors.Is(err, io.EOF) {
					t.Fatalf("not well-formed: %v\n%s", err, svg)
				}
				break
			}
		}
		want := []string{">" + strconv.Itoa(f.score) + "<", f.version, f.date, "rosmarops.com", cat.Text("share.image.status."+f.status, nil)}
		if f.class != "" {
			want = append(want, cat.Text("share.image.class", map[string]string{"class": f.class}))
		}
		for _, w := range want {
			if !strings.Contains(svg, w) {
				t.Errorf("image lacks %q", w)
			}
		}
		if f.class == "" && strings.Contains(svg, "Class") {
			t.Error("image without a class names one")
		}
		// No external resource: the only URL is the SVG namespace.
		if n := strings.Count(svg, "http"); n != 1 || strings.Contains(svg, "href") || strings.Contains(svg, "<image") {
			t.Errorf("image refers to something outside itself:\n%s", svg)
		}
		if strings.Contains(svg, "[share.") {
			t.Errorf("a catalog key has no text:\n%s", svg)
		}
	}
}

// A review without a score leaves no image, and removes the earlier one, so
// the report never links an old score.
func TestShareImagesRemovedWithoutScore(t *testing.T) {
	dir := t.TempDir()
	for _, l := range catalog.Langs() {
		if err := os.WriteFile(filepath.Join(dir, ShareFileName(l)), []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ok, err := WriteShareImages(V2{Status: "green", GeneratedAt: "2026-12-12T10:00:00Z"}, nil, dir)
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v, want no image", ok, err)
	}
	for _, l := range catalog.Langs() {
		if _, err := os.Stat(filepath.Join(dir, ShareFileName(l))); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: old image kept: %v", l, err)
		}
	}
}
