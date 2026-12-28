package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/firstrun"
	"github.com/qtorb/rosmarops/internal/homestore"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/state"
)

// TestScanLinkCodeAndRewrite: a review's page carries, in the empty «My
// home» button, the code of the review it wrote, the one the link is
// checked against; after a scan, «My home» is drawn in that page and every
// language's page, which open on it, and the review itself is not touched,
// so the code stays the same.
func TestScanLinkCodeAndRewrite(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	for _, name := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		dir := filepath.Join(root, strings.ToLower(name))
		if name == "HOME" || name == "USERPROFILE" {
			dir = home
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, dir)
	}
	t.Chdir(root)
	rosmaDir := filepath.Join(home, ".rosmarops")
	if err := os.MkdirAll(rosmaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteConfig(filepath.Join(rosmaDir, "config.json"), config.DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	st, err := state.DefaultState("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if err := state.SaveState(filepath.Join(rosmaDir, "state.json"), st); err != nil {
		t.Fatal(err)
	}
	prevLang, prevDetect, prevPick, prevOpen, prevDelay := systemLang, detectProjects, pickFolder, openReportFile, closeDelay
	t.Cleanup(func() {
		systemLang, detectProjects, pickFolder, openReportFile, closeDelay = prevLang, prevDetect, prevPick, prevOpen, prevDelay
	})
	systemLang = func() string { return "en" }
	detectProjects = func() firstrun.Result { return firstrun.Result{} }
	pickFolder = func(string) (string, error) { return "", nil }
	openReportFile = func(string) error { return nil }
	closeDelay = 0
	if code := runNoArgs(); code != 0 {
		t.Fatalf("the review did not finish: exit %d", code)
	}

	code, ok := latestReportCode()
	if !ok || len(code) != 16 {
		t.Fatalf("latest code %q %v", code, ok)
	}
	reportDir := report.DefaultReportDirIn(home)
	link := `href="rosmarops://network/scan/` + code + `"`
	for _, name := range []string{report.HTMLFileName, report.LangFileName("en"), report.LangFileName("es")} {
		page, err := os.ReadFile(filepath.Join(reportDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(page, []byte(link)) {
			t.Fatalf("%s: the button does not carry the review's code %s", name, code)
		}
	}
	if args, ok := scanLinkArgs([]string{"rosmarops://network/scan/" + code}); !ok || args[3] != code {
		t.Fatal("the review's own link is refused")
	}

	// A scan of a network the person confirmed, as `network scan` saves it.
	hdir, err := homestore.Dir()
	if err != nil {
		t.Fatal(err)
	}
	net := homestore.Network{Gateway: "192.168.1.1", GatewayMAC: "aa:bb:cc:00:00:01", ConfirmedAt: "2026-12-13T10:00:00Z"}
	nets := homestore.Networks{Version: 1}
	nets.Put(net)
	if err := homestore.SaveNetworks(hdir, nets); err != nil {
		t.Fatal(err)
	}
	devs := homestore.Devices{Version: 1, Inventory: []homestore.Inventory{{
		Network: net.ID(), LastScan: "2026-12-14T10:00:00Z", Unfinished: homestore.UnfinishedStopped,
		Devices: []homestore.Device{{Address: "192.168.1.1", MAC: "aa:bb:cc:00:00:01", FirstSeen: "2026-12-14T10:00:00Z", LastSeen: "2026-12-14T10:00:00Z"}, {Address: "192.168.1.31", Names: []string{"Marker-TV-4471"}, FirstSeen: "2026-12-14T10:00:00Z", LastSeen: "2026-12-14T10:00:00Z"}},
	}}}
	if err := homestore.SaveDevices(hdir, devs); err != nil {
		t.Fatal(err)
	}
	v2Path := filepath.Join(report.DataDir(reportDir), report.V2FileName)
	before, _ := os.ReadFile(v2Path)
	path, err := rewriteHomeReport()
	if err != nil || path != filepath.Join(reportDir, report.HTMLFileName) {
		t.Fatalf("rewrite: %q %v", path, err)
	}
	for _, name := range []string{report.HTMLFileName, report.LangFileName("en"), report.LangFileName("es")} {
		page, _ := os.ReadFile(filepath.Join(reportDir, name))
		if !bytes.Contains(page, []byte("Marker-TV-4471")) || !bytes.Contains(page, []byte(`"view":"home"`)) {
			t.Errorf("%s: the home is not drawn, or the page does not open on it", name)
		}
		if !bytes.Contains(page, []byte(`"unfinished":"home.unfinished.stopped"`)) || !bytes.Contains(page, []byte(`"link":"rosmarops://network/scan/`+code+`"`)) {
			t.Errorf("%s: the stopped scan or the «Scan again» link is missing", name)
		}
	}
	after, _ := os.ReadFile(v2Path)
	if !bytes.Equal(before, after) || bytes.Contains(after, []byte("Marker-TV-4471")) {
		t.Fatal("the review was changed")
	}
	if again, _ := latestReportCode(); again != code {
		t.Fatal("drawing the home changed the code")
	}
}
