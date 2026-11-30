//go:build linux

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/firstrun"
)

// On Linux the report lists what Linux does not check yet (block 284): a run
// with no arguments writes a report whose «not checked» list is exactly the
// four Linux items, with the Linux title and intro, in English and in Spanish.
// The weekly review and the display language, which Linux checks, are not in
// it. The section is written to ROSMAROPS_LINUX_NA_OUT when set, to show it.
func TestNoArgsLinuxNotChecked(t *testing.T) {
	for _, lang := range []string{"en", "es"} {
		t.Run(lang, func(t *testing.T) {
			root := t.TempDir()
			home := filepath.Join(root, "home")
			for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
				dir := filepath.Join(root, strings.ToLower(name))
				if name == "HOME" {
					dir = home
				}
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				t.Setenv(name, dir)
			}
			t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
			t.Chdir(root)

			var opened []string
			prevLang, prevDetect, prevPick, prevOpen, prevDelay := systemLang, detectProjects, pickFolder, openReportFile, closeDelay
			t.Cleanup(func() {
				systemLang, detectProjects, pickFolder, openReportFile, closeDelay = prevLang, prevDetect, prevPick, prevOpen, prevDelay
			})
			systemLang = func() string { return lang }
			detectProjects = func() firstrun.Result { return firstrun.Result{} }
			pickFolder = func(string) (string, error) { return "", nil }
			openReportFile = func(p string) error { opened = append(opened, p); return nil }
			closeDelay = 0

			if code := runNoArgs(); code != 0 {
				t.Fatalf("exit %d", code)
			}
			if len(opened) != 1 {
				t.Fatalf("opened %v", opened)
			}
			raw, err := os.ReadFile(opened[0])
			if err != nil {
				t.Fatal(err)
			}
			page := string(raw)
			cat, _ := catalog.Load(lang)
			esc := func(s string) string {
				return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#39;").Replace(s)
			}
			section := regexp.MustCompile(`(?s)<li id="not-checked">.*?</ul></li>`).FindString(page)
			want := `<li id="not-checked"><strong>` + esc(cat.Text("html.na.linux.title", nil)) + `</strong> ` + esc(cat.Text("html.na.linux.intro", nil)) + `<ul>`
			for _, k := range []string{"html.na.linux.scheduledtasks", "html.na.avexclusions", "html.na.shellprofile", "html.na.linux.python_cross"} {
				want += `<li>` + esc(cat.Text(k, nil)) + `</li>`
			}
			want += `</ul></li>`
			if section != want {
				t.Errorf("the «not checked» section is\n%s\nwant\n%s", section, want)
			}
			if out := os.Getenv("ROSMAROPS_LINUX_NA_OUT"); out != "" {
				_ = os.WriteFile(filepath.Join(out, "linux-not-checked."+lang+".html"), []byte(section+"\n"), 0o600)
			}
		})
	}
}
