package personalapps

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/platform"
)

// The folders that exist are found, in order and each once; a missing
// folder, a file, an empty path and a network path are not; an error other
// than «not there» is its kind alone, once, with no path and no app.
func TestScan(t *testing.T) {
	root := t.TempDir()
	signal := filepath.Join(root, "Signal")
	discord := filepath.Join(root, "discord")
	for _, d := range []string{signal, discord} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(root, "Packages")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirs := []agentdirs.PersonalAppDir{
		{App: agentdirs.AppSignal, Path: signal},
		{App: agentdirs.AppSignal, Path: signal},
		{App: agentdirs.AppChrome, Path: filepath.Join(root, "missing")},
		{App: agentdirs.AppOutlook, Path: file},
		{App: agentdirs.AppSlack, Path: failing(root, "Slack")},
		{App: agentdirs.AppEdge, Path: failing(root, "Edge")},
		{App: agentdirs.AppBrave, Path: ""},
		{App: agentdirs.AppFirefox, Path: `\\server\share\Firefox`},
		{App: agentdirs.AppThunderbird, Path: "//server/share/Thunderbird"},
		{App: agentdirs.AppDiscord, Path: discord},
	}
	found, errs := Scan(dirs)
	want := []platform.PersonalApp{{App: agentdirs.AppSignal, Path: signal}, {App: agentdirs.AppDiscord, Path: discord}}
	if !reflect.DeepEqual(found, want) {
		t.Errorf("found %v, want %v", found, want)
	}
	if len(errs) != 1 || !errors.Is(errs[0], ErrStatFailed) {
		t.Fatalf("errors %v, want one %v", errs, ErrStatFailed)
	}
	for _, e := range errs {
		for _, s := range []string{root, "Slack", "slack", "Edge", "edge"} {
			if strings.Contains(e.Error(), s) {
				t.Errorf("error %q carries %q", e, s)
			}
		}
	}
	// Permission denied, where the system enforces it for this user.
	if os.Geteuid() != 0 && runtime.GOOS != "windows" {
		locked := filepath.Join(root, "locked")
		if err := os.MkdirAll(filepath.Join(locked, "Signal"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		_, errs := Scan([]agentdirs.PersonalAppDir{{App: agentdirs.AppSignal, Path: filepath.Join(locked, "Signal")}})
		if len(errs) != 1 || errs[0].Error() != "access denied" {
			t.Errorf("errors %v, want access denied", errs)
		}
	}
}

// failing is a path whose Stat fails with another error than «not there»:
// through a file («not a directory») on macOS and Linux, a name Windows
// refuses on Windows.
func failing(root, name string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(root, name+"<x")
	}
	return filepath.Join(root, "Packages", name)
}
