package main

import (
	"reflect"
	"testing"

	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
)

func TestLinkArgs(t *testing.T) {
	const id = "f_0123456789abcdef"
	got, ok := linkArgs([]string{"rosmarops://fix/" + id})
	if !ok || !reflect.DeepEqual(got, []string{"findings", "--finding", id}) {
		t.Errorf("linkArgs = %v, %v", got, ok)
	}
	for _, args := range [][]string{
		{"rosmarops://fix/" + id, "--undo"},
		{"rosmarops://fix/" + id + "/"},
		{"rosmarops://run"},
		{"rosmarops://fix/x --lang en"},
		{},
	} {
		if got, ok := linkArgs(args); ok {
			t.Errorf("linkArgs(%q) = %v, want refused", args, got)
		}
	}
}

// TestLinkFindingFixable: the window opens from a link only on a finding of
// the last review that has a fix recipe.
func TestLinkFindingFixable(t *testing.T) {
	const fixable, plain, gone = "f_00000000000000aa", "f_00000000000000bb", "f_00000000000000cc"
	prev := dismissOfferHook
	defer func() { dismissOfferHook = prev }()
	offered := true
	dismissOfferHook = func(_, _ string, onlyIfNew bool) (dismissOffer, bool) {
		if onlyIfNew {
			t.Error("a link must not depend on new findings")
		}
		return dismissOffer{
			cards: []report.FindingCard{{ID: fixable}, {ID: plain}},
			fix:   &fixOffer{plans: map[string]guard.Plan{fixable: {FindingID: fixable}}},
		}, offered
	}
	for id, want := range map[string]bool{fixable: true, plain: false, gone: false, "settings.json": false, "": false} {
		if got := linkFindingFixable("en", "", id); got != want {
			t.Errorf("linkFindingFixable(%q) = %v, want %v", id, got, want)
		}
	}
	offered = false // no review, or nothing to show
	if linkFindingFixable("en", "", fixable) {
		t.Error("opened with no review to show")
	}
}
