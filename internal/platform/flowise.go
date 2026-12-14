package platform

// FlowiseFolder is what the program knows about Flowise's folder,
// ~/.flowise, without opening anything in it: whether the folder is there,
// and whether it holds Flowise's database and the file with the key that
// encrypts the credentials stored in that database. The key file is never
// opened, not even to see whether it is empty; only the system's answer to
// «does it exist, and is it a file» is kept, with its owner and permission
// bits.
type FlowiseFolder struct {
	// Present is true when the folder exists.
	Present bool
	// Path is the folder.
	Path string
	// KeyPath is the key file, encryption.key in the folder.
	KeyPath string
	// KeyPresent and DBPresent say whether encryption.key and
	// database.sqlite are regular files in the folder.
	KeyPresent bool
	DBPresent  bool
	// KeyOwner is graph.OwnerCurrentUser, OwnerOtherUser or OwnerUnknown;
	// KeyMode the key file's permission bits in octal where the system has
	// Unix permissions, empty on Windows.
	KeyOwner string
	KeyMode  string
}

// KeyAndData reports the flowise_key_with_data condition: the key and the
// database it opens are in the folder together.
func (f FlowiseFolder) KeyAndData() bool { return f.Present && f.KeyPresent && f.DBPresent }
