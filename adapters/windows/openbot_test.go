package windows

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/platform"
)

// openBotDisk writes m under a new home folder and returns it.
func openBotDisk(t *testing.T, m fstest.MapFS) string {
	t.Helper()
	home := t.TempDir()
	err := fs.WalkDir(m, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "." {
			return err
		}
		dst := filepath.Join(home, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o700)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		return os.WriteFile(dst, m[p].Data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	return home
}

// openBotEnv points %APPDATA%, %LOCALAPPDATA% and $XDG_CONFIG_HOME at their
// default places under home.
func openBotEnv(home string) agentdirs.Env {
	return func(k string) (string, bool) {
		switch k {
		case "APPDATA":
			return filepath.Join(home, "AppData", "Roaming"), true
		case "LOCALAPPDATA":
			return filepath.Join(home, "AppData", "Local"), true
		case "XDG_CONFIG_HOME":
			return filepath.Join(home, ".config"), true
		}
		return "", false
	}
}

func TestReadOpenBot(t *testing.T) {
	const (
		winCfg    = "AppData/Roaming/ai.copilotkit.openbot.desktop/"
		winHost   = "AppData/Local/OpenBot/recorder/ai.copilotkit.openbot.recorder.json"
		macCfg    = "Library/Application Support/ai.copilotkit.openbot.desktop/"
		macChrome = "Library/Application Support/Google/Chrome/NativeMessagingHosts/ai.copilotkit.openbot.recorder.json"
		linCfg    = ".config/ai.copilotkit.openbot.desktop/"
		linChrome = ".config/google-chrome/NativeMessagingHosts/ai.copilotkit.openbot.recorder.json"
		two       = `{"folders":[{"botId":"b1","root":"C:\\work"},{"botId":"b2","root":"C:\\docs"}]}`
		manifest  = `{"name":"ai.copilotkit.openbot.recorder","type":"stdio"}`
	)
	dir := &fstest.MapFile{Mode: fs.ModeDir | 0o700}
	type want struct {
		found    bool
		shared   bool
		folders  int
		browsers []string
	}
	for name, c := range map[string]struct {
		layout agentdirs.Layout
		disk   fstest.MapFS
		want   want
	}{
		"no OpenBot": {agentdirs.WindowsLayout, fstest.MapFS{"AppData/Roaming/Other/x.json": {Data: []byte("{}")}}, want{}},
		"windows, nothing saved: shares, no approvals": {
			agentdirs.WindowsLayout,
			fstest.MapFS{winCfg + "zoom.json": {Data: []byte("{}")}},
			want{found: true, shared: true},
		},
		"windows, sharing off and two folders": {agentdirs.WindowsLayout, fstest.MapFS{
			winCfg + "usage-data.json":             {Data: []byte(`{"share": false}`)},
			winCfg + "host-command-approvals.json": {Data: []byte(two)},
		}, want{found: true, folders: 2}},
		"windows, a damaged usage file shares and a damaged list is empty": {agentdirs.WindowsLayout, fstest.MapFS{
			winCfg + "usage-data.json":             {Data: []byte("not json")},
			winCfg + "host-command-approvals.json": {Data: []byte("not json")},
		}, want{found: true, shared: true}},
		"windows, the host file with Chrome and Edge installed": {agentdirs.WindowsLayout, fstest.MapFS{
			winCfg + "usage-data.json":               {Data: []byte(`{"share": true}`)},
			winHost:                                  {Data: []byte(manifest)},
			"AppData/Local/Google/Chrome/User Data":  dir,
			"AppData/Local/Microsoft/Edge/User Data": dir,
		}, want{found: true, shared: true, browsers: []string{platform.BrowserChrome, platform.BrowserEdge}}},
		"windows, browsers installed but no host file": {agentdirs.WindowsLayout, fstest.MapFS{
			winCfg + "usage-data.json":              {Data: []byte(`{"share": false}`)},
			"AppData/Local/Google/Chrome/User Data": dir,
		}, want{found: true}},
		"macos, the host in Chrome's folder": {agentdirs.MacOSLayout, fstest.MapFS{
			macCfg + "usage-data.json": {Data: []byte(`{"share": false}`)},
			macChrome:                  {Data: []byte(manifest)},
		}, want{found: true, browsers: []string{platform.BrowserChrome}}},
		"linux, the browser link is not read": {agentdirs.LinuxLayout, fstest.MapFS{
			linCfg + "host-command-approvals.json": {Data: []byte(two)},
			linChrome:                              {Data: []byte(manifest)},
		}, want{found: true, shared: true, folders: 2}},
	} {
		t.Run(name, func(t *testing.T) {
			home := openBotDisk(t, c.disk)
			o := ReadOpenBot(c.layout, home, openBotEnv(home))
			if (o != nil) != c.want.found {
				t.Fatalf("found %v, want %v", o != nil, c.want.found)
			}
			if o == nil {
				return
			}
			var browsers []string
			for _, b := range o.Browsers {
				browsers = append(browsers, b.Browser)
			}
			got := want{found: true, shared: o.UsageDataShared, folders: o.HostCommandFolders, browsers: browsers}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}
