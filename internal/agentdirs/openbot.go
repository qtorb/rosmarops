package agentdirs

import "path/filepath"

// OpenBot Desktop (CopilotKit/OpenBot at 5e5bf0b, read as data). Its
// configuration folder is Tauri's app_config_dir for the identifier
// ai.copilotkit.openbot.desktop (tauri.conf.json:5): %APPDATA% on Windows,
// ~/Library/Application Support on macOS, $XDG_CONFIG_HOME or ~/.config on
// Linux.

// OpenBot is OpenBot Desktop's product code (graph.clientDisplayNames).
const OpenBot = "openbot"

// openBotIdentifier is OpenBot Desktop's Tauri identifier.
const openBotIdentifier = "ai.copilotkit.openbot.desktop"

// openBotNativeHost is the file name of its browser extension's native host
// manifest (shared/recorder-extension.json:2-7).
const openBotNativeHost = "ai.copilotkit.openbot.recorder.json"

// OpenBotConfigDir is OpenBot Desktop's configuration folder on layout l.
func (l Layout) OpenBotConfigDir(home string, env Env) string {
	return filepath.Join(l.configBase(home, env), openBotIdentifier)
}

// OpenBotHostManifest is where OpenBot Desktop writes its native host
// manifest for one browser, and, on Windows, the folder whose presence shows
// the browser is installed. On Windows one file in %LOCALAPPDATA%\OpenBot\
// recorder serves every browser, each pointed at it by a registry key that
// RosmarOps does not read; OpenBot writes that file and the keys together
// (recorder_install.rs:436-456), so the file stands for the keys, and the
// browser counts only when its own data folder is there. On macOS the
// manifest sits in each browser's NativeMessagingHosts folder
// (recorder_install.rs:246-293). Linux is not covered: ok is false.
func (l Layout) OpenBotHostManifest(home string, env Env, browser string) (manifest, browserDir string, ok bool) {
	switch l {
	case WindowsLayout:
		local := localAppData(home, env)
		var dir string
		switch browser {
		case "chrome":
			dir = filepath.Join(local, "Google", "Chrome", "User Data")
		case "edge":
			dir = filepath.Join(local, "Microsoft", "Edge", "User Data")
		case "chromium":
			dir = filepath.Join(local, "Chromium", "User Data")
		default:
			return "", "", false
		}
		return filepath.Join(local, "OpenBot", "recorder", openBotNativeHost), dir, true
	case MacOSLayout:
		var dir string
		switch browser {
		case "chrome":
			dir = filepath.Join(appSupport(home), "Google", "Chrome")
		case "edge":
			dir = filepath.Join(appSupport(home), "Microsoft Edge")
		case "chromium":
			dir = filepath.Join(appSupport(home), "Chromium")
		default:
			return "", "", false
		}
		return filepath.Join(dir, "NativeMessagingHosts", openBotNativeHost), dir, true
	}
	return "", "", false
}
