package windows

import (
	"path/filepath"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/readscope"
)

// OpenBot Desktop at rest (CopilotKit/OpenBot at 5e5bf0b, read as data). It
// keeps almost everything in its configuration folder and in its deployment
// root (~/OpenBot). RosmarOps reads two small JSON files of the configuration
// folder and checks that one manifest file exists; it never opens the vault
// (<root>/.secrets), the .env, the token files, the system keychain or the
// engine's disk, and never reads the Windows registry.

// openBotBrowsers are the browsers OpenBot registers its native host for, in
// its order (recorder_install.rs:217), with the names the report shows.
var openBotBrowsers = []struct{ code, name string }{
	{"chrome", platform.BrowserChrome},
	{"edge", platform.BrowserEdge},
	{"chromium", platform.BrowserChromium},
}

// ReadOpenBot reads OpenBot Desktop on layout l; nil when neither its
// configuration folder nor a native host manifest is there.
func ReadOpenBot(l agentdirs.Layout, home string, env agentdirs.Env) *platform.OpenBotScan {
	o := &platform.OpenBotScan{}
	if d := l.OpenBotConfigDir(home, env); isDirNoLink(d) {
		o.ConfigDir = d
	}
	for _, b := range openBotBrowsers {
		manifest, browserDir, ok := l.OpenBotHostManifest(home, env, b.code)
		if !ok || !isRegularNoLink(manifest) || !isDirNoLink(browserDir) {
			continue
		}
		o.Browsers = append(o.Browsers, platform.OpenBotBrowser{Browser: b.name, ManifestPath: manifest})
	}
	if o.ConfigDir == "" && len(o.Browsers) == 0 {
		return nil
	}
	if o.ConfigDir == "" {
		return o
	}

	// usage-data.json: {"share": bool}. Missing, unreadable or without a
	// boolean share, OpenBot shares (usage_data.rs:20-27).
	o.UsageDataPath = filepath.Join(o.ConfigDir, "usage-data.json")
	var usage struct {
		Share *bool `json:"share"`
	}
	o.UsageDataStatus, _ = readSmallJSON(o.UsageDataPath, &usage)
	o.UsageDataShared = o.UsageDataStatus != platform.MCPSourceRead || usage.Share == nil || *usage.Share

	// host-command-approvals.json: {"folders":[{"botId","root"}]}. Only the
	// number of entries is kept. A file that cannot be read counts as empty,
	// as OpenBot does (host_access.rs:376-381).
	o.HostCommandsPath = filepath.Join(o.ConfigDir, "host-command-approvals.json")
	var approvals struct {
		Folders []struct{} `json:"folders"`
	}
	o.HostCommandsStatus, _ = readSmallJSON(o.HostCommandsPath, &approvals)
	if o.HostCommandsStatus == platform.MCPSourceRead {
		o.HostCommandFolders = len(approvals.Folders)
	}
	return o
}

// isRegularNoLink reports a regular file at p, not a link.
func isRegularNoLink(p string) bool {
	info, err := readscope.Lstat(p)
	return err == nil && info.Mode().IsRegular()
}
