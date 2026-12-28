package knowledge

import (
	"strings"
	"testing"
)

const goodComponent = `{"id":"umber_finch","maker":"Anthropic","windows":["19.39161.7"],"macos":["20.3155.1"],"gone_in":"20.3155.2",` +
	`"source_url":"https://example.com/analysis","verified":"2026-12-28","installers_read":"2026-12-28","maker_reply":"2026-12-27"}`

func withComponent(c string) []byte {
	return []byte(`{"product":"p","version":"1","entries":[],"mitigations":[],"code_launchers":[],"maker_components":[` + c + `]}`)
}

// The block is read strictly: a source that is not https, a day that is not
// YYYY-MM-DD, a version that is not numbers and dots, an empty field, a
// gone_in version that is also listed, an unknown field or a repeated id
// reject the whole base.
func TestDecodeMakerComponents(t *testing.T) {
	if b, err := decode(withComponent(goodComponent)); err != nil || len(b.MakerComponents) != 1 {
		t.Fatalf("good block: %v", err)
	}
	for name, c := range map[string]string{
		"http source":      strings.Replace(goodComponent, "https://", "http://", 1),
		"no source":        strings.Replace(goodComponent, `"https://example.com/analysis"`, `""`, 1),
		"verified day":     strings.Replace(goodComponent, `"verified":"2026-12-28"`, `"verified":"28-12-2026"`, 1),
		"installers day":   strings.Replace(goodComponent, `"installers_read":"2026-12-28"`, `"installers_read":"2026-12"`, 1),
		"reply day":        strings.Replace(goodComponent, `"maker_reply":"2026-12-27"`, `"maker_reply":""`, 1),
		"version":          strings.Replace(goodComponent, `"19.39161.7"`, `"19.39161.7-beta"`, 1),
		"no id":            strings.Replace(goodComponent, `"umber_finch"`, `""`, 1),
		"no versions":      strings.Replace(strings.Replace(goodComponent, `["19.39161.7"]`, `[]`, 1), `["20.3155.1"]`, `[]`, 1),
		"gone also listed": strings.Replace(goodComponent, `"gone_in":"20.3155.2"`, `"gone_in":"20.3155.1"`, 1),
		"unknown field":    strings.Replace(goodComponent, `"maker":`, `"extra":1,"maker":`, 1),
		"duplicate":        goodComponent + "," + goodComponent,
	} {
		if _, err := decode(withComponent(c)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Claude Desktop's base carries umber_finch with the versions seen in the
// maker's installers and the analysis's version that no longer has it.
func TestUmberFinchEntry(t *testing.T) {
	b, err := ClaudeDesktop()
	if err != nil {
		t.Fatal(err)
	}
	if len(b.MakerComponents) != 1 {
		t.Fatalf("%d components", len(b.MakerComponents))
	}
	c := b.MakerComponents[0]
	if c.ID != "umber_finch" || c.Maker != "Anthropic" || c.GoneIn != "20.3155.2" ||
		c.SourceURL != "https://github.com/LiteLoaderCC/claude-risk-control-report/blob/main/README.en.md" ||
		c.Verified != "2026-12-28" || c.InstallersRead != "2026-12-28" || c.MakerReply != "2026-12-27" {
		t.Errorf("%+v", c)
	}
	for _, v := range []string{"19.39161.4", "19.39161.7", "20.3155.1", "19.39161.7.0"} {
		if !c.Carries(SystemWindows, v) {
			t.Errorf("windows %s not listed", v)
		}
	}
	if !c.Carries(SystemMacOS, "20.3155.1") || c.Carries(SystemMacOS, "19.39161.7") || c.Carries(SystemWindows, "20.3155.2") || c.Carries("linux", "20.3155.1") {
		t.Error("lists")
	}
	if CompareVersions("20.3155.1", "19.39161.7") != 1 || CompareVersions("19.39161.7.0", "19.39161.7") != 0 || CompareVersions("x", "1.0") != -1 {
		t.Error("compare")
	}
	if ShortVersion("19.39161.7.0") != "19.39161.7" || ShortVersion("19.39161.7.1") != "19.39161.7.1" {
		t.Error("short")
	}
}
