package main

import (
	"fmt"
	"os"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
)

// linkFindingFlag is the hidden flag of `rosmarops findings` a link becomes:
// the finding the window opens on.
const linkFindingFlag = "finding"

// linkArgs turns the command line of a «Fix it» link into the command it opens:
// `rosmarops findings --finding <id>`. ok is false unless the link is the only
// argument and has the exact form rosmarops://fix/<finding id> (the report's
// «Scan my network» link is scanLinkArgs). Nothing of the
// link but the id reaches the program, and the id only chooses which finding
// the window shows: the change is always worked out from the last review.
func linkArgs(args []string) ([]string, bool) {
	if len(args) != 1 {
		return nil, false
	}
	id, ok := guard.ParseLink(args[0])
	if !ok {
		return nil, false
	}
	return []string{"findings", "--" + linkFindingFlag, id}, true
}

// The hidden flags of `rosmarops findings` a Workspace link to accept or
// dismiss a problem becomes: the problem the confirmation window opens on.
const (
	linkAcceptFlag  = "accept"
	linkDismissFlag = "dismiss"
)

// problemLinkArgs turns the command line of an accept or dismiss link into
// the command it opens: `rosmarops findings --accept <problem id>` or
// `--dismiss <problem id>`. ok is false unless the link is the only argument
// and has the exact form. Nothing of the link but the id reaches the
// program, and the id only chooses which problem the confirmation shows:
// the notices it covers are worked out from the latest review.
func problemLinkArgs(args []string) ([]string, bool) {
	if len(args) != 1 {
		return nil, false
	}
	action, id, ok := guard.ParseProblemLink(args[0])
	if !ok {
		return nil, false
	}
	flag := linkAcceptFlag
	if action == guard.ProblemDismiss {
		flag = linkDismissFlag
	}
	return []string{"findings", "--" + flag, id}, true
}

// refuseLink says that a link was not one RosmarOps opens, and does nothing
// else: it reads no file and writes none.
func refuseLink() {
	cat, err := catalog.Load(systemLang())
	if err != nil {
		cat, _ = catalog.Load(catalog.DefaultLang)
	}
	fmt.Fprintln(os.Stdout, cat.Text("guard.link.invalid", nil))
	pauseOwnConsole(cat)
}

// pauseOwnConsole waits for Enter when the console is the program's own (a
// link opened from the browser gets a console of its own on Windows), so the
// person can read what it says before it closes.
func pauseOwnConsole(cat catalog.Catalog) {
	if ownConsole() {
		pressEnter(cat)
	}
}

// linkFindingFixable reports whether the findings window can open on finding
// id for a link: the id has the form of a finding id, the finding is in the
// last review and it has a fix recipe (a change to make, or one already
// made, which the window says). Only then does the window open; it
// reads the review and writes nothing.
func linkFindingFixable(lang, cfgPath, id string) bool {
	if !guard.IsFindingID(id) {
		return false
	}
	o, ok := dismissOfferHook(lang, cfgPath, false)
	if !ok || o.fix == nil {
		return false
	}
	if !o.fix.known(id) {
		return false
	}
	for _, c := range o.cards {
		if c.ID == id {
			return true
		}
	}
	return false
}
