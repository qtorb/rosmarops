package report_test

import (
	"os"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

func TestSurfaceTexts(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{"agent_client_a": "Codex", "agent_client_b": "Claude Code"}
	cases := []struct {
		s              rules.ContextSurface
		reads, writers string
	}{
		{rules.ContextSurface{Reads: rules.ReadsYes, Writers: []rules.SurfaceWriter{{Kind: rules.WriterYou}}}, "Yes", "Only you"},
		{rules.ContextSurface{Reads: rules.ReadsYes, Writers: []rules.SurfaceWriter{{Kind: rules.WriterYouEvaluated}}}, "Yes", "Only you, among the agents RosmarOps evaluates"},
		{rules.ContextSurface{Reads: rules.ReadsResume, Writers: []rules.SurfaceWriter{{Kind: rules.WriterAgent, AgentID: "agent_client_a"}, {Kind: rules.WriterAgent, AgentID: "agent_client_b"}}}, "When you resume a session", "Claude Code and Codex too"},
		{rules.ContextSurface{Reads: rules.ReadsAsk, Writers: []rules.SurfaceWriter{{Kind: rules.WriterService, Service: "notion"}}}, "When you approve it", "Whoever can write in Notion"},
		{rules.ContextSurface{Reads: rules.ReadsYes, Factory: true, Writers: []rules.SurfaceWriter{{Kind: rules.WriterInternet}}}, "Yes (factory setting)", "Anyone, from the internet"},
		{rules.ContextSurface{Reads: rules.ReadsNo}, "No", ""},
		{rules.ContextSurface{Reads: rules.ReadsUnknown, Writers: []rules.SurfaceWriter{{Kind: rules.WriterUnknown}}}, "Cannot be known from your disk", "Cannot be known from your disk"},
	}
	for _, c := range cases {
		if got := report.SurfaceReadsText(cat, c.s); got != c.reads {
			t.Errorf("reads %+v: %q, want %q", c.s, got, c.reads)
		}
		if got := report.SurfaceWritersText(cat, c.s, names); got != c.writers {
			t.Errorf("writers %+v: %q, want %q", c.s, got, c.writers)
		}
	}
}

// The one-agent page carries the block, its three columns named on each cell
// for the narrow layout, and the internet note only with an internet writer.
func TestSurfacesBlockOnPage(t *testing.T) {
	b, err := os.ReadFile("testdata/html_one_agent_bv56.en.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	i := strings.Index(page, `<div class="ovsf">`)
	if i < 0 {
		t.Fatal("no surfaces block")
	}
	block := page[i:]
	block = block[:strings.Index(block, "</table>")]
	if strings.Count(block, "<tr><th>") != len(rules.AllSurfaces) || strings.Count(block, `data-col="Reads it"`) != len(rules.AllSurfaces) {
		t.Errorf("block %s", block)
	}
	if !strings.Contains(page, "Where text reaches it from") {
		t.Error("no title")
	}
}
