package agentdirs

import "path/filepath"

// OpenCodeDesktopDir is the OpenCode desktop app's Electron userData folder:
// <appData>/ai.opencode.desktop, the production app id
// (anomalyco/opencode v2.5.0, packages/desktop/src/main/identity.ts:12-17
// and lifecycle/configure.ts:51-55). Electron's appData is %APPDATA% on
// Windows, ~/Library/Application Support on macOS and $XDG_CONFIG_HOME or
// ~/.config on Linux (electron v44.9.1, shell/common/electron_paths.h and
// electron_paths.cc), the same base as configBase.
func (l Layout) OpenCodeDesktopDir(home string, env Env) string {
	return filepath.Join(l.configBase(home, env), "ai.opencode.desktop")
}

// OpenCodeBrowserProfileDir is the folder of the desktop app's built-in
// browser profile: the persistent partition "opencode-browser"
// (packages/gui-plugins/src/browser/profile/index.ts:48-49), which Electron
// keeps in <sessionData>/Partitions/<name>, sessionData being userData by
// default (electron v44.9.1, shell/browser/electron_browser_context.cc:385-392,
// shell/common/electron_paths.cc:47-49).
func (l Layout) OpenCodeBrowserProfileDir(home string, env Env) string {
	return filepath.Join(l.OpenCodeDesktopDir(home, env), "Partitions", "opencode-browser")
}
