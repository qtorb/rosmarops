package graph

import (
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/platform"
)

// Strix writes the folder it mounts but for its .git; a file outside every
// repository is not reached either.
func TestStrixWritesTheMountButGit(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	scan := platform.StrixScan{ConfigDir: "/home/ana/.strix", Present: true, Config: platform.StrixConfig{Path: "/home/ana/.strix/cli-config.json", Status: platform.MCPSourceMissing}}
	f := FromStrix(scan, []byte("0123456789abcdef0123456789abcdef"), now)
	other := "agent_client_other"
	for _, p := range []string{"/home/ana/src/app/AGENTS.md", "/home/ana/src/app/.git/hooks/pre-commit", "/home/ana/notes/AGENTS.md"} {
		f.Nodes = append(f.Nodes, Node{ID: "res_" + keyHash(p), Kind: KindResource, Type: ResourceAgentInstructions, Path: p, Configures: other})
	}
	g, err := Infer(Graph{Nodes: f.Nodes, Edges: f.Edges}, []string{"/home/ana/src/app"}, "/home/ana")
	if err != nil {
		t.Fatal(err)
	}
	var written []string
	byID := map[string]Node{}
	for _, n := range g.Nodes {
		byID[n.ID] = n
	}
	for _, e := range g.Edges {
		if e.Type == EdgeWritesConfigOf {
			written = append(written, byID[e.To].Path)
		}
	}
	if len(written) != 1 || written[0] != "/home/ana/src/app/AGENTS.md" {
		t.Errorf("writes %v", written)
	}
}

// STRIX_ACTION_APPROVALS false is configured and keeps acting without
// asking; a value Strix does not read as true or false keeps the factory.
func TestStrixApprovalsCapability(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	for v, want := range map[platform.OptBool][3]string{
		platform.OptFalse:  {BasisConfigured, ApprovalAllow, "env.STRIX_ACTION_APPROVALS: false"},
		platform.OptOther:  {BasisProductDefault, ApprovalAllow, ""},
		platform.OptAbsent: {BasisProductDefault, ApprovalAllow, ""},
		platform.OptTrue:   {BasisConfigured, ApprovalAsk, "env.STRIX_ACTION_APPROVALS: true"},
	} {
		scan := platform.StrixScan{ConfigDir: "/home/ana/.strix", Present: true, Config: platform.StrixConfig{Path: "/home/ana/.strix/cli-config.json", Status: platform.MCPSourceRead, Approvals: v}}
		f := FromStrix(scan, []byte("0123456789abcdef0123456789abcdef"), now)
		found := false
		for _, n := range f.Nodes {
			if n.Type == CapPermissionMode {
				found = true
				if got := [3]string{n.Basis, n.Approval, n.Rule}; got != want {
					t.Errorf("%q: %v, want %v", v, got, want)
				}
			}
		}
		if !found {
			t.Errorf("%q: no permission_mode", v)
		}
	}
}
