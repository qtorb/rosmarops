package trust_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/report"
)

// mapData is the map's model as the report page carries it.
var mapData = regexp.MustCompile(`(?s)<script type="application/json" id="map-data">(.*?)</script>`)

// TestNoSecretInReportMap: the report drawn as a map carries no secret. The
// test computer of testdata/sample-home (built by the journeys' makehome,
// with its fixed fake keys) is reviewed by the real binary; neither page of
// the report, nor the map's data, nor its script holds any fake key in full
// or its middle. The map only names where a key is, as the list does.
func TestNoSecretInReportMap(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	s := newSandbox(t)
	home := filepath.Join(s.root, "samplehome")
	manifest := filepath.Join(s.root, "manifest.json")
	mk := exec.Command("go", "run", "./tests/journeys/makehome", "-home", home, "-manifest", manifest, "-medium", "0", "-large", "0")
	mk.Dir = repoRoot(t)
	if out, err := mk.CombinedOutput(); err != nil {
		t.Fatalf("makehome: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Secrets []string `json:"secrets"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Secrets) == 0 {
		t.Fatal("the manifest lists no secret: the test would be vacuous")
	}
	for _, step := range [][]string{{"init"}, {"baseline"}, {"run"}} {
		out, err := s.kitRun(t, home, step, func(string) (string, bool) { return "", false })
		var exitErr *exec.ExitError
		if err != nil && !(step[0] == "run" && errors.As(err, &exitErr)) {
			t.Fatalf("%s: %v\n%s", step[0], err, out)
		}
	}
	dir := report.DefaultReportDirIn(home)
	for _, lang := range []string{"en", "es"} {
		page, err := os.ReadFile(filepath.Join(dir, "report."+lang+".html"))
		if err != nil {
			t.Fatal(err)
		}
		html := string(page)
		data := mapData.FindStringSubmatch(html)
		if data == nil || !strings.Contains(html, `id="map"`) {
			t.Fatalf("%s: the report has no map: the test would be vacuous", lang)
		}
		var model struct {
			Agents   []json.RawMessage          `json:"agents"`
			Findings map[string]json.RawMessage `json:"findings"`
		}
		if err := json.Unmarshal([]byte(data[1]), &model); err != nil {
			t.Fatalf("%s: the map's data is not JSON: %v", lang, err)
		}
		if len(model.Agents) == 0 || len(model.Findings) == 0 {
			t.Fatalf("%s: the map has %d agents and %d findings: the test would be vacuous", lang, len(model.Agents), len(model.Findings))
		}
		// The page as a whole, and the map's data on its own after JSON's
		// escapes are undone, so a key written with escapes could not hide.
		var all any
		if err := json.Unmarshal([]byte(data[1]), &all); err != nil {
			t.Fatal(err)
		}
		decoded := fmt.Sprint(all)
		for _, v := range m.Secrets {
			for where, out := range map[string]string{"page": html, "map data": data[1], "map data, decoded": decoded} {
				if strings.Contains(out, v) || strings.Contains(out, v[4:len(v)-4]) {
					t.Errorf("%s: the %s holds a fake key (%s…) or its middle", lang, where, v[:4])
				}
			}
		}
	}
}
