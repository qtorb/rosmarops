package guard

import (
	"reflect"
	"sort"

	"github.com/qtorb/rosmarops/internal/rules"
)

// What RosmarOps offers for a finding that has a fix recipe.
const (
	// OfferFix: making the change makes the finding go away. Only this one
	// is «Fix it», and only this one counts as fixable.
	OfferFix = "fix"
	// OfferReduce: making the change lowers the exposure, but the finding
	// stays. It is offered under another name and never counted as fixable.
	OfferReduce = "reduce"
	// OfferApplied: the file already holds everything the recipe would
	// write. There is nothing to press.
	OfferApplied = "applied"
)

// Offer is the plan of a finding's recipe and what applying it would do.
type Offer struct {
	Plan Plan
	Kind string
}

// CanApply reports whether the offer has a button: there is a change to
// make.
func (o Offer) CanApply() bool { return o.Kind == OfferFix || o.Kind == OfferReduce }

// OfferFor is what RosmarOps offers for finding f: its plan (PlanFor) and
// whether the change is already in the file, removes the finding, or only
// lowers the exposure. It reads the recipe's file and writes nothing.
//
// A file that cannot be read or checked is not taken as already changed: the
// offer stays, and pressing it says why nothing can be done.
func OfferFor(f rules.Finding, home string, env Env) (Offer, error) {
	p, err := PlanFor(f, home, env)
	if err != nil {
		return Offer{}, err
	}
	o := Offer{Plan: p, Kind: OfferReduce}
	if p.Removes {
		o.Kind = OfferFix
	}
	if pp, err := Prepare(p); err == nil && pp.none {
		o.Kind = OfferApplied
	}
	return o, nil
}

// SameChange reports whether two plans make the very same change: the same
// file, the same key and the same value (for a list key, the same entries).
func SameChange(a, b Plan) bool {
	if a.Path != b.Path || a.Change.Key != b.Change.Key || a.Change.From != b.Change.From {
		return false
	}
	if !reflect.DeepEqual(a.Change.Value, b.Change.Value) {
		return false
	}
	ar, br := append([]string(nil), a.Change.Rules...), append([]string(nil), b.Change.Rules...)
	sort.Strings(ar)
	sort.Strings(br)
	return reflect.DeepEqual(ar, br)
}
