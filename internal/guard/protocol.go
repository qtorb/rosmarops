package guard

import "strings"

// LinkScheme is the scheme of the link a report or the space can carry to
// open RosmarOps on one finding. Windows starts the program with the link as
// its only argument because the Store package declares the scheme in its
// manifest; RosmarOps itself never registers it.
const LinkScheme = "rosmarops"

// linkPrefix is the only form of link RosmarOps accepts: the scheme, the
// action «fix» and a finding id, with nothing before or after.
const linkPrefix = LinkScheme + "://fix/"

// IsLink reports whether a command-line argument is meant as a RosmarOps link
// (it starts with the scheme), valid or not: such an argument is never read as
// a command.
func IsLink(arg string) bool {
	return len(arg) > len(LinkScheme) && strings.EqualFold(arg[:len(LinkScheme)+1], LinkScheme+":")
}

// ParseLink is the finding id of a link rosmarops://fix/<id>. ok is false for
// anything else: another action, a path, a query, a fragment, a trailing
// slash, an escaped character or an id that is not a finding id. The link
// carries only the id: what to change is always worked out by the program
// from its own last review.
func ParseLink(arg string) (id string, ok bool) {
	if len(arg) <= len(linkPrefix) || !strings.EqualFold(arg[:len(linkPrefix)], linkPrefix) {
		return "", false
	}
	id = arg[len(linkPrefix):]
	if !IsFindingID(id) {
		return "", false
	}
	return id, true
}

// IsFindingID reports whether s has the form of a finding id: "f_" and 16
// lowercase hexadecimal digits (rules.findingID).
func IsFindingID(s string) bool {
	if len(s) != 18 || !strings.HasPrefix(s, "f_") {
		return false
	}
	for _, c := range s[2:] {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
