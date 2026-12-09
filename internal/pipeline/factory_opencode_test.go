package pipeline

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
)

// The factory pass takes out every OpenCode permission, the 2.x ordered rules
// and policies as the 1.x map, and the browser profile; the files and their
// roots stay, and the scan it was given is not changed.
func TestFactoryOpenCodeClearsRulesAndProfile(t *testing.T) {
	in := []platform.OpenCodeScan{{
		Product: "opencode", BrowserProfile: "/p",
		Layers: []platform.OpenCodeLayer{{
			Path: "/a/opencode.json", Roots: []string{"/r"},
			Permission: map[string]platform.OpenCodeRule{"*": {Action: "deny"}},
			Rules:      []platform.OpenCodePermRule{{Action: "shell", Resource: "*", Effect: "deny"}},
			Policies:   []platform.OpenCodePolicy{{Action: "tool.use", Resource: "shell:*", Effect: "deny"}},
		}},
	}}
	out := Input{OpenCode: in}
	out = Factory(out)
	got := out.OpenCode[0]
	if got.BrowserProfile != "" {
		t.Errorf("profile kept: %q", got.BrowserProfile)
	}
	l := got.Layers[0]
	if l.Permission != nil || l.Rules != nil || l.Policies != nil {
		t.Errorf("permissions kept: %+v", l)
	}
	if l.Path != "/a/opencode.json" || len(l.Roots) != 1 {
		t.Errorf("file lost: %+v", l)
	}
	if in[0].BrowserProfile != "/p" || in[0].Layers[0].Rules == nil {
		t.Error("the input changed")
	}
}
