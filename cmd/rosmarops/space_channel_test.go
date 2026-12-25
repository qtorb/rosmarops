package main

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/firstrun"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/kit"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/spacenet"
	"github.com/qtorb/rosmarops/internal/state"
	"github.com/qtorb/rosmarops/internal/usage"
)

// The space package carries how this copy was installed. An installation
// marked as the team's sends its real channel there, not "internal": that
// value belongs to the usage statistics alone. The channel is in the package
// whether or not the person answered the usage question.
func TestSpacePackageCarriesTheRealChannel(t *testing.T) {
	for _, team := range []bool{false, true} {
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
		st.SpacePermission = true
		st.UsageTeam = team // and no answer to the usage question
		if err := state.SaveState(filepath.Join(rosmaDir, "state.json"), st); err != nil {
			t.Fatal(err)
		}
		salt, _ := st.Salt()
		sec, err := kit.NewSecret(salt)
		if err != nil {
			t.Fatal(err)
		}
		kitID, _ := kit.NewKitID()
		cred := make([]byte, 32)
		rand.Read(cred)
		storePath, _ := kit.StorePath()
		if err := kit.Save(storePath, kit.Stored{KitID: kitID, Secret: sec, SpaceCredential: cred}); err != nil {
			t.Fatal(err)
		}

		prevLang, prevDetect, prevPick, prevOpen, prevDelay := systemLang, detectProjects, pickFolder, openReportFile, closeDelay
		prevSend, prevWrite := sendPackage, writeResultsPkg
		restore := func() {
			systemLang, detectProjects, pickFolder, openReportFile, closeDelay = prevLang, prevDetect, prevPick, prevOpen, prevDelay
			sendPackage, writeResultsPkg = prevSend, prevWrite
		}
		t.Cleanup(restore)
		systemLang = func() string { return "en" }
		detectProjects = func() firstrun.Result { return firstrun.Result{} }
		pickFolder = func(string) (string, error) { return "", nil }
		openReportFile = func(string) error { return nil }
		closeDelay = 0
		sendPackage = func(context.Context, spacenet.Permission, string, []byte, []byte) (int, error) { return 200, nil }
		var sent []string
		writeResultsPkg = func(v report.V2, g *graph.Graph, home, version string, key []byte, kitID, keyID string, now time.Time, dir string) (string, error) {
			sv, err := report.BuildSpaceView(v, g, home, "1.0.0")
			if err != nil {
				t.Errorf("build the space view: %v", err)
			} else if _, err := report.RenderSpaceViewJSON(sv); err != nil {
				t.Errorf("the package with its channel is not valid: %v", err)
			}
			sent = append(sent, sv.Channel)
			return prevWrite(v, g, home, version, key, kitID, keyID, now, dir)
		}
		if code := runNoArgs(); code != 0 {
			t.Fatalf("team %v: the review did not finish: exit %d", team, code)
		}
		restore()
		// The test binary is neither the Store's package nor in a Homebrew
		// cellar: its real channel is "other".
		if len(sent) == 0 {
			t.Fatalf("team %v: the package step was not reached", team)
		}
		for _, c := range sent {
			if c != usage.ChannelOther {
				t.Errorf("team %v: the package's channel is %q, want %q", team, c, usage.ChannelOther)
			}
		}
	}
}
