package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/usage"
)

// What an agent sends to its maker never reaches the usage statistics: the
// body is the same, byte for byte, with and without those entries (Muse
// Code's usage and training included).
func TestMakerSendsNotInUsage(t *testing.T) {
	muse := func(sends []rules.MakerSendState) []rules.MakerSendState {
		if sends == nil {
			return nil
		}
		return []rules.MakerSendState{
			{Kind: "usage", Maker: "Meta", State: rules.MakerOnDefault, Verified: "2026-12-29"},
			{Kind: "training", Maker: "Meta", State: rules.MakerOnSet, Where: "/h/.config/muse/settings.json", Verified: "2026-12-29"},
		}
	}
	body := func(sends []rules.MakerSendState) []byte {
		t.Helper()
		v := report.V2{Status: "yellow", AgentsOverview: []rules.OverviewAgent{
			{Agent: "Claude Code", Product: knowledge.ClaudeCodeProduct, Evaluated: true, MakerSends: sends},
			{Agent: "Muse Code", Product: knowledge.MuseCodeProduct, Evaluated: true, MakerSends: muse(sends)},
		}}
		in := usageInputOf(v, false, nil, "")
		in.InstallID, in.Now, in.Version, in.Channel = "6f1d2c3b-4a5e-4f60-8a7b-9c0d1e2f3a4b", time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC), "0.30.0", usage.ChannelOther
		p, err := usage.Build(in)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := usage.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	with := body([]rules.MakerSendState{
		{Kind: "usage", Maker: "Anthropic", State: rules.MakerOffSet, Where: "/h/.claude/settings.json", Verified: "2026-12-28"},
		{Kind: "errors", Maker: "Anthropic", State: rules.MakerOnDefault, Verified: "2026-12-28"},
	})
	if without := body(nil); !bytes.Equal(with, without) {
		t.Errorf("the usage body differs:\n%s\n%s", with, without)
	}
}

// The run log gets one line per entry: agent, kind and state, and nothing
// else (no path).
func TestMakerSendsRunLog(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)
	logMakerSends(report.V2{AgentsOverview: []rules.OverviewAgent{
		{Product: knowledge.ClaudeCodeProduct, MakerSends: []rules.MakerSendState{
			{Kind: "usage", Maker: "Anthropic", State: rules.MakerOffSet, Where: "/h/.claude/settings.json"},
			{Kind: "errors", Maker: "Anthropic", State: rules.MakerOffProvider, Provider: rules.RecipientAWSBedrock},
		}},
		{Product: knowledge.CodexProduct, MakerSends: []rules.MakerSendState{{Kind: "usage", Maker: "OpenAI", State: rules.MakerUnset}}},
		{Product: knowledge.CursorProduct},
	}})
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	want := []string{"agent=claude-code kind=usage state=off_set", "agent=claude-code kind=errors state=off_provider", "agent=codex kind=usage state=unset"}
	if len(lines) != len(want) {
		t.Fatalf("lines %q", lines)
	}
	for i, w := range want {
		if !strings.HasSuffix(lines[i], `msg="maker send" `+w) {
			t.Errorf("line %d: %q, want …%s", i, lines[i], w)
		}
	}
	if strings.Contains(buf.String(), "settings.json") || strings.Contains(buf.String(), "aws_bedrock") {
		t.Errorf("the log carries more than codes: %s", buf.String())
	}
}
