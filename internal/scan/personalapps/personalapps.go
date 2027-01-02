// Package personalapps finds the folders of desktop apps that keep the
// person's messages, mail, browsing or sign-ins: Signal, Telegram Desktop,
// Slack, Discord, Chrome, Edge, Brave, Firefox, Thunderbird and Outlook. It
// only asks the system whether each folder exists (os.Stat). It never
// opens, lists or reads anything inside a folder, and it never asks about a
// network path.
//
// Which apps are there is personal: the result stays in memory, and an
// error says only what kind of error it was, never the path or the app.
package personalapps

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/platform"
)

// Error kinds, the whole message of a scan error.
var (
	ErrAccessDenied = errors.New("access denied")
	ErrStatFailed   = errors.New("stat failed")
)

// Scan returns the folders of dirs that exist and are folders, in order, and
// at most one error of each kind. A network path (\\server\share) is never
// asked about.
func Scan(dirs []agentdirs.PersonalAppDir) ([]platform.PersonalApp, []error) {
	var out []platform.PersonalApp
	var errs []error
	seen := map[string]bool{}
	kinds := map[error]bool{}
	for _, d := range dirs {
		if d.Path == "" || seen[d.Path] || strings.HasPrefix(d.Path, `\\`) || strings.HasPrefix(d.Path, "//") {
			continue
		}
		seen[d.Path] = true
		info, err := os.Stat(d.Path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			// The system's error names the path: only its kind is kept.
			kind := ErrStatFailed
			if errors.Is(err, fs.ErrPermission) {
				kind = ErrAccessDenied
			}
			if !kinds[kind] {
				kinds[kind] = true
				errs = append(errs, kind)
			}
			continue
		}
		if !info.IsDir() {
			continue
		}
		out = append(out, platform.PersonalApp{App: d.App, Path: d.Path})
	}
	return out, errs
}
