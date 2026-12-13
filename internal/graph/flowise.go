package graph

import (
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/platform"
)

// ServiceFlowise is the service of the key that opens the credentials
// Flowise stores: a credential of class high, because it opens all of them
// at once.
const ServiceFlowise = "flowise"

// AddFlowise adds the key to Flowise's credentials as a credential known by
// where it is (its path, never its value), when the key file and the
// database it opens are both in Flowise's folder. It is the same mechanism
// as a wallet folder's and as Paperclip's master.key: nothing is opened,
// the path fingerprint hashes the file's path, the owner and mode come from
// its metadata, and the agents' reaches to it are inferred with every other
// credential's (Infer), so it is added before. A key without the database
// opens nothing on this computer and is not added.
func AddFlowise(f Fragment, fw platform.FlowiseFolder, salt []byte, now time.Time) Fragment {
	if !fw.KeyAndData() || fw.KeyPath == "" || len(salt) < minSaltLen {
		return f
	}
	fp := PathFingerprint(salt, fw.KeyPath)
	id := "cred_" + keyHash(fp)
	for _, n := range f.Nodes {
		if n.ID == id {
			return f
		}
	}
	f.Nodes = append(f.Nodes, Node{
		ID: id, Kind: KindCredential, Type: CredentialGenericSecret, Service: ServiceFlowise,
		Locations: []string{fw.KeyPath}, DiscoveredAt: now.UTC().Format(time.RFC3339),
		IdentifiedBy: IdentifiedByPath, PathFingerprint: fp, FileOwner: ownerOr(fw.KeyOwner), FileMode: fw.KeyMode,
	})
	return f
}

// AddFlowiseKeyNode appends a file resource node for Flowise's folder when
// it holds the database and the key together, marked FlowiseKey so the
// rules layer emits flowise_key_with_data. folderPath is the folder as
// found; it is never a key value. It is a no-op on an empty path; on an
// existing node it only sets the mark.
func AddFlowiseKeyNode(g *Graph, folderPath string, discoveredAt time.Time) {
	if g == nil || strings.TrimSpace(folderPath) == "" {
		return
	}
	id := fileResourceID(folderPath)
	for i, n := range g.Nodes {
		if n.ID == id {
			g.Nodes[i].FlowiseKey = true
			return
		}
	}
	g.Nodes = append(g.Nodes, Node{
		ID: id, Kind: KindResource, Type: ResourceFile, Path: folderPath,
		DiscoveredAt: discoveredAt.UTC().Format(time.RFC3339), FlowiseKey: true,
	})
}
