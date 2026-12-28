package knowledge

import (
	"strings"
	"testing"
)

// maker_sends is read strictly: a closed list of kinds and defaults, every
// field filled, an https source and a YYYY-MM-DD day, no kind twice.
func TestDecodeMakerSends(t *testing.T) {
	good := `{"kind":"usage","maker":"M","default":"on","setting":"S","off":"1","source_url":"https://example.com/d","verified":"2026-12-28"}`
	wrap := func(ms ...string) string {
		return `{"product":"p","version":"v","entries":[],"maker_sends":[` + strings.Join(ms, ",") + `]}`
	}
	if b, err := decode([]byte(wrap(good))); err != nil || len(b.MakerSends) != 1 {
		t.Fatalf("good block: %v %+v", err, b.MakerSends)
	}
	for name, bad := range map[string]string{
		"unknown kind":     strings.Replace(good, `"usage"`, `"crash"`, 1),
		"unknown default":  strings.Replace(good, `"on"`, `"off"`, 1),
		"no maker":         strings.Replace(good, `"M"`, `""`, 1),
		"no setting":       strings.Replace(good, `"S"`, `""`, 1),
		"no off value":     strings.Replace(good, `"off":"1"`, `"off":""`, 1),
		"not https":        strings.Replace(good, "https://", "http://", 1),
		"a day in words":   strings.Replace(good, `"2026-12-28"`, `"doc 2026-12-28"`, 1),
		"an unknown field": strings.Replace(good, `"off":"1"`, `"off":"1","note":"x"`, 1),
	} {
		if _, err := decode([]byte(wrap(bad))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := decode([]byte(wrap(good, good))); err == nil {
		t.Error("the same kind twice: accepted")
	}
}

// The three bases carry the table of the decision, in its order.
func TestMakerSendsOfTheThreeAgents(t *testing.T) {
	for _, tc := range []struct {
		load func() (Base, error)
		want string
	}{
		{ClaudeCode, "usage Anthropic on DISABLE_TELEMETRY=1 [aws_bedrock google_vertex];errors Anthropic on DISABLE_ERROR_REPORTING=1 [aws_bedrock google_vertex]"},
		{GeminiCLI, "usage Google on privacy.usageStatisticsEnabled|usageStatisticsEnabled=false []"},
		{Codex, "usage OpenAI unset analytics.enabled=false []"},
	} {
		b, err := tc.load()
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range b.MakerSends {
			s := m.Setting
			if m.Legacy != "" {
				s += "|" + m.Legacy
			}
			got = append(got, m.Kind+" "+m.Maker+" "+m.Default+" "+s+"="+m.Off+" ["+strings.Join(m.ProviderOff, " ")+"]")
			if m.Verified != "2026-12-28" {
				t.Errorf("%s %s: verified %s", b.Product, m.Kind, m.Verified)
			}
		}
		if g := strings.Join(got, ";"); g != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", b.Product, g, tc.want)
		}
	}
}
