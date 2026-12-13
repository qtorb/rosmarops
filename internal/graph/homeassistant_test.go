package graph_test

import (
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
)

// A fake JWT, the shape of a Home Assistant access token.
const fakeHAToken = "eyJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJmYWtlSXNzdWVyIn0.ABCDEFGHIJKLMNOPQRSTabcdef"

// haCreds builds the graph of one Cursor server with env and returns its
// credential nodes.
func haCreds(t *testing.T, e []platform.EnvVar, headers []platform.EnvVar) []graph.Node {
	t.Helper()
	scan := sampleScan()
	srv := credServer("cursor", cursorConfig, "homeassistant", e)
	srv.ConfigDir, srv.Scope, srv.Headers = cursorDir, platform.MCPScopeUser, headers
	scan.Servers = []platform.MCPServer{srv}
	f := fromScan(t, scan)
	out, err := graph.Encode(graph.Build(f, testProvenance, scanTime))
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if strings.Contains(string(out), fakeHAToken) || strings.Contains(string(out), "homeassistant.local") {
		t.Error("the graph holds the token or the address")
	}
	return nodesOfKind(f.Nodes, graph.KindCredential)
}

// A JWT read in the same server entry as a Home Assistant address is marked;
// the mark is never written to the graph.
func TestHomeAssistantCredentialMarked(t *testing.T) {
	creds := haCreds(t, env("HA_URL", "http://homeassistant.local:8123", "HA_TOKEN", fakeHAToken), nil)
	if len(creds) != 1 || !creds[0].HomeAssistant {
		t.Fatalf("credentials %+v, want one marked", creds)
	}
	// The address in a header and the token in env still meet.
	creds = haCreds(t, env("HA_TOKEN", fakeHAToken), env("X-HA-Base", "https://abc.ui.nabu.casa"))
	if len(creds) != 1 || !creds[0].HomeAssistant {
		t.Errorf("header address: %+v", creds)
	}
}

// Without the address, or with a token that is not a JWT, nothing is marked.
func TestHomeAssistantCredentialNotMarked(t *testing.T) {
	creds := haCreds(t, env("API_URL", "https://example.com", "API_TOKEN", fakeHAToken), nil)
	if len(creds) != 1 || creds[0].HomeAssistant {
		t.Errorf("no address: %+v", creds)
	}
	creds = haCreds(t, env("HA_URL", "http://homeassistant.local:8123", "GITHUB_TOKEN", fakeGitHubPAT), nil)
	if len(creds) != 1 || creds[0].HomeAssistant {
		t.Errorf("not a JWT: %+v", creds)
	}
}

// A server's config that names the variable its token comes from keeps the
// name on its node, in memory only.
func TestHomeAssistantTokenVars(t *testing.T) {
	scan := sampleScan()
	srv := credServer("cursor", cursorConfig, "ha", nil)
	srv.Command, srv.URL, srv.Transport = "", "http://homeassistant.local:8123/api/mcp", "http"
	srv.ConfigDir, srv.Scope = cursorDir, platform.MCPScopeUser
	srv.Headers = env("Authorization", "Bearer ${env:HA_TOKEN}")
	scan.Servers = []platform.MCPServer{srv}
	f := fromScan(t, scan)
	for _, n := range f.Nodes {
		if n.Type == graph.AgentMCPServer {
			if len(n.TokenVars) != 1 || n.TokenVars[0] != "HA_TOKEN" {
				t.Errorf("token vars %v", n.TokenVars)
			}
			return
		}
	}
	t.Error("no server node")
}
