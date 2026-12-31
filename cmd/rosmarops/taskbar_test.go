package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/firstrun"
	"github.com/qtorb/rosmarops/internal/winpkg"
)

// formCreation is a line where a window script makes its form (the
// findings map's, in the else branch after its picture-taking variant).
var formCreation = regexp.MustCompile(`(?m)^(?:else \{ )?\$(form|o) = New-Object System\.Windows\.Forms\.Form`)

// Every RosmarOps window drawn by powershell.exe sets the process's
// AppUserModelID before it makes its form, and hands each form it makes to
// Set-RosmarOpsWindowIdentity straight after.
func TestWindowsSetTheirIdentityBeforeTheForm(t *testing.T) {
	scripts := map[string]string{
		"start":    windowScript(startWindowScript),
		"findings": windowScript(mapWindowScript),
		"connect":  windowScript(connectWindowScript),
		"problem":  windowScript(problemWindowScript),
		"problems": windowScript(problemBoxScript),
		"usage":    windowScript(usageWindowScript),
		"network":  windowScript(networkWindowScript),
		"picker":   firstrun.PickerScript,
	}
	for name, s := range scripts {
		set := strings.Index(s, "::SetCurrentProcessExplicitAppUserModelID($script:roAppId)")
		forms := formCreation.FindAllStringIndex(s, -1)
		if set < 0 || len(forms) == 0 {
			t.Errorf("%s: identity at %d, %d forms", name, set, len(forms))
			continue
		}
		first := forms[0][0]
		if i := strings.Index(s, "[Activator]::CreateInstance"); i >= 0 && i < first {
			first = i
		}
		if first < set {
			t.Errorf("%s: a form is made (byte %d) before the identity is set (byte %d)", name, first, set)
		}
		lines := strings.Split(s, "\n")
		for i, l := range lines {
			m := formCreation.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			v := "$" + m[1]
			if i+1 >= len(lines) || strings.TrimSpace(lines[i+1]) != "Set-RosmarOpsWindowIdentity "+v {
				t.Errorf("%s: line %d makes %s and the next line is %q", name, i+1, v, lines[i+1])
			}
		}
	}
}

// What a window reads first, in each case: the package's identity, or the
// fixed one with rosmarops.exe's icon; the window's own data follows.
func TestWindowSendsItsIdentityFirst(t *testing.T) {
	for _, id := range []winpkg.WindowIdentity{
		{AppID: winpkg.Family + "!" + winpkg.ApplicationID},
		{AppID: winpkg.UnpackagedAppID, RelaunchIcon: `C:\Users\ana\Downloads\rosmarops.exe,-1`},
	} {
		var b strings.Builder
		if err := writeWindowWith(&b, "# the window", id); err != nil {
			t.Fatal(err)
		}
		b.WriteString("CONFIG\n")
		sc := bufio.NewScanner(strings.NewReader(b.String()))
		var lines []string
		for sc.Scan() {
			lines = append(lines, sc.Text())
		}
		end := -1
		for i, l := range lines {
			if l == windowEndOfScript {
				end = i
			}
		}
		if end < 0 || end+2 >= len(lines) || lines[end+2] != "CONFIG" {
			t.Fatalf("%+v: input %q", id, lines)
		}
		raw, err := base64.StdEncoding.DecodeString(lines[end+1])
		var got winpkg.WindowIdentity
		if err != nil || json.Unmarshal(raw, &got) != nil || got != id {
			t.Errorf("identity line %q, want %+v", lines[end+1], id)
		}
		if !strings.HasPrefix(b.String(), winpkg.TaskbarScript) {
			t.Error("the script does not start with the taskbar identity")
		}
	}
}
