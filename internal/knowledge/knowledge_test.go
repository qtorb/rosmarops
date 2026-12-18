package knowledge_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/schemas"
)

// BV-198 M5: each product's session_files list carries its own account files,
// including the ones added in M5 (Cline secrets.json, Gemini oauth_creds.json).
func TestSessionFilesPerProduct(t *testing.T) {
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		knowledge.ClaudeCodeProduct: ".credentials.json",
		knowledge.CodexProduct:      "auth.json",
		knowledge.GrokBuildProduct:  "auth.json",
		knowledge.ClineProduct:      "secrets.json",
		knowledge.GeminiCLIProduct:  "oauth_creds.json",
	}
	for product, file := range want {
		b, ok := bases[product]
		if !ok {
			t.Errorf("no base for %s", product)
			continue
		}
		found := false
		for _, s := range b.SessionFiles {
			if s == file {
				found = true
			}
		}
		if !found {
			t.Errorf("%s session_files = %v, want to include %q", product, b.SessionFiles, file)
		}
	}
	// An agent that keeps no on-disk session file lists none.
	if sf := bases[knowledge.CursorProduct].SessionFiles; len(sf) != 0 {
		t.Errorf("Grok Build (ex Cursor) should list no session files, got %v", sf)
	}
}

// capabilityEnums reads the capability type and approval enums from the
// embedded graph schema, so the base cannot drift from the contract.
func capabilityEnums(t *testing.T) (types, approvals map[string]bool) {
	t.Helper()
	var s struct {
		Definitions struct {
			Capability struct {
				Properties struct {
					Type     struct{ Enum []string } `json:"type"`
					Approval struct{ Enum []string } `json:"approval"`
				} `json:"properties"`
			} `json:"capability"`
		} `json:"definitions"`
	}
	if err := json.Unmarshal(schemas.GraphV2Schema, &s); err != nil {
		t.Fatal(err)
	}
	types, approvals = map[string]bool{}, map[string]bool{}
	for _, v := range s.Definitions.Capability.Properties.Type.Enum {
		types[v] = true
	}
	for _, v := range s.Definitions.Capability.Properties.Approval.Enum {
		approvals[v] = true
	}
	if len(types) == 0 || len(approvals) == 0 {
		t.Fatal("capability enums not found in the graph schema")
	}
	return types, approvals
}

// BV-140: the Codex base loads strictly, uses the schema's capability enums,
// carries Claude Code's code launcher table, and its protected-paths entry is
// the only path list (CTO-16 §4).
func TestCodex_LoadsStrictly(t *testing.T) {
	b, err := knowledge.Codex()
	if err != nil {
		t.Fatalf("Codex: %v", err)
	}
	if b.Product != knowledge.CodexProduct || b.Version != knowledge.CodexVersion {
		t.Errorf("product/version: got %q/%q, want %q/%q", b.Product, b.Version, knowledge.CodexProduct, knowledge.CodexVersion)
	}
	if len(b.Entries) != 7 {
		t.Errorf("entries: got %d, want 7", len(b.Entries))
	}
	if len(b.CodeLaunchers) == 0 {
		t.Error("Codex base lacks the shared code launcher table")
	}
}

func TestGrokBuild_LoadsStrictly(t *testing.T) {
	b, err := knowledge.GrokBuild()
	if err != nil {
		t.Fatalf("GrokBuild: %v", err)
	}
	if b.Product != knowledge.GrokBuildProduct || b.Version != knowledge.GrokBuildVersion {
		t.Errorf("product/version: got %q/%q, want %q/%q", b.Product, b.Version, knowledge.GrokBuildProduct, knowledge.GrokBuildVersion)
	}
	if len(b.Entries) != 7 {
		t.Errorf("entries: got %d, want 7", len(b.Entries))
	}
	if len(b.CodeLaunchers) == 0 {
		t.Error("Grok Build CLI base lacks the shared code launcher table")
	}
	types, approvals := capabilityEnums(t)
	for _, e := range b.Entries {
		if !types[e.Type] {
			t.Errorf("entry %s: type %q is not a capability type of the graph schema", e.ID, e.Type)
		}
		if !approvals[e.Approval] {
			t.Errorf("entry %s: approval %q is not an approval of the graph schema", e.ID, e.Approval)
		}
	}
}

func TestCodex_EntriesUseSchemaEnums(t *testing.T) {
	types, approvals := capabilityEnums(t)
	b, err := knowledge.Codex()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range b.Entries {
		if !types[e.Type] {
			t.Errorf("entry %s: type %q is not a capability type of the graph schema", e.ID, e.Type)
		}
		if !approvals[e.Approval] {
			t.Errorf("entry %s: approval %q is not an approval of the graph schema", e.ID, e.Approval)
		}
	}
}

func TestCodex_ProtectedPaths(t *testing.T) {
	b, err := knowledge.Codex()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := b.Entry("protected_paths")
	if !ok {
		t.Fatal("no protected_paths entry")
	}
	if e.IsCapability() {
		t.Errorf("protected_paths should carry a path list: %+v", e)
	}
	want := map[string]bool{".git/": false, ".agents/": false, ".codex/": false, ".aws/": false}
	for _, p := range e.Paths {
		if _, ok := want[p]; !ok {
			t.Errorf("unexpected protected path %q", p)
		}
		want[p] = true
	}
	for p, found := range want {
		if !found {
			t.Errorf("protected paths lack %q", p)
		}
	}
	for _, other := range b.Entries {
		if other.ID != e.ID && !other.IsCapability() {
			t.Errorf("entry %s has a path list", other.ID)
		}
	}
}

func TestClaudeCode_LoadsStrictly(t *testing.T) {
	b, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatalf("ClaudeCode: %v", err)
	}
	if b.Product != knowledge.ClaudeCodeProduct || b.Version != knowledge.Version {
		t.Errorf("product/version: got %q/%q, want %q/%q", b.Product, b.Version, knowledge.ClaudeCodeProduct, knowledge.Version)
	}
	if len(b.Entries) != 9 {
		t.Errorf("entries: got %d, want 9", len(b.Entries))
	}
}

func TestClaudeCode_EntriesUseSchemaEnums(t *testing.T) {
	types, approvals := capabilityEnums(t)
	b, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range b.Entries {
		if !types[e.Type] {
			t.Errorf("entry %s: type %q is not a capability type of the graph schema", e.ID, e.Type)
		}
		if !approvals[e.Approval] {
			t.Errorf("entry %s: approval %q is not an approval of the graph schema", e.ID, e.Approval)
		}
	}
}

// The protected paths entry is the documented list
// (https://code.claude.com/docs/en/permission-modes#protected-paths), and the
// only entry with a path list.
func TestClaudeCode_ProtectedPaths(t *testing.T) {
	b, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := b.Entry("protected_paths")
	if !ok {
		t.Fatal("no protected_paths entry")
	}
	if e.IsCapability() || e.SourceURL != "https://code.claude.com/docs/en/permission-modes#protected-paths" ||
		!strings.HasPrefix(e.Verified, "doc 2026-10-24") {
		t.Errorf("entry: %+v", e)
	}
	if len(e.Paths) != 48 || len(e.Exceptions) != 5 {
		t.Errorf("paths %d, exceptions %d: want 48 and 5", len(e.Paths), len(e.Exceptions))
	}
	for _, want := range []string{".git/", ".claude/", ".mcp.json", ".claude.json", ".npmrc", ".bashrc", "~/.claude/dev-mods/"} {
		found := false
		for _, p := range e.Paths {
			found = found || p == want
		}
		if !found {
			t.Errorf("paths lack %q", want)
		}
	}
	for _, other := range b.Entries {
		if other.ID != e.ID && !other.IsCapability() {
			t.Errorf("entry %s has a path list", other.ID)
		}
	}
}

// E5: the five actions of the rules layer, with the magnitudes of §2 (ask
// 1, a one-line user setting 2, a mode change 3, removing from disk 3), each
// with its source.
func TestClaudeCode_Mitigations(t *testing.T) {
	b, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ask_edit_rule": 1, "ask_read_rule": 1, "block_reads_outside": 2, "manual_default_mode": 3, "remove_from_disk": 3}
	if len(b.Mitigations) != len(want) {
		t.Errorf("mitigations: %d, want %d", len(b.Mitigations), len(want))
	}
	for id, mag := range want {
		m, ok := b.Mitigation(id)
		if !ok || m.Magnitude != mag || !strings.HasPrefix(m.SourceURL, "https://") || m.Verified == "" {
			t.Errorf("%s: %+v", id, m)
		}
	}
}

// T9 (decision 2026-10-25, cómo trabajan tus agentes, cálculo): the
// composite knowledge_version names every embedded base, sorted, and
// changes with any of them.
func TestComposite(t *testing.T) {
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	if got := knowledge.CompositeOf(bases); got != knowledge.Composite || !strings.HasPrefix(got, "antigravity-cli@") || !strings.Contains(got, ";cursor@") {
		t.Fatalf("composite %q, const %q", got, knowledge.Composite)
	}
	c := bases[knowledge.CursorProduct]
	c.Version = "2026-11-01"
	bases[knowledge.CursorProduct] = c
	if knowledge.CompositeOf(bases) == knowledge.Composite {
		t.Error("a change in cursor.json does not change the composite")
	}
}

// BV-148: ReviewedOn is a valid date and is not before any embedded base's
// Version — the weekly review covers every base it ships.
func TestReviewedOn(t *testing.T) {
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := time.Parse("2006-01-02", knowledge.ReviewedOn); err != nil {
		t.Fatalf("ReviewedOn %q is not a YYYY-MM-DD date: %v", knowledge.ReviewedOn, err)
	}
	for _, b := range bases {
		// Dates in YYYY-MM-DD compare correctly as strings.
		if knowledge.ReviewedOn < b.Version {
			t.Errorf("ReviewedOn %q is before %s base version %q", knowledge.ReviewedOn, b.Product, b.Version)
		}
	}
}

// Claude Code's card cites the official note that added customHeadersHelper
// (changelog 2.1.341), with its source and the day it was read; it is
// knowledge only and adds no capability entry.
func TestClaudeCode_CitesCustomHeadersHelper(t *testing.T) {
	b, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	c, ok := b.SettingsCommand("customHeadersHelper")
	if !ok {
		t.Fatal("customHeadersHelper is not in settings_commands")
	}
	if c.SourceURL != "https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md" {
		t.Errorf("source: got %q", c.SourceURL)
	}
	for _, want := range []string{"2.1.341", "2026-12-09", "read 2026-12-18"} {
		if !strings.Contains(c.Verified, want) {
			t.Errorf("verified does not carry %q: %q", want, c.Verified)
		}
	}
	if _, ok := b.Entry("customHeadersHelper"); ok {
		t.Error("customHeadersHelper must not be a capability entry")
	}
}
