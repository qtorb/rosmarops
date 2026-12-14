package graph

import (
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/platform"
)

func TestAddFlowise(t *testing.T) {
	salt := []byte("0123456789abcdef0123")
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	fw := platform.FlowiseFolder{
		Present: true, Path: "/home/me/.flowise", KeyPath: "/home/me/.flowise/encryption.key",
		KeyPresent: true, DBPresent: true, KeyOwner: OwnerCurrentUser, KeyMode: "0600",
	}
	f := AddFlowise(Fragment{}, fw, salt, now)
	if len(f.Nodes) != 1 {
		t.Fatalf("want one credential, got %d", len(f.Nodes))
	}
	n := f.Nodes[0]
	if n.Kind != KindCredential || n.Type != CredentialGenericSecret || n.Service != ServiceFlowise ||
		n.IdentifiedBy != IdentifiedByPath || n.PathFingerprint != PathFingerprint(salt, fw.KeyPath) ||
		len(n.Locations) != 1 || n.Locations[0] != fw.KeyPath || n.FileOwner != OwnerCurrentUser || n.FileMode != "0600" {
		t.Fatalf("credential: %+v", n)
	}
	if again := AddFlowise(f, fw, salt, now); len(again.Nodes) != 1 {
		t.Fatalf("added twice: %d", len(again.Nodes))
	}
	// A key without the database, or no salt, adds nothing.
	noDB := fw
	noDB.DBPresent = false
	if got := AddFlowise(Fragment{}, noDB, salt, now); len(got.Nodes) != 0 {
		t.Fatalf("key without database: %+v", got.Nodes)
	}
	if got := AddFlowise(Fragment{}, fw, nil, now); len(got.Nodes) != 0 {
		t.Fatalf("no salt: %+v", got.Nodes)
	}
}

func TestAddFlowiseKeyNode(t *testing.T) {
	var g Graph
	AddFlowiseKeyNode(&g, "/home/me/.flowise", time.Now())
	if len(g.Nodes) != 1 {
		t.Fatalf("want 1 node, got %d", len(g.Nodes))
	}
	n := g.Nodes[0]
	if !n.FlowiseKey || n.N8NKey || n.Kind != KindResource || n.Type != ResourceFile || n.Path != "/home/me/.flowise" {
		t.Fatalf("node: %+v", n)
	}
	AddFlowiseKeyNode(&g, "/home/me/.flowise", time.Now())
	AddFlowiseKeyNode(&g, " ", time.Now())
	if len(g.Nodes) != 1 {
		t.Fatalf("want still 1 node, got %d", len(g.Nodes))
	}
}
