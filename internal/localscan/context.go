package localscan

// Context is what the system says about the network and the computer before
// anything is sent. Reading it sends nothing.
type Context struct {
	// Public: Windows marks this network as public, or the profile cannot be
	// read (taken as public, so that an unknown network is never scanned).
	Public bool
	// ProfileKnown: the system has a network profile this check reads
	// (Windows); elsewhere there is none and Public is false.
	ProfileKnown bool
	// Organisation lists why the computer looks like an organisation's:
	// "domain", "mdm", "dns_suffix" or "directory". Empty for a computer
	// that does not.
	Organisation []string
}

// Look reads the network's profile and the signs that the computer belongs
// to an organisation.
func Look(n Network) Context { return look(n) }
