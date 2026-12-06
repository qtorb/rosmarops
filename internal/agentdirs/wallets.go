package agentdirs

import "path/filepath"

// Wallet codes: desktop wallets whose folder has a fixed,
// documented place. The report names them (Bitcoin Core, Geth, …).
const (
	WalletBitcoinCore = "bitcoin_core"
	WalletGeth        = "geth"
	WalletElectrum    = "electrum"
	WalletSolanaCLI   = "solana_cli"
	WalletFoundry     = "foundry"
	WalletHardhat     = "hardhat"
)

// WalletDir is a place where a wallet keeps its folder.
type WalletDir struct {
	Wallet, Path string
}

// WalletDirs are the folders the six wallets keep by default on this
// layout, as each project's own code places them (read in December 2026):
//   - Bitcoin Core: %LOCALAPPDATA%\Bitcoin, ~/Library/Application
//     Support/Bitcoin, ~/.bitcoin (bitcoin/bitcoin doc/files.md);
//   - Geth: %LOCALAPPDATA%\Ethereum and the older %APPDATA%\Ethereum, which
//     Geth prefers when it is not empty; ~/Library/Ethereum; ~/.ethereum
//     (go-ethereum node/defaults.go). Both Windows folders are candidates:
//     telling whether one is empty would mean listing it;
//   - Electrum: %APPDATA%\Electrum or %LOCALAPPDATA%\Electrum; ~/.electrum
//     on macOS and Linux (electrum/util.py);
//   - Solana CLI: ~/.config/solana on all three, %USERPROFILE%\.config\solana
//     on Windows (agave cli-config/src/config.rs);
//   - Foundry: ~/.foundry/keystores on all three (foundry crates/config);
//   - Hardhat's keystore: %APPDATA%\hardhat-nodejs\Config,
//     ~/Library/Preferences/hardhat-nodejs, $XDG_CONFIG_HOME/hardhat-nodejs
//     or ~/.config/hardhat-nodejs (hardhat-keystore, env-paths).
//
// The variables that move a wallet's folder (-datadir, ELECTRUMDIR, …) are
// not followed: they live in the command line or the wallet's own files.
func (l Layout) WalletDirs(home string, env Env) []WalletDir {
	solana := filepath.Join(home, ".config", "solana")
	foundry := filepath.Join(home, ".foundry", "keystores")
	switch l {
	case MacOSLayout:
		return []WalletDir{
			{WalletBitcoinCore, filepath.Join(appSupport(home), "Bitcoin")},
			{WalletGeth, filepath.Join(home, "Library", "Ethereum")},
			{WalletElectrum, filepath.Join(home, ".electrum")},
			{WalletSolanaCLI, solana},
			{WalletFoundry, foundry},
			{WalletHardhat, filepath.Join(home, "Library", "Preferences", "hardhat-nodejs")},
		}
	case LinuxLayout:
		return []WalletDir{
			{WalletBitcoinCore, filepath.Join(home, ".bitcoin")},
			{WalletGeth, filepath.Join(home, ".ethereum")},
			{WalletElectrum, filepath.Join(home, ".electrum")},
			{WalletSolanaCLI, solana},
			{WalletFoundry, foundry},
			{WalletHardhat, filepath.Join(xdgConfig(home, env), "hardhat-nodejs")},
		}
	default:
		local, roaming := localAppData(home, env), appData(home, env)
		return []WalletDir{
			{WalletBitcoinCore, filepath.Join(local, "Bitcoin")},
			{WalletGeth, filepath.Join(local, "Ethereum")},
			{WalletGeth, filepath.Join(roaming, "Ethereum")},
			{WalletElectrum, filepath.Join(roaming, "Electrum")},
			{WalletElectrum, filepath.Join(local, "Electrum")},
			{WalletSolanaCLI, solana},
			{WalletFoundry, foundry},
			{WalletHardhat, filepath.Join(roaming, "hardhat-nodejs", "Config")},
		}
	}
}
