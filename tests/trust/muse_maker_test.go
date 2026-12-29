package trust_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// museMakerScan reads a settings.json with body through the Linux reader,
// then moves its path to the fixture's home, as the review sees it.
func museMakerScan(t *testing.T, body string) platform.MuseScan {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, ".config", "muse", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"schema_version": 1`+body+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := windows.ReadMuse(agentdirs.LinuxLayout, home, func(string) (string, bool) { return "", false }, nil)
	if s.Settings.Status != platform.MCPSourceRead {
		t.Fatalf("settings not read: %+v", s.Settings)
	}
	s.ConfigDir, s.Settings.Path = fcMuseDir, fcMuseSettings
	return s
}

func museMakerSends(t *testing.T, v report.V2) []rules.MakerSendState {
	t.Helper()
	for _, a := range v.AgentsOverview {
		if a.Product == knowledge.MuseCodeProduct {
			return a.MakerSends
		}
	}
	t.Fatal("no Muse Code column")
	return nil
}

// What Muse Code sends to Meta, from a settings.json on disk to the overview:
// each of the four states of each kind. report.v2.json, the graph and the
// space package are the same, byte for byte, whatever the two keys say and
// with the entries removed.
func TestScenario_Muse_MakerSends(t *testing.T) {
	cases := []struct {
		name, body          string
		usage, training     string
		usageAt, trainingAt string
	}{
		{"nothing set", ``, rules.MakerOnDefault, rules.MakerUnset, "", ""},
		{"turned off", `, "telemetry": {"enabled": false}, "contributor_mode_enabled": false`, rules.MakerOffSet, rules.MakerOffSet, fcMuseSettings, fcMuseSettings},
		{"turned on", `, "telemetry": {"enabled": true}, "contributor_mode_enabled": true`, rules.MakerOnSet, rules.MakerOnSet, fcMuseSettings, fcMuseSettings},
		{"a value it does not know", `, "telemetry": {"enabled": "no"}, "contributor_mode_enabled": "yes"`, rules.MakerUnknown, rules.MakerUnknown, fcMuseSettings, fcMuseSettings},
	}
	var v2Ref, graphRef, spaceRef []byte
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, g := museV2(t, museMakerScan(t, c.body), false, platform.InstructionScan{}, platform.SkillScan{}, nil)
			got := museMakerSends(t, v)
			if len(got) != 2 || got[0].Kind != knowledge.MakerSendUsage || got[1].Kind != knowledge.MakerSendTraining {
				t.Fatalf("entries %+v", got)
			}
			if got[0].State != c.usage || got[0].Where != c.usageAt || got[1].State != c.training || got[1].Where != c.trainingAt || got[0].Maker != "Meta" {
				t.Errorf("got %+v", got)
			}
			v2, gj, sp := museOutputs(t, v, g)
			stripped := v
			stripped.AgentsOverview = append([]rules.OverviewAgent(nil), v.AgentsOverview...)
			for i := range stripped.AgentsOverview {
				stripped.AgentsOverview[i].MakerSends = nil
			}
			v2s, _, sps := museOutputs(t, stripped, g)
			if !bytes.Equal(v2, v2s) || !bytes.Equal(sp, sps) {
				t.Error("report.v2.json or the space package differs without the entries")
			}
			if v2Ref == nil {
				v2Ref, graphRef, spaceRef = v2, gj, sp
				return
			}
			if !bytes.Equal(v2, v2Ref) || !bytes.Equal(gj, graphRef) || !bytes.Equal(sp, spaceRef) {
				t.Error("report.v2.json, the graph or the space package depends on what Muse Code sends")
			}
		})
	}
}

func museOutputs(t *testing.T, v report.V2, g graph.Graph) (v2, gj, space []byte) {
	t.Helper()
	v2, err := report.RenderV2JSON(v)
	if err != nil {
		t.Fatal(err)
	}
	if gj, err = graph.Encode(g); err != nil {
		t.Fatal(err)
	}
	sv, err := report.BuildSpaceView(v, &g, fcHome, "0.30.0")
	if err != nil {
		t.Fatal(err)
	}
	if space, err = report.RenderSpaceViewJSON(sv); err != nil {
		t.Fatal(err)
	}
	return v2, gj, space
}

// The cell writes the signed lines in EN and ES: the training kind, how to
// turn each one off, and Meta's source line.
func TestScenario_Muse_MakerLines(t *testing.T) {
	v, _ := museV2(t, museMakerScan(t, `, "telemetry": {"enabled": false}`), false, platform.InstructionScan{}, platform.SkillScan{}, nil)
	for _, lang := range []string{"en", "es"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		page := report.RenderHTML(v, cat, fcHome, time.UTC)
		for _, key := range []string{"html.ov.maker.kind.training", "html.ov.maker.how.muse_code.training"} {
			if txt := strings.ReplaceAll(cat.Text(key, nil), "'", "&#39;"); !strings.Contains(page, txt) {
				t.Errorf("%s: %s missing (%q)", lang, key, txt)
			}
		}
		if how := cat.Text("html.ov.maker.how.muse_code.usage", nil); strings.Contains(page, how) {
			t.Errorf("%s: how to turn off usage shown while it is off", lang)
		}
	}
}
