package knowledge

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// MCPCatalogVersion is the version of the embedded MCP catalog (mcp_catalog.json,
// AP-10 Anexo 1, BV-117/BV-121).
const MCPCatalogVersion = "2026-12-12"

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
	CategoryHome           = "home"
)

// AllMCPCategories lists every catalog category, in the order of the annex.
var AllMCPCategories = []string{
	CategoryMoney, CategoryInfrastructure, CategoryDatabase, CategoryMessaging,
	CategoryEmailDrafts, CategoryCodeRepo, CategoryCloudDocs, CategoryCalendar,
	CategoryIssueTracker, CategoryCRM, CategoryHome,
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
	ID         string   `json:"id"`
	Service    string   `json:"service"`
	Category   string   `json:"category"`
	Writes     bool     `json:"writes"`
	RemoteURLs []string `json:"remote_urls,omitempty"`
	Packages   []string `json:"packages,omitempty"`
	Images     []string `json:"images,omitempty"`
	URLSuffix  string   `json:"url_suffix,omitempty"`
	// URLSignals recognise a server whose address is the person's own (a
	// self-hosted service), so no exact URL can be listed: any one signal
	// is enough.
	URLSignals  []MCPURLSignal `json:"url_signals,omitempty"`
	SandboxURLs []string       `json:"sandbox_urls,omitempty"`
	VendorNote  bool           `json:"vendor_note,omitempty"`
	DocsURL     string         `json:"docs_url,omitempty"`
	Verified    string         `json:"verified"`
}

// MCPURLSignal is one way to recognise a self-hosted server by its URL: a
// path condition (exactly one of Path or PathPrefix) and, optionally, a host
// condition. A path prefix names a folder and matches it and anything inside
// it (/api/mcp/ matches /api/mcp and /api/mcp/assist, never /api/mcpx). With Ports, Hosts or HostSuffixes set, the URL must also have
// one of those ports, one of those hosts, or a host ending in one of those
// suffixes; without them, the path alone is enough. Hosts and suffixes are
// lowercase; a suffix starts with a dot, so it never matches a host that
// only ends in the same letters.
type MCPURLSignal struct {
	Path         string   `json:"path,omitempty"`
	PathPrefix   string   `json:"path_prefix,omitempty"`
	Ports        []string `json:"ports,omitempty"`
	Hosts        []string `json:"hosts,omitempty"`
	HostSuffixes []string `json:"host_suffixes,omitempty"`
	// Limited, when set, says the address reaches only part of the service;
	// the finding still shows and its evidence says which part. The only
	// value is LimitedExposedOnly.
	Limited string `json:"limited,omitempty"`
}

// LimitedExposedOnly: the address reaches only what the person exposed in the
// service (Home Assistant's Assist address: the entities exposed to voice
// assistants).
const LimitedExposedOnly = "exposed_only"

// MCPCatalog is the embedded catalog of known MCP servers (BV-117/BV-121).
type MCPCatalog struct {
	Version string            `json:"version"`
	Note    string            `json:"note"`
	Entries []MCPCatalogEntry `json:"entries"`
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
		case len(e.RemoteURLs) == 0 && len(e.Packages) == 0 && len(e.Images) == 0 && e.URLSuffix == "" && len(e.URLSignals) == 0:
			return MCPCatalog{}, fmt.Errorf("mcp catalog entry %s: no way to recognise it", e.ID)
		case seen[e.ID]:
			return MCPCatalog{}, fmt.Errorf("duplicate mcp catalog id %q", e.ID)
		}
		for j, sig := range e.URLSignals {
			if err := sig.check(); err != nil {
				return MCPCatalog{}, fmt.Errorf("mcp catalog entry %s: url signal %d: %w", e.ID, j, err)
			}
		}
		seen[e.ID] = true
	}
	return c, nil
}

// check rejects a signal that could match more than intended: no path or
// both kinds, a path that is not absolute, a prefix that does not end in a
// slash (it would match /api/mcpx), a port that is not a number, or a host or
// suffix that is not lowercase, empty, or (a suffix) without its leading dot.
func (s MCPURLSignal) check() error {
	switch {
	case (s.Path == "") == (s.PathPrefix == ""):
		return fmt.Errorf("needs exactly one of path or path_prefix")
	case s.Path != "" && !strings.HasPrefix(s.Path, "/"):
		return fmt.Errorf("path %q does not start with /", s.Path)
	case s.PathPrefix != "" && (!strings.HasPrefix(s.PathPrefix, "/") || !strings.HasSuffix(s.PathPrefix, "/") || len(s.PathPrefix) < 3):
		return fmt.Errorf("path_prefix %q must start and end with / and name a folder", s.PathPrefix)
	}
	if s.Limited != "" && s.Limited != LimitedExposedOnly {
		return fmt.Errorf("unknown limited %q", s.Limited)
	}
	for _, p := range s.Ports {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return fmt.Errorf("port %q is not a number", p)
		}
	}
	for _, h := range s.Hosts {
		if h == "" || h != strings.ToLower(h) || strings.ContainsAny(h, "/:@ ") {
			return fmt.Errorf("host %q is not a lowercase host name", h)
		}
	}
	for _, h := range s.HostSuffixes {
		if len(h) < 3 || !strings.HasPrefix(h, ".") || h != strings.ToLower(h) || strings.ContainsAny(h, "/:@ ") {
			return fmt.Errorf("host suffix %q must be lowercase and start with a dot", h)
		}
	}
	return nil
}
