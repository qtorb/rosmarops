package trust_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/schemas"
	"github.com/qtorb/rosmarops/internal/schemaval"
)

// Home Assistant's MCP server in Claude Code's user config, end to end: the
// finding carries the catalog entry it matched (params.mcp_id), and the
// findings window, which reads report.v2.json back, chooses with it the
// «why» of /api/mcp or /api/mcp/assist and the provider note. A report
// written before mcp_id still opens with the category's general «why».

const haBase = "https://homeassistant.local:8123"

func haV2(t *testing.T, url string) report.V2 {
	t.Helper()
	settings := r2Settings(platform.ClaudeSettingsFile{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: platform.MCPSourceRead})
	srv := platform.MCPServer{
		Client: "claude-code", Name: "home", URL: url, Transport: "http", LoadsMCP: true,
		ConfigPath: fcHome + "/.claude.json", ConfigDir: fcClaudeDir, Scope: platform.MCPScopeUser,
	}
	g := r2Assemble(t, pipeline.Input{
		MCP:          platform.MCPScan{Servers: []platform.MCPServer{srv}},
		Settings:     settings,
		Instructions: platform.InstructionScan{Files: r2Instr("claude-code", fcClaudeDir)},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

// readBack writes the report's JSON (edited by edit) and reads it back as
// the findings window does.
func readBack(t *testing.T, js []byte) report.V2 {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, report.V2FileName), js, 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := report.ReadV2(dir, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func mcpCard(t *testing.T, v report.V2, lang string) report.FindingCard {
	t.Helper()
	cat, err := catalog.Load(lang)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, f := range v.Findings {
		if f.Rule == "mcp_external_action" {
			id = f.ID
		}
	}
	for _, c := range report.FindingCards(v, cat, fcHome) {
		if c.ID == id && id != "" {
			return c
		}
	}
	t.Fatalf("no mcp_external_action card in %+v", v.Findings)
	return report.FindingCard{}
}

func validV2(t *testing.T, js []byte) {
	t.Helper()
	s, err := schemaval.Compile(schemas.ReportV2Schema)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Validate(js)
	if err != nil || !r.Valid() {
		t.Fatalf("report.v2 does not validate: %v %v", err, r.Errors())
	}
}

func TestHomeAssistantWhyInTheWindow(t *testing.T) {
	cat, err := catalog.Load("es")
	if err != nil {
		t.Fatal(err)
	}
	p := map[string]string{"agent": "Claude Code", "service": "Home Assistant"}
	admin := cat.Text("finding.mcp_external_action.why.home", p)
	assist := cat.Text("finding.mcp_external_action.why.home.assist", p)
	for _, tc := range []struct {
		url, id, why string
	}{
		{haBase + "/api/mcp", "home_assistant", admin},
		{haBase + "/api/mcp/office", "home_assistant", admin},
		{haBase + "/api/mcp/assist", "home_assistant_assist", assist},
	} {
		v := haV2(t, tc.url)
		js, err := report.RenderV2JSON(v)
		if err != nil {
			t.Fatal(err)
		}
		validV2(t, js)
		if !bytes.Contains(js, []byte(`"mcp_id": "`+tc.id+`"`)) {
			t.Errorf("%s: report.v2.json has no mcp_id %s", tc.url, tc.id)
		}
		if c := mcpCard(t, readBack(t, js), "es"); !strings.HasPrefix(c.WhatItMeans, tc.why) {
			t.Errorf("%s: window why %q, want %q", tc.url, c.WhatItMeans, tc.why)
		}
		if c := mcpCard(t, readBack(t, js), "es"); !strings.HasPrefix(c.Title, "Claude Code está configurado para controlar tu casa") {
			t.Errorf("%s: window title %q", tc.url, c.Title)
		}
		// A report written before mcp_id: valid, and the window shows the
		// category's general «why».
		old := withoutMCPID(t, js)
		validV2(t, old)
		if c := mcpCard(t, readBack(t, old), "es"); !strings.HasPrefix(c.WhatItMeans, admin) {
			t.Errorf("%s without mcp_id: window why %q, want the general one", tc.url, c.WhatItMeans)
		}
		// The whole URL is in no output: only its origin.
		md := report.RenderV2Markdown(v, cat, time.UTC)
		page := report.RenderHTML(v, cat, fcHome, time.UTC)
		for where, out := range map[string]string{"report.v2.json": string(js), "markdown": md, "html": page} {
			if strings.Contains(out, "/api/mcp") && strings.Contains(out, "homeassistant.local:8123/api") {
				t.Errorf("%s: %s holds the whole URL", tc.url, where)
			}
		}
	}
}

// The provider note of Stripe, chosen with mcp_id, is in the window.
func TestStripeVendorNoteInTheWindow(t *testing.T) {
	v := r2ClaudeCodeStripe(t)
	js, err := report.RenderV2JSON(v)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(js, []byte(`"mcp_id": "stripe"`)) {
		t.Fatal("no mcp_id stripe")
	}
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	note := cat.Text("finding.mcp_external_action.vendor.stripe", nil)
	if c := mcpCard(t, readBack(t, js), "en"); !strings.Contains(c.WhatItMeans, note) {
		t.Errorf("window why %q lacks the provider note %q", c.WhatItMeans, note)
	}
}

// withoutMCPID is the report as a version before mcp_id wrote it.
func withoutMCPID(t *testing.T, js []byte) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(js, &doc); err != nil {
		t.Fatal(err)
	}
	for _, f := range doc["findings"].([]any) {
		delete(f.(map[string]any)["params"].(map[string]any), "mcp_id")
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("mcp_id")) {
		t.Fatal("mcp_id not removed")
	}
	return out
}
