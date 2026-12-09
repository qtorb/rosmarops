package graph

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// Each server of the closed list is recognised, and the same setting gives the
// same store while a different one does not. A key, a password or a token is
// never part of what is compared.
func TestMemoryStore(t *testing.T) {
	salt := []byte("0123456789abcdef0123456789abcdef")
	env := func(kv ...string) []platform.EnvVar {
		var out []platform.EnvVar
		for i := 0; i+1 < len(kv); i += 2 {
			out = append(out, platform.EnvVar{Key: kv[i], Value: secrets.NewSecretValue(kv[i+1])})
		}
		return out
	}
	store := func(s platform.MCPServer) (string, string) {
		server, st, ok := memoryStore(salt, s)
		if !ok {
			return "", ""
		}
		return server, st
	}
	same := func(name string, a, b platform.MCPServer, want bool) {
		t.Helper()
		sa, ka := store(a)
		sb, kb := store(b)
		if sa == "" || sb == "" {
			t.Errorf("%s: not recognised (%q, %q)", name, sa, sb)
			return
		}
		if (ka == kb) != want {
			t.Errorf("%s: same store %v, want %v", name, ka == kb, want)
		}
	}
	npx := func(pkg string, e ...string) platform.MCPServer {
		return platform.MCPServer{Command: "npx", Args: []string{"-y", pkg}, Env: env(e...)}
	}
	uvx := func(args ...string) platform.MCPServer { return platform.MCPServer{Command: "uvx", Args: args} }

	same("memory default", npx("@modelcontextprotocol/server-memory"), npx("@modelcontextprotocol/server-memory@2025.1.1"), true)
	same("memory docker", platform.MCPServer{Command: "docker", Args: []string{"run", "-i", "-e", "MEMORY_FILE_PATH=/d/m.json", "mcp/memory"}},
		npx("@modelcontextprotocol/server-memory", "MEMORY_FILE_PATH", "/d/m.json"), true)
	same("memory files", npx("@modelcontextprotocol/server-memory", "MEMORY_FILE_PATH", "/a"), npx("@modelcontextprotocol/server-memory", "MEMORY_FILE_PATH", "/b"), false)
	same("basic memory", uvx("basic-memory", "mcp"), uvx("basic-memory", "mcp"), true)
	bm := uvx("basic-memory", "mcp")
	bm.Env = env("BASIC_MEMORY_HOME", "/elsewhere")
	same("basic memory homes", uvx("basic-memory", "mcp"), bm, false)
	q := func(e ...string) platform.MCPServer { s := uvx("mcp-server-qdrant"); s.Env = env(e...); return s }
	same("qdrant", q("QDRANT_URL", "http://localhost:6333", "COLLECTION_NAME", "c", "QDRANT_API_KEY", "k1"),
		q("QDRANT_URL", "http://localhost:6333/", "COLLECTION_NAME", "c", "QDRANT_API_KEY", "k2"), true)
	same("qdrant collections", q("QDRANT_LOCAL_PATH", "/q", "COLLECTION_NAME", "a"), q("QDRANT_LOCAL_PATH", "/q", "COLLECTION_NAME", "b"), false)
	if s, _ := store(q("COLLECTION_NAME", "c")); s != "" {
		t.Error("qdrant without a URL or a path: recognised")
	}
	neo := func(args []string, e ...string) platform.MCPServer {
		s := uvx(append([]string{"mcp-neo4j-memory"}, args...)...)
		s.Env = env(e...)
		return s
	}
	same("neo4j flag and variable", neo([]string{"--db-url", "bolt://u:pw1@db:7687"}), neo(nil, "NEO4J_URL", "bolt://db:7687", "NEO4J_PASSWORD", "pw2"), true)
	same("neo4j default", neo(nil), platform.MCPServer{Command: "docker", Args: []string{"run", "mcp/neo4j-memory"}}, true)
	same("neo4j hosts", neo([]string{"--db-url=bolt://a:7687"}), neo([]string{"--db-url=bolt://b:7687"}), false)
	url := func(u string) platform.MCPServer { return platform.MCPServer{URL: u} }
	same("openmemory clients", url("http://localhost:8765/mcp/claude/sse/me"), url("http://127.0.0.1:8765/mcp/cursor/http/me"), true)
	same("openmemory users", url("http://localhost:8765/mcp/claude/sse/me"), url("http://localhost:8765/mcp/claude/sse/you"), false)
	same("supermemory", url("https://mcp.supermemory.ai/mcp"), url("https://mcp.supermemory.ai/mcp?key=other"), true)
	same("zep", url("https://api.getzep.com/mcp"), url("https://api.getzep.com/mcp"), true)
	if s, _ := store(npx("@modelcontextprotocol/server-filesystem")); s != "" {
		t.Error("a server outside the list: recognised")
	}
	if s, _ := store(url("https://example.com/mcp")); s != "" {
		t.Error("a URL outside the list: recognised")
	}
	if !MemoryServerRemote[MemoryServerSupermemory] || !MemoryServerRemote[MemoryServerZep] || MemoryServerRemote[MemoryServerOpenMemory] {
		t.Error("remote services")
	}
}
