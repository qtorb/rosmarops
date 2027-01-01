package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/knownfolders"
	"github.com/qtorb/rosmarops/internal/report"
)

// A review on a computer where Claude Code trusts the home folder and four
// personal-data apps have their folder there names them in the HTML pages
// only. No other file RosmarOps writes in ~/.rosmarops or the reports folder
// (report.v2.json, report.json, the Markdown, the state, the findings
// memory, the graph, the scheduled review's log) carries an app's name or
// folder, not even when asking about a folder fails with another error than
// «not there». The sealed package, which carries the space view encrypted,
// is not read.
func TestPersonalAppsOnlyInThePages(t *testing.T) {
	home := homeEnv(t)
	roaming := filepath.Join(home, "AppData", "Roaming")
	for _, d := range []string{
		filepath.Join(roaming, "Signal"),
		filepath.Join(roaming, "Telegram Desktop", "tdata"),
		filepath.Join(roaming, "discord"),
		filepath.Join(roaming, "Thunderbird", "Profiles"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// Asking about anything below the local folder fails with another error
	// than «not there»: the folder is a file on macOS and Linux («not a
	// directory»), a name Windows refuses on Windows. Chrome, Edge, Brave,
	// Slack's Store folder and the new Outlook are all below it.
	badLocal := filepath.Join(home, "AppData", "Lo<cal")
	if runtime.GOOS != "windows" {
		badLocal = filepath.Join(home, "AppData", "Local")
		if err := os.WriteFile(badLocal, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := personalAppDirs
	t.Cleanup(func() { personalAppDirs = old })
	personalAppDirs = func() []agentdirs.PersonalAppDir {
		return agentdirs.WindowsLayout.PersonalAppDirs(knownfolders.AppFolders{
			Roaming: roaming, Local: badLocal, Documents: filepath.Join(home, "Documents"),
		})
	}
	// Claude Code trusts the home folder.
	claudeJSON, _ := json.Marshal(map[string]any{"projects": map[string]any{home: map[string]any{"hasTrustDialogAccepted": true}}})
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), claudeJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.SearchHome = new(bool)
	_, reports := bv219Setup(t, home, cfg)
	if _, err := runWith("en", runMode{unattended: true}); err != nil {
		t.Fatalf("run: %v", err)
	}

	v2, err := os.ReadFile(filepath.Join(report.DataDir(reports), report.V2FileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(v2), `"home_folder_trusted"`) {
		t.Fatal("no home_folder_trusted finding: the test would be vacuous")
	}
	if !strings.Contains(string(v2), `"personal_apps"`) {
		t.Error("report.v2.json's scan errors lack the personal_apps scope")
	}
	page, err := os.ReadFile(filepath.Join(reports, "report.en.html"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "Apps with personal data within reach on this computer: Signal, Telegram Desktop, Discord, Thunderbird."
	if !strings.Contains(string(page), want) {
		t.Errorf("report.en.html lacks %q", want)
	}

	secrets := []string{
		roaming, badLocal, "Signal", "Telegram", "telegram_desktop", "discord", "Discord", "Thunderbird", "thunderbird",
		"Slack_8she8kybcnzg4", "tdata", "Chrome", "olk",
	}
	checked := 0
	walk := func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".locked.json") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		checked++
		for _, s := range secrets {
			if strings.Contains(string(b), s) {
				t.Errorf("%s carries %q", strings.TrimPrefix(p, home), s)
			}
		}
		return nil
	}
	for _, root := range []string{filepath.Join(home, ".rosmarops"), reports} {
		if err := filepath.WalkDir(root, walk); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{report.V2FileName, ScheduledLogName, "findings-memory.json"} {
		if _, err := os.Stat(filepath.Join(report.DataDir(reports), name)); err != nil {
			t.Errorf("%s was not written: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".rosmarops", "state.json")); err != nil {
		t.Error(err)
	}
	if checked < 5 {
		t.Errorf("only %d files checked", checked)
	}
}
