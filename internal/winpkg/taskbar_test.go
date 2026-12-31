package winpkg

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The identity of RosmarOps's windows, in each case: from its package, the
// package's own application identity and nothing on the window; without one
// (or with another application's), the fixed identity and the icon of
// rosmarops.exe on each window.
func TestWindowIdentity(t *testing.T) {
	exe := `C:\Users\ana\Downloads\rosmarops.exe`
	ours := Family + "!" + ApplicationID
	for _, c := range []struct {
		name, aumid, exe string
		want             WindowIdentity
	}{
		{"packaged", ours, exe, WindowIdentity{AppID: ours}},
		{"unpackaged", "", exe, WindowIdentity{AppID: "RosmarOps.RosmarOps", RelaunchIcon: exe + ",-1"}},
		{"unpackaged, no path", "", "", WindowIdentity{AppID: "RosmarOps.RosmarOps"}},
		{"another application", "Other.App_8wekyb3d8bbwe!App", exe, WindowIdentity{AppID: "RosmarOps.RosmarOps", RelaunchIcon: exe + ",-1"}},
	} {
		got := windowIdentity(c.aumid, c.exe)
		if got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
		raw, err := base64.StdEncoding.DecodeString(got.Line())
		var back WindowIdentity
		if err != nil || json.Unmarshal(raw, &back) != nil || back != got {
			t.Errorf("%s: line %q does not read back", c.name, got.Line())
		}
		if strings.ContainsAny(got.Line(), " \n'\"$") {
			t.Errorf("%s: line %q is not plain base64", c.name, got.Line())
		}
	}
	// Off Windows there is no package identity: the fixed one.
	if w := Window(); w.AppID != UnpackagedAppID && w.AppID != ours {
		t.Errorf("Window() = %+v", w)
	}
}

// TestApplicationMatchesManifest: the application id in the package's
// AppUserModelID is the manifest's.
func TestApplicationMatchesManifest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "packaging", "msix", "AppxManifest.xml"))
	if err != nil {
		t.Fatal(err)
	}
	apps := regexp.MustCompile(`<Application\s+Id="([^"]+)"`).FindAllSubmatch(raw, -1)
	if len(apps) != 1 || string(apps[0][1]) != ApplicationID {
		t.Errorf("manifest applications %q, fixed %q", apps, ApplicationID)
	}
}

// TaskbarScript sets the process's identity before it defines anything that
// makes a window, reads it only from its first input line, and touches
// nothing outside the process: no registry, no shortcut, no file, no
// compiler.
func TestTaskbarScriptStaysInTheProcess(t *testing.T) {
	s := TaskbarScript
	set := strings.Index(s, "::SetCurrentProcessExplicitAppUserModelID($script:roAppId)")
	read := strings.Index(s, "[Console]::In.ReadLine()")
	fn := strings.Index(s, "function Set-RosmarOpsWindowIdentity")
	if read < 0 || set < 0 || fn < 0 || !(read < set && set < fn) {
		t.Errorf("order: read %d, set %d, window function %d", read, set, fn)
	}
	if strings.Count(s, "[Console]::In.ReadLine()") != 1 || strings.Contains(s, "ReadToEnd") {
		t.Error("TaskbarScript must read exactly its one line of input")
	}
	lower := strings.ToLower(s)
	for _, bad := range []string{
		"add-type", "registry", "hkcu", "hklm", "itemproperty", "new-item", "set-content", "out-file",
		"wscript", ".lnk", "createshortcut", "[io.file]", "system.io.file", "start-process", "invoke-",
		"save(", "appxmanifest", "sethandle", "regcreate", "regset",
	} {
		if strings.Contains(lower, bad) {
			t.Errorf("TaskbarScript contains %q", bad)
		}
	}
	for _, want := range []string{"AssemblyBuilderAccess]::Run", "'shell32.dll'", "SHGetPropertyStoreForWindow"} {
		if !strings.Contains(s, want) {
			t.Errorf("TaskbarScript lacks %q", want)
		}
	}
}
