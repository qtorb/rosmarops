package windows

import (
	"os"

	"github.com/qtorb/rosmarops/internal/agentdirs"
)

// openCodeBrowserProfile is the OpenCode desktop app's browser profile
// folder when both it and the app's data folder exist as real folders, ""
// otherwise. The profile holds the sign-ins the browser imported, so only
// os.Lstat is called, on those two folders: nothing in them is opened or
// listed, and a link is not followed.
func openCodeBrowserProfile(l agentdirs.Layout, home string, env agentdirs.Env) string {
	for _, p := range []string{l.OpenCodeDesktopDir(home, env), l.OpenCodeBrowserProfileDir(home, env)} {
		info, err := os.Lstat(p)
		if err != nil || !info.IsDir() {
			return ""
		}
	}
	return l.OpenCodeBrowserProfileDir(home, env)
}
