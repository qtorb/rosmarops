package knowledge

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
)

// MCPCatalogVersion is the version of the embedded MCP catalog (mcp_catalog.json,
// AP-10 Anexo 1, BV-117/BV-121).
const MCPCatalogVersion = "2026-12-14"

//go:embed mcp_catalog.json
var mcpCatalogJSON []byte

// MCP catalog categories (AP-10 Anexo 1, «Gravedad y peso»).
const (
	CategoryMoney          = "money"
	CategoryInfrastructure = "infrastructure"
	CategoryDatabase       = "database"
	CategoryMessaging      = "messaging"
	CategoryEmailDrafts    = "email_drafts"
	CategoryCodeRepo       = "code_repo"
	CategoryCloudDocs      = "cloud_docs"
	CategoryCalendar       = "calendar"
	CategoryIssueTracker   = "issue_tracker"
	CategoryCRM            = "crm"
)

// AllMCPCategories lists every catalog category, in the order of the annex.
var AllMCPCategories = []string{
	CategoryMoney, CategoryInfrastructure, CategoryDatabase, CategoryMessaging,
	CategoryEmailDrafts, CategoryCodeRepo, CategoryCloudDocs, CategoryCalendar,
	CategoryIssueTracker, CategoryCRM,
}

var mcpCategorySet = func() map[string]bool {
	m := make(map[string]bool, len(AllMCPCategories))
	for _, c := range AllMCPCategories {
		m[c] = true
	}
	return m
}()

// MCPCatalogEntry is one known MCP server that acts outside the machine.
// Recognition data (remote_urls, packages, images, url_suffix) and read-only /
// sandbox exclusions are applied by the graph; the category and vendor_note
// drive the rule and its texts.
type MCPCatalogEntry struct {
	ID          string   `json:"id"`
	Service     string   `json:"service"`
	Category    string   `json:"category"`
	Writes      bool     `json:"writes"`
	RemoteURLs  []string `json:"remote_urls,omitempty"`
	Packages    []string `json:"packages,omitempty"`
	Images      []string `json:"images,omitempty"`
	URLSuffix   string   `json:"url_suffix,omitempty"`
	SandboxURLs []string `json:"sandbox_urls,omitempty"`
	VendorNote  bool     `json:"vendor_note,omitempty"`
	DocsURL     string   `json:"docs_url,omitempty"`
	Verified    string   `json:"verified"`

	// BringsOutsideText marks a server whose tools bring the agent text that
	// someone else wrote: web pages, searches, a browser, mail, issues or
	// chat messages. Source is the maker's own code or documentation that
	// says so, with the version read. It only feeds the report's «Where text
	// reaches it from» table: it is not a finding and has no weight.
	BringsOutsideText bool   `json:"brings_outside_text,omitempty"`
	Source            string `json:"source,omitempty"`
	// Archived, on an outside-text entry, marks a server its maker no longer
	// maintains. It is still marked: it brings the same text.
	Archived bool `json:"archived,omitempty"`
}

// MCPCatalog is the embedded catalog of known MCP servers (BV-117/BV-121).
type MCPCatalog struct {
	Version string            `json:"version"`
	Note    string            `json:"note"`
	Entries []MCPCatalogEntry `json:"entries"`
	// OutsideText are the servers that bring outside text and do not act
	// outside the machine, so they are not entries: they have no category
	// and never give mcp_external_action. Every one brings outside text.
	OutsideText []MCPCatalogEntry `json:"outside_text"`
}

// LoadMCPCatalog decodes the embedded catalog, strictly (an unknown field is an
// error), and checks its version and every entry.
func LoadMCPCatalog() (MCPCatalog, error) {
	dec := json.NewDecoder(bytes.NewReader(mcpCatalogJSON))
	dec.DisallowUnknownFields()
	var c MCPCatalog
	if err := dec.Decode(&c); err != nil {
		return MCPCatalog{}, fmt.Errorf("decode mcp_catalog.json: %w", err)
	}
	if c.Version != MCPCatalogVersion {
		return MCPCatalog{}, fmt.Errorf("mcp_catalog.json version %q, want %q", c.Version, MCPCatalogVersion)
	}
	seen := map[string]bool{}
	for i, e := range c.Entries {
		switch {
		case e.ID == "" || e.Service == "" || e.Verified == "":
			return MCPCatalog{}, fmt.Errorf("mcp catalog entry %d has an empty field", i)
		case !mcpCategorySet[e.Category]:
			return MCPCatalog{}, fmt.Errorf("mcp catalog entry %s: unknown category %q", e.ID, e.Category)
		case len(e.RemoteURLs) == 0 && len(e.Packages) == 0 && len(e.Images) == 0 && e.URLSuffix == "":
			return MCPCatalog{}, fmt.Errorf("mcp catalog entry %s: no way to recognise it", e.ID)
		case seen[e.ID]:
			return MCPCatalog{}, fmt.Errorf("duplicate mcp catalog id %q", e.ID)
		case e.BringsOutsideText && e.Source == "":
			return MCPCatalog{}, fmt.Errorf("mcp catalog entry %s: brings outside text without a source", e.ID)
		case e.Archived:
			return MCPCatalog{}, fmt.Errorf("mcp catalog entry %s: archived is for outside_text entries", e.ID)
		}
		seen[e.ID] = true
	}
	for i, e := range c.OutsideText {
		switch {
		case e.ID == "" || e.Service == "" || e.Verified == "" || e.Source == "":
			return MCPCatalog{}, fmt.Errorf("mcp catalog outside_text entry %d has an empty field", i)
		case e.Category != "" || e.Writes || e.VendorNote || len(e.SandboxURLs) > 0:
			return MCPCatalog{}, fmt.Errorf("mcp catalog outside_text entry %s: only recognition, source and archived apply", e.ID)
		case !e.BringsOutsideText:
			return MCPCatalog{}, fmt.Errorf("mcp catalog outside_text entry %s: brings_outside_text must be true", e.ID)
		case len(e.RemoteURLs) == 0 && len(e.Packages) == 0 && len(e.Images) == 0 && e.URLSuffix == "":
			return MCPCatalog{}, fmt.Errorf("mcp catalog outside_text entry %s: no way to recognise it", e.ID)
		case seen[e.ID]:
			return MCPCatalog{}, fmt.Errorf("duplicate mcp catalog id %q", e.ID)
		}
		seen[e.ID] = true
	}
	return c, nil
}
