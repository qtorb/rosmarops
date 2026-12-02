package graph

import (
	"strings"

	"github.com/qtorb/rosmarops/internal/platform"
)

// Archived MCP reference servers (mcp_archived_reference_server). The MCP
// project published reference servers when it launched MCP, then archived 13
// of them: commit d53d6cc of github.com/modelcontextprotocol/servers,
// «Archive unmaintained servers», committed on 29 May 2025. They no longer get
// fixes, security fixes included, and their packages still install. The list
// is fixed here: every version of these packages is archived, so the version
// does not matter. Git (mcp-server-git) left the main branch in the same
// commit but came back and is still maintained, so it is not here; nor are the
// Docker images mcp/<name>, whose current contents could not be checked.
// A server is recognised only when one of npx, bunx, pnpm dlx, uvx or pipx
// run launches the package by name: a local copy of the source code or a
// shell wrapper names no package.

// ArchivedReferenceServer is the archived package an mcp_server launches.
type ArchivedReferenceServer struct {
	Ecosystem string // "npm" or "pypi"
	Package   string // the package's name as published
}

// archivedNPM and archivedPyPI are the 13 archived packages (11 on npm, 2 on
// PyPI), by registry.
var (
	archivedNPM = []string{
		"@modelcontextprotocol/server-aws-kb-retrieval",
		"@modelcontextprotocol/server-brave-search",
		"@modelcontextprotocol/server-everart",
		"@modelcontextprotocol/server-github",
		"@modelcontextprotocol/server-gitlab",
		"@modelcontextprotocol/server-gdrive",
		"@modelcontextprotocol/server-google-maps",
		"@modelcontextprotocol/server-postgres",
		"@modelcontextprotocol/server-puppeteer",
		"@modelcontextprotocol/server-redis",
		"@modelcontextprotocol/server-slack",
	}
	archivedPyPI = []string{"mcp-server-sentry", "mcp-server-sqlite"}
)

// ArchivedReferenceOf reports the archived reference server srv launches by
// package name, ok false for any other server.
func ArchivedReferenceOf(srv platform.MCPServer) (ArchivedReferenceServer, bool) {
	if strings.TrimSpace(srv.Command) == "" {
		return ArchivedReferenceServer{}, false // a remote server: no local launch
	}
	cmd, args := launchArgs(srv)
	var name string
	var ok bool
	ecosystem := "npm"
	switch cmd {
	case "npx", "bunx":
		name, _, ok = launchedSpec(args, npmFlagValue, npmPackageFlags, npmSpec)
	case "pnpm":
		if len(args) > 0 && strings.EqualFold(args[0], "dlx") {
			name, _, ok = launchedSpec(args[1:], npmFlagValue, npmPackageFlags, npmSpec)
		}
	case "uvx":
		ecosystem = "pypi"
		name, _, ok = launchedSpec(args, uvFlagValue, uvPackageFlags, pySpec)
	case "pipx":
		ecosystem = "pypi"
		if len(args) > 0 && strings.EqualFold(args[0], "run") {
			name, _, ok = launchedSpec(args[1:], pipxFlagValue, pipxPackageFlags, pySpec)
		}
	}
	if !ok {
		return ArchivedReferenceServer{}, false
	}
	if ecosystem == "npm" {
		for _, p := range archivedNPM {
			if strings.EqualFold(name, p) {
				return ArchivedReferenceServer{Ecosystem: ecosystem, Package: p}, true
			}
		}
		return ArchivedReferenceServer{}, false
	}
	// PyPI names compare normalised: case and the separators - _ . do not
	// matter (PEP 503).
	norm := func(s string) string {
		return strings.NewReplacer("_", "-", ".", "-").Replace(strings.ToLower(s))
	}
	for _, p := range archivedPyPI {
		if norm(name) == p {
			return ArchivedReferenceServer{Ecosystem: ecosystem, Package: p}, true
		}
	}
	return ArchivedReferenceServer{}, false
}

// MarkArchivedReference sets ArchivedReference on the mcp_server node of every
// server that launches an archived reference server. It mutates g in place.
func MarkArchivedReference(g *Graph, servers []platform.MCPServer) {
	if g == nil {
		return
	}
	byID := make(map[string]int, len(g.Nodes))
	for i, n := range g.Nodes {
		byID[n.ID] = i
	}
	for _, srv := range servers {
		if !srv.LoadsMCP {
			continue
		}
		idx, ok := byID[serverID(srv)]
		if !ok {
			continue
		}
		if a, ok := ArchivedReferenceOf(srv); ok {
			mark := a
			g.Nodes[idx].ArchivedReference = &mark
		}
	}
}
