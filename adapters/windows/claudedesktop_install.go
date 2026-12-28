package windows

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/plistsubset"
	"github.com/qtorb/rosmarops/internal/readscope"
)

// Claude Desktop's installed version is read without opening the app: the
// names of the web installer's app-<version> folders, the version Windows
// gives for the MSIX package, and on macOS the one version key of the
// bundle's Info.plist. The app's archive (resources/app.asar) and every
// other file of the app are never opened, the app is never run and nothing
// is hashed. The report compares the version with the knowledge base's list
// of versions that carry a part of the maker's.

// macBundles are the app bundles looked for on macOS: the system's
// Applications folder, then the one under the user's folder.
var macBundles = []struct {
	dir       string
	underHome bool
}{{"/Applications/Claude.app", false}, {"Applications/Claude.app", true}}

// macVersionKey is the only key read from a bundle's Info.plist.
const macVersionKey = "CFBundleShortVersionString"

// webAppPrefix starts the name of each version's folder the web installer
// keeps.
const webAppPrefix = "app-"

// InstallDoors are the only ways ReadClaudeDesktopInstalls reaches the
// system, given so a test can see each one: list a folder's names, look at
// one entry, read one file (only a bundle's Info.plist), and ask Windows the
// version of the MSIX package installed for the user.
type InstallDoors struct {
	ReadDir     func(string) ([]fs.DirEntry, error)
	Lstat       func(string) (fs.FileInfo, error)
	ReadFile    func(string) ([]byte, error)
	MSIXVersion func(context.Context) string
}

// systemInstallDoors are the real doors.
func systemInstallDoors() InstallDoors {
	return InstallDoors{ReadDir: readscope.ReadDir, Lstat: readscope.Lstat, ReadFile: readscope.ReadFile, MSIXVersion: claudeDesktopMSIXVersion}
}

// ReadClaudeDesktopInstalls lists the installed copies of Claude Desktop on
// a layout: on Windows the newest app-<version> folder of the web installer
// (the one its launcher opens) and the MSIX package, asked for only when
// Windows has given the package a data folder for the user; on macOS each
// bundle whose Info.plist gives a version. A version that is not numbers and
// dots is not kept. Linux: none.
func ReadClaudeDesktopInstalls(ctx context.Context, l agentdirs.Layout, home string, env agentdirs.Env, d InstallDoors) []platform.ClaudeDesktopInstall {
	var out []platform.ClaudeDesktopInstall
	switch l {
	case agentdirs.WindowsLayout:
		dir := l.ClaudeDesktopInstallDir(home, env)
		if v := newestWebApp(d, dir); v != "" {
			out = append(out, platform.ClaudeDesktopInstall{
				Via: platform.InstallWeb, System: knowledge.SystemWindows, Version: v, Location: filepath.Join(dir, webAppPrefix+v),
			})
		}
		if _, err := d.Lstat(l.ClaudeDesktopMSIXPackageDir(home, env)); err == nil {
			if v := strings.TrimSpace(d.MSIXVersion(ctx)); knowledge.IsAppVersion(v) {
				out = append(out, platform.ClaudeDesktopInstall{
					Via: platform.InstallMSIX, System: knowledge.SystemWindows, Version: knowledge.ShortVersion(v), Location: "msix:" + agentdirs.ClaudeDesktopMSIXFamily,
				})
			}
		}
	case agentdirs.MacOSLayout:
		for _, mb := range macBundles {
			b := mb.dir
			if mb.underHome {
				b = filepath.Join(home, b)
			}
			plist := filepath.Join(b, "Contents", "Info.plist")
			if v := macBundleVersion(d, plist); v != "" {
				out = append(out, platform.ClaudeDesktopInstall{Via: platform.InstallMacApp, System: knowledge.SystemMacOS, Version: v, Location: plist})
			}
		}
	}
	return out
}

// newestWebApp is the highest version among dir's app-<version> folders, ""
// when there is none. Only the names are read.
func newestWebApp(d InstallDoors, dir string) string {
	entries, err := d.ReadDir(dir)
	if err != nil {
		return ""
	}
	best := ""
	for _, e := range entries {
		v, ok := strings.CutPrefix(e.Name(), webAppPrefix)
		if !ok || !e.IsDir() || !knowledge.IsAppVersion(v) {
			continue
		}
		if best == "" || knowledge.CompareVersions(v, best) > 0 {
			best = v
		}
	}
	return best
}

// macBundleVersion is CFBundleShortVersionString of the bundle's Info.plist,
// "" when the file is not a regular file within the size limit, cannot be
// read as a property list or has no such version. No other key is kept.
func macBundleVersion(d InstallDoors, plist string) string {
	info, err := d.Lstat(plist)
	if err != nil || !info.Mode().IsRegular() || info.Size() > plistsubset.MaxBytes {
		return ""
	}
	raw, err := d.ReadFile(plist)
	if err != nil {
		return ""
	}
	doc, err := plistsubset.Parse(raw)
	if err != nil {
		return ""
	}
	if v, ok := doc[macVersionKey]; ok && v.Kind == plistsubset.KindString && knowledge.IsAppVersion(v.String) {
		return v.String
	}
	return ""
}

// claudeDesktopMSIXVersion asks Windows, through the same PowerShell call
// the scheduled tasks and Defender use (the system's own Appx module by its
// absolute path, no profile, no prompt), the version of Claude Desktop's
// MSIX package installed for this user, matched by its package family.
// WindowsApps is never listed. "" when there is none or the call fails.
func claudeDesktopMSIXVersion(ctx context.Context) string {
	psCmd := `try {` +
		importModule("Appx") +
		`$p=Get-AppxPackage -Name 'Claude' | Where-Object { $_.PackageFamilyName -eq '` + agentdirs.ClaudeDesktopMSIXFamily + `' } | Select-Object -First 1;` +
		`if ($p) { [string]$p.Version }` +
		`} catch { }`
	raw, err := runPS(ctx, psCmd)
	if err != nil || raw == nil {
		return ""
	}
	return string(raw)
}
