package windows

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/qtorb/rosmarops/internal/agentdirs"
)

// BV-356: the desktop app's browser profile is found by its folder alone,
// on each system's Electron appData folder; without it, or through a link,
// there is none.
func TestOpenCodeBrowserProfile(t *testing.T) {
	cases := []struct {
		name   string
		layout agentdirs.Layout
		files  fstest.MapFS
		want   string // relative; "" for none
	}{
		{"Windows: %APPDATA%", agentdirs.WindowsLayout, fstest.MapFS{
			"appdata/ai.opencode.desktop/Partitions/opencode-browser/Cookies": ocFile("x"),
		}, "appdata/ai.opencode.desktop/Partitions/opencode-browser"},
		{"macOS: Application Support", agentdirs.MacOSLayout, fstest.MapFS{
			"home/Library/Application Support/ai.opencode.desktop/Partitions/opencode-browser/Cookies": ocFile("x"),
		}, "home/Library/Application Support/ai.opencode.desktop/Partitions/opencode-browser"},
		{"Linux: XDG_CONFIG_HOME", agentdirs.LinuxLayout, fstest.MapFS{
			"xdg/ai.opencode.desktop/Partitions/opencode-browser/Cookies": ocFile("x"),
		}, "xdg/ai.opencode.desktop/Partitions/opencode-browser"},
		{"the app without its browser", agentdirs.LinuxLayout, fstest.MapFS{
			"xdg/ai.opencode.desktop/drafts.sqlite": ocFile("x"),
		}, ""},
		{"the beta app is not read", agentdirs.LinuxLayout, fstest.MapFS{
			"xdg/ai.opencode.desktop.beta/Partitions/opencode-browser/Cookies": ocFile("x"),
		}, ""},
		{"a file where the profile goes", agentdirs.LinuxLayout, fstest.MapFS{
			"xdg/ai.opencode.desktop/Partitions/opencode-browser": ocFile("x"),
		}, ""},
		{"nothing", agentdirs.LinuxLayout, fstest.MapFS{"xdg/opencode/opencode.json": ocFile("{}")}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := openBotDisk(t, c.files)
			env := map[string]string{"APPDATA": filepath.Join(dir, "appdata"), "XDG_CONFIG_HOME": filepath.Join(dir, "xdg")}
			got := openCodeBrowserProfile(c.layout, filepath.Join(dir, "home"), func(k string) (string, bool) { v, ok := env[k]; return v, ok })
			want := ""
			if c.want != "" {
				want = filepath.Join(dir, filepath.FromSlash(c.want))
			}
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

// A link in place of the profile, or of the app's folder, is not followed.
func TestOpenCodeBrowserProfileLink(t *testing.T) {
	for _, linked := range []string{"profile", "app"} {
		t.Run(linked, func(t *testing.T) {
			dir := t.TempDir()
			real := filepath.Join(dir, "elsewhere")
			if err := os.MkdirAll(filepath.Join(real, "Partitions", "opencode-browser"), 0o700); err != nil {
				t.Fatal(err)
			}
			app := filepath.Join(dir, "xdg", "ai.opencode.desktop")
			switch linked {
			case "app":
				if err := os.MkdirAll(filepath.Dir(app), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(real, app); err != nil {
					t.Skip("no symlinks:", err)
				}
			case "profile":
				if err := os.MkdirAll(filepath.Join(app, "Partitions"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(real, "Partitions", "opencode-browser"), filepath.Join(app, "Partitions", "opencode-browser")); err != nil {
					t.Skip("no symlinks:", err)
				}
			}
			env := func(k string) (string, bool) {
				if k == "XDG_CONFIG_HOME" {
					return filepath.Join(dir, "xdg"), true
				}
				return "", false
			}
			if got := openCodeBrowserProfile(agentdirs.LinuxLayout, filepath.Join(dir, "home"), env); got != "" {
				t.Errorf("followed a link: %q", got)
			}
		})
	}
}

// The reader fills the scan of OpenCode with the profile it finds.
func TestReadOpenCodeBrowserProfile(t *testing.T) {
	r := runOC2(t, oc2Fixture{
		layout: agentdirs.LinuxLayout,
		files: fstest.MapFS{
			"xdg/opencode/opencode.json":                                  ocFile(`{"permission": {"browser": "deny"}}`),
			"xdg/ai.opencode.desktop/Partitions/opencode-browser/Cookies": ocFile("x"),
		},
	})
	if want := filepath.Join(r.dir, "xdg", "ai.opencode.desktop", "Partitions", "opencode-browser"); r.scan.BrowserProfile != want {
		t.Errorf("profile %q, want %q", r.scan.BrowserProfile, want)
	}
	if len(r.scan.Layers) != 1 || len(r.scan.Layers[0].Rules) != 1 || r.scan.Layers[0].Rules[0].Action != "browser" {
		t.Errorf("layers %+v", r.scan.Layers)
	}
}
