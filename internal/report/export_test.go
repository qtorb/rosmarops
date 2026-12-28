package report

import (
	"slices"
	"time"
)

// SetGOOS makes Build report the run as on goos (runtime.GOOS form).
func SetGOOS(s string) { goos = s }

// MarkResolved moves the findings with these ids out of the review, as if
// they had gone away since the last check (the previous run's findings).
func MarkResolved(v *V2, ids ...string) {
	keep := v.Findings[:0:0]
	for _, f := range v.Findings {
		if slices.Contains(ids, f.ID) {
			f := f
			v.resolved = append(v.resolved, resolvedItem{Finding: &f})
			continue
		}
		keep = append(keep, f)
	}
	v.Findings = keep
}

// RewriteHomePage is rewriteHomePage, for the tests of the rewritten page.
func RewriteHomePage(page []byte, home *Home, loc *time.Location, openHome bool) ([]byte, error) {
	return rewriteHomePage(page, home, loc, openHome)
}

// SampleHome is the home of the home tests: a router, a named TV, a printer
// and a new device that says nothing about itself.
func SampleHome() *Home {
	ns, ds, names := sampleHome()
	return NewHome(ns, ds, names)
}
