// Package wallets finds the folders of desktop wallets: Bitcoin
// Core, Geth, Electrum, Solana CLI, Foundry and Hardhat's keystore. It only
// asks the system whether each folder exists (os.Stat) and for its owner and
// permission bits. It never opens, lists or reads anything inside a folder,
// and it connects to nothing: whether a wallet holds a key, a balance or a
// password is not known and not looked for.
package wallets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/platform"
)

// Scan returns the folders of dirs that exist and are folders, in order. A
// folder the system cannot stat for another reason than not existing is an
// error, and the scan goes on.
func Scan(dirs []agentdirs.WalletDir) ([]platform.WalletFolder, []error) {
	var out []platform.WalletFolder
	var errs []error
	seen := map[string]bool{}
	for _, d := range dirs {
		if d.Path == "" || seen[d.Path] {
			continue
		}
		seen[d.Path] = true
		// Stat follows a link, as the wallet and an agent do.
		info, err := os.Stat(d.Path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("stat %s: %w", d.Path, err))
			continue
		}
		if !info.IsDir() {
			continue
		}
		mode, owner := modeOwner(info)
		out = append(out, platform.WalletFolder{Wallet: d.Wallet, Path: d.Path, Owner: owner, Mode: mode})
	}
	return out, errs
}
