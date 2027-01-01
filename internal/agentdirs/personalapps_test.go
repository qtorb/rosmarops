package agentdirs

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/qtorb/rosmarops/internal/knownfolders"
)

// The Windows list is the thirteen folders of the ten apps, under the
// folders Windows gives; macOS and Linux have none, whatever they are given.
func TestPersonalAppDirs(t *testing.T) {
	f := knownfolders.AppFolders{Roaming: "R", Local: "L", Documents: "D"}
	j := filepath.Join
	want := []PersonalAppDir{
		{AppSignal, j("R", "Signal")},
		{AppTelegram, j("R", "Telegram Desktop", "tdata")},
		{AppTelegram, j("R", "Telegram Desktop UWP", "tdata")},
		{AppSlack, j("R", "Slack")},
		{AppSlack, j("L", "Packages", "91750D7E.Slack_8she8kybcnzg4", "LocalCache", "Roaming")},
		{AppDiscord, j("R", "discord")},
		{AppChrome, j("L", "Google", "Chrome", "User Data")},
		{AppEdge, j("L", "Microsoft", "Edge", "User Data")},
		{AppBrave, j("L", "BraveSoftware", "Brave-Browser", "User Data")},
		{AppFirefox, j("R", "Mozilla", "Firefox", "Profiles")},
		{AppThunderbird, j("R", "Thunderbird", "Profiles")},
		{AppOutlook, j("D", "Outlook Files")},
		{AppOutlook, j("L", "Microsoft", "olk")},
	}
	if got := WindowsLayout.PersonalAppDirs(f); !reflect.DeepEqual(got, want) {
		t.Errorf("windows:\n got %v\nwant %v", got, want)
	}
	for _, l := range []Layout{MacOSLayout, LinuxLayout} {
		if got := l.PersonalAppDirs(f); got != nil {
			t.Errorf("layout %d: %v, want none", l, got)
		}
	}
	// A folder Windows did not give yields no path, never a relative one.
	for _, d := range WindowsLayout.PersonalAppDirs(knownfolders.AppFolders{Local: "L"}) {
		if filepath.VolumeName(d.Path) == "" && d.Path[0] != 'L' {
			t.Errorf("%s: %q", d.App, d.Path)
		}
	}
	if got := WindowsLayout.PersonalAppDirs(knownfolders.AppFolders{}); got != nil {
		t.Errorf("no folders: %v", got)
	}
}
