package windows_test

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/platform"
)

// installFS is a fake file system rooted at "/" that records every path
// opened for reading, every folder listed, every entry looked at, and how
// many times Windows was asked for the MSIX version.
type installFS struct {
	fsys                 fstest.MapFS
	read, listed, looked []string
	msixAsked            int
	msixVersion          string
}

func (f *installFS) rel(p string) string { return strings.TrimPrefix(filepath.ToSlash(p), "/") }

func (f *installFS) doors() windows.InstallDoors {
	return windows.InstallDoors{
		ReadDir: func(p string) ([]fs.DirEntry, error) {
			f.listed = append(f.listed, filepath.ToSlash(p))
			return fs.ReadDir(f.fsys, f.rel(p))
		},
		Lstat: func(p string) (fs.FileInfo, error) {
			f.looked = append(f.looked, filepath.ToSlash(p))
			return fs.Stat(f.fsys, f.rel(p))
		},
		ReadFile: func(p string) ([]byte, error) {
			f.read = append(f.read, filepath.ToSlash(p))
			return fs.ReadFile(f.fsys, f.rel(p))
		},
		MSIXVersion: func(context.Context) string { f.msixAsked++; return f.msixVersion },
	}
}

const winHome = "/Users/ana"

// noEnvAtAll is an environment with no variable set.
var noEnvAtAll = agentdirs.Env(func(string) (string, bool) { return "", false })

var winEnv = agentdirs.Env(func(k string) (string, bool) {
	if k == "LOCALAPPDATA" {
		return winHome + "/AppData/Local", true
	}
	return "", false
})

// With several app-<version> folders the newest counts, the one the
// launcher opens; only folder names are read, and no file is opened.
func TestDesktopInstallNewestWebFolder(t *testing.T) {
	f := &installFS{fsys: fstest.MapFS{
		"Users/ana/AppData/Local/AnthropicClaude/app-19.39161.7/resources/app.asar": {Data: []byte("x")},
		"Users/ana/AppData/Local/AnthropicClaude/app-20.3155.1/resources/app.asar":  {Data: []byte("x")},
		"Users/ana/AppData/Local/AnthropicClaude/app-9.9.9/claude.exe":              {Data: []byte("x")},
		"Users/ana/AppData/Local/AnthropicClaude/app-latest/claude.exe":             {Data: []byte("x")},
		"Users/ana/AppData/Local/AnthropicClaude/app-21.0.0":                        {Data: []byte("a file, not a folder")},
		"Users/ana/AppData/Local/AnthropicClaude/Update.exe":                        {Data: []byte("x")},
	}}
	got := windows.ReadClaudeDesktopInstalls(context.Background(), agentdirs.WindowsLayout, winHome, winEnv, f.doors())
	if len(got) != 1 || got[0].Via != platform.InstallWeb || got[0].Version != "20.3155.1" || got[0].System != "windows" ||
		filepath.ToSlash(got[0].Location) != winHome+"/AppData/Local/AnthropicClaude/app-20.3155.1" {
		t.Fatalf("installs %+v", got)
	}
	if len(f.read) != 0 {
		t.Errorf("opened %v", f.read)
	}
	if !slices.Equal(f.listed, []string{winHome + "/AppData/Local/AnthropicClaude"}) {
		t.Errorf("listed %v", f.listed)
	}
	if f.msixAsked != 0 {
		t.Error("asked Windows for an MSIX package without its data folder")
	}
}

// The MSIX package is asked for only when Windows gave it a data folder for
// this user; its version loses the trailing .0 of a package version, and
// nothing under the package folder is listed or opened.
func TestDesktopInstallMSIX(t *testing.T) {
	f := &installFS{msixVersion: "19.39161.7.0\r\n", fsys: fstest.MapFS{
		"Users/ana/AppData/Local/Packages/Claude_pzs8sxrjxfjjc/LocalCache/Roaming/Claude/config.json": {Data: []byte("{}")},
	}}
	got := windows.ReadClaudeDesktopInstalls(context.Background(), agentdirs.WindowsLayout, winHome, winEnv, f.doors())
	if len(got) != 1 || got[0].Via != platform.InstallMSIX || got[0].Version != "19.39161.7" || got[0].Location != "msix:Claude_pzs8sxrjxfjjc" {
		t.Fatalf("installs %+v", got)
	}
	if f.msixAsked != 1 || len(f.read) != 0 {
		t.Errorf("asked %d, opened %v", f.msixAsked, f.read)
	}
	for _, p := range f.listed {
		if strings.Contains(p, "Packages") || strings.Contains(p, "WindowsApps") {
			t.Errorf("listed %s", p)
		}
	}
	// An answer that is not a version is not kept.
	f = &installFS{msixVersion: "Claude 19", fsys: fstest.MapFS{"Users/ana/AppData/Local/Packages/Claude_pzs8sxrjxfjjc/x": {}}}
	if got := windows.ReadClaudeDesktopInstalls(context.Background(), agentdirs.WindowsLayout, winHome, winEnv, f.doors()); len(got) != 0 {
		t.Errorf("kept %+v", got)
	}
}

const infoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.anthropic.claudefordesktop</string>
<key>CFBundleShortVersionString</key><string>20.3155.1</string>
<key>CFBundleVersion</key><string>20.3155.1.77</string>
<key>LSEnvironment</key><dict><key>X</key><string>y</string></dict>
</dict></plist>`

// On macOS only each bundle's Info.plist is opened, and of it only the
// version key is kept; app.asar, beside it, is never opened.
func TestDesktopInstallMac(t *testing.T) {
	f := &installFS{fsys: fstest.MapFS{
		"Applications/Claude.app/Contents/Info.plist":                {Data: []byte(infoPlist)},
		"Applications/Claude.app/Contents/Resources/app.asar":        {Data: []byte("x")},
		"Users/ana/Applications/Claude.app/Contents/Info.plist":      {Data: []byte(strings.Replace(infoPlist, "20.3155.1<", "19.39161.8<", 1))},
		"Users/ana/Applications/Claude.app/Contents/Resources/x.bin": {Data: []byte("x")},
	}}
	got := windows.ReadClaudeDesktopInstalls(context.Background(), agentdirs.MacOSLayout, winHome, noEnvAtAll, f.doors())
	if len(got) != 2 || got[0].Version != "20.3155.1" || got[1].Version != "19.39161.8" || got[0].System != "macos" || got[0].Via != platform.InstallMacApp {
		t.Fatalf("installs %+v", got)
	}
	want := []string{"/Applications/Claude.app/Contents/Info.plist", winHome + "/Applications/Claude.app/Contents/Info.plist"}
	if !slices.Equal(f.read, want) {
		t.Errorf("opened %v, want only %v", f.read, want)
	}
	if len(f.listed) != 0 || f.msixAsked != 0 {
		t.Errorf("listed %v, asked %d", f.listed, f.msixAsked)
	}
	// A version that is not numbers and dots, or no version key, is not kept.
	f = &installFS{fsys: fstest.MapFS{
		"Applications/Claude.app/Contents/Info.plist": {Data: []byte(strings.Replace(infoPlist, "20.3155.1<", "20.3155.1 (beta)<", 1))},
	}}
	if got := windows.ReadClaudeDesktopInstalls(context.Background(), agentdirs.MacOSLayout, winHome, noEnvAtAll, f.doors()); len(got) != 0 {
		t.Errorf("kept %+v", got)
	}
}

// Linux: nothing is looked at.
func TestDesktopInstallLinux(t *testing.T) {
	f := &installFS{fsys: fstest.MapFS{"Applications/Claude.app/Contents/Info.plist": {Data: []byte(infoPlist)}}}
	if got := windows.ReadClaudeDesktopInstalls(context.Background(), agentdirs.LinuxLayout, winHome, noEnvAtAll, f.doors()); len(got) != 0 {
		t.Errorf("installs %+v", got)
	}
	if len(f.read)+len(f.listed)+len(f.looked)+f.msixAsked != 0 {
		t.Errorf("reached %v %v %v %d", f.read, f.listed, f.looked, f.msixAsked)
	}
}
