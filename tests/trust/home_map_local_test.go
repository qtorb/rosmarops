package trust_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/report"
)

// TestHomeMapStaysInTheHTML: the devices of the person's home are drawn
// in the HTML report's «My home», and in nothing else the program writes:
// not the report's JSON or Markdown, the AI export, the state or anything
// else under ~/.rosmarops or the reports folder. The real binary reviews a
// test computer whose home folder holds a scan with marks no other file
// could hold by chance.
func TestHomeMapStaysInTheHTML(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	s := newSandbox(t)
	home := filepath.Join(s.root, "samplehome")
	mk := exec.Command("go", "run", "./tests/journeys/makehome", "-home", home, "-manifest", filepath.Join(s.root, "manifest.json"), "-medium", "0", "-large", "0")
	mk.Dir = repoRoot(t)
	if out, err := mk.CombinedOutput(); err != nil {
		t.Fatalf("makehome: %v\n%s", err, out)
	}
	marks := []string{"Marker-Den-TV-7731", "MarkerModel-5519", "3c:22:fb:77:31:55", "Marker-Attic-4410"}
	hdir := filepath.Join(home, ".rosmarops", "home")
	if err := os.MkdirAll(hdir, 0o700); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(hdir, "networks.json"), `{"version":1,"networks":[{"gateway":"192.168.1.1","gateway_mac":"aa:bb:cc:00:00:01","confirmed_at":"2026-12-13T10:00:00Z"}]}`)
	mustWrite(t, filepath.Join(hdir, "devices.json"), `{"version":1,"inventory":[{"network":"192.168.1.1|aa:bb:cc:00:00:01","last_scan":"2026-12-14T10:00:00Z","previous_scan":"2026-12-13T10:00:00Z","devices":[`+
		`{"address":"192.168.1.1","mac":"aa:bb:cc:00:00:01","first_seen":"2026-12-13T10:00:00Z","last_seen":"2026-12-14T10:00:00Z"},`+
		`{"address":"192.168.1.31","mac":"`+marks[2]+`","names":["`+marks[0]+`"],"model":"`+marks[1]+`","services":["_googlecast._tcp"],"first_seen":"2026-12-14T10:00:00Z","last_seen":"2026-12-14T10:00:00Z"}]}]}`)
	mustWrite(t, filepath.Join(hdir, "names.json"), `{"version":1,"names":[{"network":"192.168.1.1|aa:bb:cc:00:00:01","device":"`+marks[2]+`","name":"Den TV","room":"`+marks[3]+`","named_at":"2026-12-14T11:00:00Z"}]}`)

	var out strings.Builder
	for _, step := range [][]string{{"init"}, {"baseline"}, {"run"}} {
		o, err := s.kitRun(t, home, step, func(string) (string, bool) { return "", false })
		out.WriteString(o)
		var exitErr *exec.ExitError
		if err != nil && !(step[0] == "run" && errors.As(err, &exitErr)) {
			t.Fatalf("%s: %v\n%s", step[0], err, o)
		}
	}
	dir := report.DefaultReportDirIn(home)
	for _, lang := range []string{"en", "es"} {
		page, err := os.ReadFile(filepath.Join(dir, "report."+lang+".html"))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range marks {
			if !strings.Contains(string(page), m) {
				t.Fatalf("%s: the page lacks %s: the test would be vacuous", lang, m)
			}
		}
	}
	for _, m := range marks {
		if strings.Contains(out.String(), m) {
			t.Errorf("the console shows %s", m)
		}
	}
	for _, root := range []string{filepath.Join(home, ".rosmarops"), dir} {
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if p == hdir {
					return filepath.SkipDir
				}
				return nil
			}
			if b := filepath.Base(p); filepath.Dir(p) == dir && strings.HasPrefix(b, "report") && strings.HasSuffix(b, ".html") {
				return nil
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, m := range marks {
				if strings.Contains(string(raw), m) {
					t.Errorf("%s holds %s", p, m)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
