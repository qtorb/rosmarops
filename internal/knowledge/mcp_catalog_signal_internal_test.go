package knowledge

import "testing"

// The catalog format is strict: a URL signal that could match more than
// intended is refused when the catalog loads.
func TestMCPURLSignalCheck(t *testing.T) {
	good := []MCPURLSignal{
		{PathPrefix: "/mcp_server/"},
		{Path: "/api/mcp/assist", Limited: LimitedExposedOnly},
		{PathPrefix: "/api/mcp/", Ports: []string{"8123"}, Hosts: []string{"homeassistant.local"}, HostSuffixes: []string{".ui.nabu.casa"}},
	}
	for _, s := range good {
		if err := s.check(); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
	bad := []MCPURLSignal{
		{},
		{Path: "/a", PathPrefix: "/b/"},
		{Path: "api/mcp"},
		{PathPrefix: "/api/mcp"},
		{PathPrefix: "/"},
		{Path: "/api/mcp", Ports: []string{"8l23"}},
		{Path: "/api/mcp", Hosts: []string{"HomeAssistant.local"}},
		{Path: "/api/mcp", Hosts: []string{"a.b:8123"}},
		{Path: "/api/mcp", HostSuffixes: []string{"ui.nabu.casa"}},
		{Path: "/api/mcp", Limited: "partly"},
	}
	for _, s := range bad {
		if err := s.check(); err == nil {
			t.Errorf("%+v: accepted, want refused", s)
		}
	}
}

func TestMCPCatalogLoadsHomeAssistant(t *testing.T) {
	c, err := LoadMCPCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range c.Entries {
		if e.ID == "home_assistant" {
			if e.Category != CategoryHome || len(e.URLSignals) != 4 || len(e.RemoteURLs)+len(e.Packages)+len(e.Images) != 0 || e.URLSuffix != "" {
				t.Errorf("home_assistant entry: %+v", e)
			}
			return
		}
	}
	t.Fatal("no home_assistant entry")
}
