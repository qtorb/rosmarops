package graph

import (
	"strings"

	"github.com/qtorb/rosmarops/internal/hash"
	"github.com/qtorb/rosmarops/internal/platform"
)

// The closed list of memory servers whose store two agents can share: an MCP
// server that keeps what an agent saves and gives it back to any agent that
// connects to the same store. RosmarOps recognises each one by how it is
// started or where it is reached, and says two servers are the same store when
// the setting that chooses the store is the same. Nothing of the store is
// opened. A password, a key or a token is never part of the comparison.
//
// Sources, read in December 2026:
//   - Memory (MCP project): modelcontextprotocol/servers, src/memory/README.md,
//     «Sharing one memory file between clients»; MEMORY_FILE_PATH, the file the
//     server keeps, or its default file when unset.
//   - Basic Memory: basicmachines-co/basic-memory ad3694e, README («several
//     MCP clients»), src/basic_memory/cli/commands/doctor.py (BASIC_MEMORY_HOME);
//     ~/basic-memory when unset.
//   - Qdrant: qdrant.tech/documentation/qdrant-mcp/oss/; QDRANT_URL or
//     QDRANT_LOCAL_PATH, and COLLECTION_NAME.
//   - Neo4j Memory: neo4j-contrib/mcp-neo4j 1c7ad07,
//     servers/mcp-neo4j-memory/src/mcp_neo4j_memory/utils.py: --db-url, else
//     NEO4J_URL, else NEO4J_URI, else bolt://localhost:7687.
//   - OpenMemory (local): mem0ai/mem0 540d23d,
//     openmemory/api/app/mcp_server.py: /mcp/{client_name}/sse/{user_id} and
//     /mcp/{client_name}/http/{user_id} on localhost:8765; the store is the
//     user's, whatever the client's name.
//   - Supermemory: supermemory.ai/docs/supermemory-mcp/setup,
//     https://mcp.supermemory.ai/mcp.
//   - Zep: help.getzep.com (Context MCP Server), https://api.getzep.com/mcp.
const (
	MemoryServerMCPMemory   = "mcp_memory"
	MemoryServerBasicMemory = "basic_memory"
	MemoryServerQdrant      = "qdrant"
	MemoryServerNeo4j       = "neo4j_memory"
	MemoryServerOpenMemory  = "openmemory"
	MemoryServerSupermemory = "supermemory"
	MemoryServerZep         = "zep"
)

// MemoryServerRemote are the memory services reached over the internet: the
// same host does not prove the same account.
var MemoryServerRemote = map[string]bool{MemoryServerSupermemory: true, MemoryServerZep: true}

// memoryDefault stands for a store setting left unset: two servers that both
// leave it unset use the same default store.
const memoryDefault = "\x00default"

// memoryStore is the server's code in the closed list and what chooses its
// store, keyed with salt so the value itself is not kept even in memory; ok is
// false for a server outside the list or one whose store cannot be told.
func memoryStore(salt []byte, srv platform.MCPServer) (server, store string, ok bool) {
	server, material, ok := memoryMaterial(srv)
	if !ok {
		return "", "", false
	}
	return server, "hmac-sha256:" + hash.Keyed(salt, []byte(server+"\x00"+material)), true
}

// memoryMaterial is the comparison material of memoryStore, before keying.
func memoryMaterial(srv platform.MCPServer) (server, material string, ok bool) {
	if srv.URL != "" {
		return memoryRemote(srv.URL)
	}
	switch {
	case packageInInvocation(srv, "@modelcontextprotocol/server-memory") || imageInInvocation(srv, "mcp/memory"):
		return MemoryServerMCPMemory, setting(srv, "MEMORY_FILE_PATH", ""), true
	case packageInInvocation(srv, "basic-memory"):
		return MemoryServerBasicMemory, setting(srv, "BASIC_MEMORY_HOME", ""), true
	case packageInInvocation(srv, "mcp-server-qdrant"):
		where := setting(srv, "QDRANT_URL", "")
		if where == memoryDefault {
			where = setting(srv, "QDRANT_LOCAL_PATH", "")
		} else {
			where = storeURL(where)
		}
		if where == memoryDefault {
			return "", "", false // without one of them the server does not start
		}
		return MemoryServerQdrant, where + "\x00" + setting(srv, "COLLECTION_NAME", ""), true
	case packageInInvocation(srv, "mcp-neo4j-memory") || imageInInvocation(srv, "mcp/neo4j-memory"):
		url := setting(srv, "NEO4J_URL", "--db-url")
		if url == memoryDefault {
			url = setting(srv, "NEO4J_URI", "")
		}
		if url != memoryDefault {
			url = storeURL(url)
		}
		return MemoryServerNeo4j, url, true
	}
	return "", "", false
}

// memoryRemote recognises a memory server reached by URL. Only the host, the
// port and, for OpenMemory, the user of the path are compared: never the
// user:password@ part, the query or a header, where a key would be.
func memoryRemote(raw string) (server, material string, ok bool) {
	u, ok := parseMCPURL(raw)
	if !ok {
		return "", "", false
	}
	switch {
	case u.host == "mcp.supermemory.ai":
		return MemoryServerSupermemory, u.host, true
	case u.host == "api.getzep.com":
		return MemoryServerZep, u.host, true
	case (u.host == "localhost" || u.host == "127.0.0.1" || u.host == "[::1]") && u.port == "8765":
		seg := strings.Split(strings.Trim(u.path, "/"), "/")
		if len(seg) >= 4 && seg[0] == "mcp" && (seg[2] == "sse" || seg[2] == "http") && seg[3] != "" {
			return MemoryServerOpenMemory, "localhost:8765\x00" + seg[3], true
		}
	}
	return "", "", false
}

// storeURL is a database address reduced to what chooses the store: scheme,
// host, port and path, without the user:password@ part or the query.
func storeURL(raw string) string {
	u, ok := parseMCPURL(raw)
	if !ok {
		return strings.TrimSpace(raw)
	}
	out := u.scheme + "://" + u.host
	if u.port != "" {
		out += ":" + u.port
	}
	return out + strings.TrimRight(u.path, "/")
}

// setting is the value of an environment variable of the server, or of flag
// in its arguments (flag value or flag=value), or of the variable passed to a
// container (-e NAME=value, --env NAME=value); memoryDefault when none sets it.
func setting(srv platform.MCPServer, env, flag string) string {
	if flag != "" {
		for i, a := range srv.Args {
			a = strings.TrimSpace(a)
			if a == flag && i+1 < len(srv.Args) {
				return strings.TrimSpace(srv.Args[i+1])
			}
			if v, ok := strings.CutPrefix(a, flag+"="); ok {
				return strings.TrimSpace(v)
			}
		}
	}
	for _, e := range srv.Env {
		if e.Key == env {
			if v := strings.TrimSpace(e.Value.Reveal()); v != "" {
				return v
			}
		}
	}
	for i, a := range srv.Args {
		a = strings.TrimSpace(a)
		var kv string
		switch {
		case (a == "-e" || a == "--env") && i+1 < len(srv.Args):
			kv = strings.TrimSpace(srv.Args[i+1])
		case strings.HasPrefix(a, "--env="):
			kv = a[len("--env="):]
		default:
			continue
		}
		if v, ok := strings.CutPrefix(kv, env+"="); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return memoryDefault
}
