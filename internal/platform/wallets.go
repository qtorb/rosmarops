package platform

// WalletFolder is a desktop wallet's folder that exists: which
// wallet, where, and its owner and permission bits from its metadata. Only
// that the folder is there is known: no file in it is opened, listed or
// read, so nothing says whether it holds a key, a balance or a password.
type WalletFolder struct {
	// Wallet is the wallet's code (agentdirs.WalletBitcoinCore, …).
	Wallet string
	// Path is the folder, as the wallet's documentation places it.
	Path string
	// Owner is graph.OwnerCurrentUser, OwnerOtherUser or OwnerUnknown.
	Owner string
	// Mode is the folder's permission bits in octal where the system has
	// Unix permissions, empty on Windows.
	Mode string
}
