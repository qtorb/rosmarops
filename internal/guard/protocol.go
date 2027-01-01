package guard

import "strings"

// LinkScheme is the scheme of the links a report or the space can carry: to
// open RosmarOps on one finding, or, from the report's empty «My home», to
// open its «Scan my network» window. Windows starts the program with the link as
// its only argument because the Store package declares the scheme in its
// manifest; RosmarOps itself never registers it.
const LinkScheme = "rosmarops"

// linkPrefix is the «Fix it» link: the scheme, the action «fix» and a
// finding id, with nothing before or after.
const linkPrefix = LinkScheme + "://fix/"

// networkScanPrefix is the other form of link RosmarOps accepts: the report's
// button that opens the «Scan my network» window, with the code of the
// latest report and nothing before or after.
const networkScanPrefix = LinkScheme + "://network/scan/"

// The Workspace's links to accept or dismiss a problem: the scheme, the
// action and a problem id, with nothing before or after.
const (
	acceptPrefix  = LinkScheme + "://accept/"
	dismissPrefix = LinkScheme + "://dismiss/"
)

// The actions of a problem link.
const (
	ProblemAccept  = "accept"
	ProblemDismiss = "dismiss"
)

// ParseProblemLink is the action and the problem id of a link
// rosmarops://accept/<id> or rosmarops://dismiss/<id>. ok is false for
// anything else: another action, the prefix in other letter case, a
// trailing slash, a query, a fragment, an escaped character, an id that is
// not a problem id, or anything before or after the link. The link carries
// only the id: it opens the confirmation window on that problem, which
// accepts or dismisses nothing until the person confirms there.
func ParseProblemLink(arg string) (action, id string, ok bool) {
	for _, p := range []struct{ prefix, action string }{{acceptPrefix, ProblemAccept}, {dismissPrefix, ProblemDismiss}} {
		if rest, found := strings.CutPrefix(arg, p.prefix); found && IsProblemID(rest) {
			return p.action, rest, true
		}
	}
	return "", "", false
}

// IsProblemID reports whether s has the form of a problem id (issues[].id
// of the Workspace package): "p_" and 16 lowercase hexadecimal digits.
func IsProblemID(s string) bool {
	if len(s) != 18 || !strings.HasPrefix(s, "p_") {
		return false
	}
	for _, c := range s[2:] {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// RunLink is the space's link that opens RosmarOps's start window: the
// scheme and the action «run», with no code and nothing before or after.
const RunLink = LinkScheme + "://run"

// NetworkScanCodeLen is the length of a scan link's code: 16 lowercase
// hexadecimal digits.
const NetworkScanCodeLen = 16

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

// ParseNetworkScanLink is the code of a link rosmarops://network/scan/<code>,
// where the code is 16 lowercase hexadecimal digits. ok is false for
// anything else: no code, a trailing slash, a query, a fragment, an escaped
// character, a code of another form, the prefix in other letter case, or
// anything before or after the link. The link opens only the «Scan my
// network» window, and only when the code is that of the latest report; it
// never starts a scan.
func ParseNetworkScanLink(arg string) (code string, ok bool) {
	if len(arg) != len(networkScanPrefix)+NetworkScanCodeLen || arg[:len(networkScanPrefix)] != networkScanPrefix {
		return "", false
	}
	code = arg[len(networkScanPrefix):]
	if !IsNetworkScanCode(code) {
		return "", false
	}
	return code, true
}

// IsRunLink reports whether arg is exactly the start window's link
// rosmarops://run. Anything after it (a slash, a code, a query, a fragment),
// anything before it and the prefix in other letter case are refused: the
// link carries no data, and it only opens the start window, which never
// starts a review on its own.
func IsRunLink(arg string) bool {
	return arg == RunLink
}

// IsNetworkScanCode reports whether s has the form of a scan link's code.
func IsNetworkScanCode(s string) bool {
	if len(s) != NetworkScanCodeLen {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// NetworkScanURL is the link of the empty «My home» button for a report's
// code; false when the code does not have the form, so the link never
// carries anything else.
func NetworkScanURL(code string) (string, bool) {
	if !IsNetworkScanCode(code) {
		return "", false
	}
	return networkScanPrefix + code, true
}
