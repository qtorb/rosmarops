package agentdirs

import (
	"path/filepath"

	"github.com/qtorb/rosmarops/internal/knownfolders"
)

// Personal-data app codes: desktop apps that keep messages, mail, browsing
// history or sign-ins in a folder of the person's profile with a fixed,
// documented place. The report names them (Signal, Chrome, …).
const (
	AppSignal      = "signal"
	AppTelegram    = "telegram_desktop"
	AppSlack       = "slack"
	AppDiscord     = "discord"
	AppChrome      = "chrome"
	AppEdge        = "edge"
	AppBrave       = "brave"
	AppFirefox     = "firefox"
	AppThunderbird = "thunderbird"
	AppOutlook     = "outlook"
)

// PersonalAppDir is a place where a personal-data app keeps its folder.
type PersonalAppDir struct {
	App, Path string
}

// PersonalAppDirs are the folders the ten apps keep on Windows, as each
// vendor's help or the app's own code places them (read in December 2026):
//   - Signal: %APPDATA%\Signal (support.signal.org, Backup and Restore
//     Messages; Electron userData with productName «Signal»);
//   - Telegram Desktop: %APPDATA%\Telegram Desktop\tdata and, for the
//     Microsoft Store version, %APPDATA%\Telegram Desktop UWP\tdata
//     (telegramdesktop/tdesktop, core/launcher.cpp);
//   - Slack: %APPDATA%\Slack for the direct download and, for the Microsoft
//     Store version, %LOCALAPPDATA%\Packages\91750D7E.Slack_8she8kybcnzg4
//     \LocalCache\Roaming (slack.com help, Update the Slack desktop app);
//   - Discord: %APPDATA%\discord (support.discord.com, troubleshooting
//     guide);
//   - Chrome: %LOCALAPPDATA%\Google\Chrome\User Data (chromium,
//     docs/user_data_dir.md);
//   - Edge: %LOCALAPPDATA%\Microsoft\Edge\User Data (learn.microsoft.com,
//     deployedge, user directory variables);
//   - Brave: %LOCALAPPDATA%\BraveSoftware\Brave-Browser\User Data
//     (brave/brave-core, chromium_install_modes.h);
//   - Firefox: %APPDATA%\Mozilla\Firefox\Profiles and Thunderbird:
//     %APPDATA%\Thunderbird\Profiles (support.mozilla.org, profiles);
//   - Outlook: Documents\Outlook Files for the classic app's data files
//     (support.microsoft.com, find and transfer Outlook data files) and
//     %LOCALAPPDATA%\Microsoft\olk for the new Outlook (learn.microsoft.com,
//     Outlook in virtualized desktop infrastructure).
//
// The folders come from Windows (knownfolders.ResolveApps), never from the
// environment. A folder that is empty yields no path, so nothing is asked
// about a path relative to the working folder. On macOS and Linux the list
// is empty: whether asking about those folders there shows a system prompt
// has not been tried on a real computer.
func (l Layout) PersonalAppDirs(f knownfolders.AppFolders) []PersonalAppDir {
	if l != WindowsLayout {
		return nil
	}
	var out []PersonalAppDir
	add := func(app, base string, elem ...string) {
		if base == "" {
			return
		}
		out = append(out, PersonalAppDir{app, filepath.Join(append([]string{base}, elem...)...)})
	}
	roaming, local, docs := f.Roaming, f.Local, f.Documents
	add(AppSignal, roaming, "Signal")
	add(AppTelegram, roaming, "Telegram Desktop", "tdata")
	add(AppTelegram, roaming, "Telegram Desktop UWP", "tdata")
	add(AppSlack, roaming, "Slack")
	add(AppSlack, local, "Packages", "91750D7E.Slack_8she8kybcnzg4", "LocalCache", "Roaming")
	add(AppDiscord, roaming, "discord")
	add(AppChrome, local, "Google", "Chrome", "User Data")
	add(AppEdge, local, "Microsoft", "Edge", "User Data")
	add(AppBrave, local, "BraveSoftware", "Brave-Browser", "User Data")
	add(AppFirefox, roaming, "Mozilla", "Firefox", "Profiles")
	add(AppThunderbird, roaming, "Thunderbird", "Profiles")
	add(AppOutlook, docs, "Outlook Files")
	add(AppOutlook, local, "Microsoft", "olk")
	return out
}
