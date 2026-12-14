package trust_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
)

// Remote MCP servers in Codex: RosmarOps reads the url of a
// [mcp_servers.<id>] entry without a command, so a remote server in Codex gets
// the same checks as in Claude Code and Cursor: its origin and sends_to edge,
// the catalog of external services, and its http_headers as the credentials it
// receives. The full address and the header values stay in memory: neither
// reaches the graph nor the report.

const (
	codexURLPath  = "pathSECRETcodex1234"
	codexURLQuery = "qrySECRETcodex1234"
	// A fake GitHub token in an http_headers value, classified by its prefix.
	codexHeaderToken = "ghp_FAKEcodexHEADERfakeCODEXheader0123"
)

// codexRemoteConfig is the user config.toml: a catalog server by url, a
// private remote server with a secret path, query and header, a local bridge
// to a catalog address (unchanged), and an entry with both a command and a url,
// which Codex refuses as a stdio server with a url.
const codexRemoteConfig = `[mcp_servers.stripe]
url = "https://mcp.stripe.com"
[mcp_servers.private]
url = "https://mcp.private.example.org/` + codexURLPath + `?key=` + codexURLQuery + `"
http_headers = { Authorization = "Bearer ` + codexHeaderToken + `" }
[mcp_servers.bridge]
command = "npx"
args = ["-y", "mcp-remote", "https://mcp.linear.app/mcp"]
[mcp_servers.both]
command = "npx"
args = ["-y", "some-server"]
url = "https://mcp.stripe.com"
`

// codexRemoteServers reads codexRemoteConfig through the real Codex reader and
// returns its user layer's servers.
func codexRemoteServers(t *testing.T) []platform.CodexMCPServer {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(codexRemoteConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	noEnv := func(string) (string, bool) { return "", false }
	scan := windows.ReadCodex(home, noEnv, nil, "")
	for _, l := range scan.Layers {
		if l.Kind == platform.CodexLayerUser {
			if l.Status != platform.MCPSourceRead {
				t.Fatalf("user config not read: %+v", l)
			}
			return l.MCP
		}
	}
	t.Fatal("no user layer")
	return nil
}

func TestCodexRemoteMCPServers(t *testing.T) {
	read := codexRemoteServers(t)
	byID := map[string]platform.CodexMCPServer{}
	for _, s := range read {
		byID[s.ID] = s
	}
	if byID["stripe"].URL != "https://mcp.stripe.com" || byID["bridge"].URL != "" || byID["both"].URL != "" {
		t.Fatalf("url read: stripe=%q bridge=%q both=%q (only an entry without a command has a url)",
			byID["stripe"].URL, byID["bridge"].URL, byID["both"].URL)
	}

	// The reference computer's Codex with these servers in its user config.
	scan := platform.CodexScan{
		ConfigDir: fcCodexDir, Exists: true,
		Layers: []platform.CodexLayer{{Kind: platform.CodexLayerUser, Path: fcCodexCfg, Status: platform.MCPSourceRead, MCP: read}},
	}
	servers := graph.CodexMCPServers(scan)
	transport := map[string]string{}
	for _, s := range servers {
		transport[s.Name] = s.Transport
	}
	if transport["stripe"] != "http" || transport["private"] != "http" || transport["bridge"] != "" || transport["both"] != "" {
		t.Errorf("transport %v: http only for the entries with a url and no command", transport)
	}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP:      platform.MCPScan{Servers: servers},
		Settings: settings,
		Codex:    scan,
	})
	v := r2BuildV2(t, &g, &settings, func(in *report.V2Input) { in.Codex = scan })

	names := map[string]graph.Node{}
	for _, n := range g.Nodes {
		if n.Kind == graph.KindAgent && n.Type == graph.AgentMCPServer {
			names[n.Name] = n
		}
	}
	for name, want := range map[string]string{"stripe": "stripe", "bridge": "linear"} {
		ea := names[name].ExternalAction
		if ea == nil || ea.ID != want {
			t.Errorf("%s: catalog match %+v, want %s", name, ea, want)
		}
	}
	if ea := names["both"].ExternalAction; ea != nil {
		t.Errorf("both: matched %+v; Codex runs it as a stdio server, its url is not read", ea)
	}
	if ea := names["private"].ExternalAction; ea != nil {
		t.Errorf("private: matched %+v, want none", ea)
	}
	sendsTo := map[string]string{}
	for _, e := range g.Edges {
		if e.Type == graph.EdgeSendsTo {
			sendsTo[e.From] = e.To
		}
	}
	for _, name := range []string{"stripe", "private"} {
		if sendsTo[names[name].ID] == "" {
			t.Errorf("%s: no sends_to edge to its origin", name)
		}
	}
	receives := false
	for _, e := range g.Edges {
		if e.Type == graph.EdgeReceives && e.To == names["private"].ID {
			receives = true
		}
	}
	if !receives {
		t.Error("private: the token in http_headers is not a credential the server receives")
	}
	var found bool
	for _, f := range v.Findings {
		if f.Rule != "mcp_external_action" {
			continue
		}
		for _, n := range f.Evidence.Nodes {
			if n == names["stripe"].ID {
				found = true
			}
		}
	}
	if !found {
		t.Error("no mcp_external_action finding for Stripe in Codex")
	}

	enc, err := graph.Encode(g)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	for which, out := range map[string]string{"graph": string(enc), "report": string(rep)} {
		for _, f := range []string{codexURLPath, codexURLQuery, "key=", codexHeaderToken, codexHeaderToken[4 : len(codexHeaderToken)-4]} {
			if strings.Contains(out, f) {
				t.Errorf("the %s carries %q", which, f)
			}
		}
	}
	// The graph keeps the origin: the address was read, so the check above is
	// not vacuous.
	if !strings.Contains(string(enc), "mcp.private.example.org") {
		t.Error("the graph lacks the origin's host: the url was not read")
	}
}
