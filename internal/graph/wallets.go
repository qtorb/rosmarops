package graph

import (
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/platform"
)

// AddWallets adds one credential per desktop wallet folder that exists:
// a private key identified by its path (the folder), class high,
// marked Wallet. Like a credential file found by where it is, it is never
// opened: the path fingerprint hashes the folder's path, the owner and mode
// come from its metadata. The agents' reaches edges to it are inferred with
// every other credential's (Infer), so it is added before.
func AddWallets(f Fragment, folders []platform.WalletFolder, salt []byte, now time.Time) Fragment {
	if len(folders) == 0 || len(salt) < minSaltLen {
		return f
	}
	seen := now.UTC().Format(time.RFC3339)
	have := map[string]bool{}
	for _, n := range f.Nodes {
		have[n.ID] = true
	}
	for _, w := range folders {
		fp := PathFingerprint(salt, w.Path)
		id := "cred_" + keyHash(fp)
		if have[id] {
			continue
		}
		have[id] = true
		f.Nodes = append(f.Nodes, Node{
			ID: id, Kind: KindCredential, Type: CredentialPrivateKey, Service: w.Wallet,
			Locations: []string{w.Path}, DiscoveredAt: seen,
			IdentifiedBy: IdentifiedByPath, PathFingerprint: fp, FileOwner: ownerOr(w.Owner), FileMode: w.Mode,
			Wallet: w.Wallet,
		})
	}
	return f
}

// WalletChild is what a wallet folder's reach is computed on: a child of the
// folder, in the folder's own separator.
func WalletChild(folder string) string {
	sep := "/"
	if isWindowsPath(folder) {
		sep = `\`
	}
	return strings.TrimRight(folder, `/\`) + sep + "*"
}
