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
	training := strings.Replace(good, `"usage"`, `"training"`, 1)
	if b, err := decode([]byte(wrap(good, training))); err != nil || len(b.MakerSends) != 2 {
		t.Fatalf("training: %v %+v", err, b.MakerSends)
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

// The four bases carry the table of the decision, in its order.
func TestMakerSendsOfTheFourAgents(t *testing.T) {
	for _, tc := range []struct {
		load     func() (Base, error)
		want     string
		verified string
	}{
		{ClaudeCode, "usage Anthropic on DISABLE_TELEMETRY=1 [aws_bedrock google_vertex];errors Anthropic on DISABLE_ERROR_REPORTING=1 [aws_bedrock google_vertex]", "2026-12-28"},
		{GeminiCLI, "usage Google on privacy.usageStatisticsEnabled|usageStatisticsEnabled=false []", "2026-12-28"},
		{Codex, "usage OpenAI unset analytics.enabled=false []", "2026-12-28"},
		{MuseCode, "usage Meta on telemetry.enabled=false [];training Meta unset contributor_mode_enabled=false []", "2026-12-29"},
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
			if m.Verified != tc.verified {
				t.Errorf("%s %s: verified %s", b.Product, m.Kind, m.Verified)
			}
		}
		if g := strings.Join(got, ";"); g != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", b.Product, g, tc.want)
		}
	}
}
