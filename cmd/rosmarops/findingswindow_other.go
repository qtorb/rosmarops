//go:build !windows

package main

import (
	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
)

// showDismiss is the macOS/Linux «No me afecta» list: consoleDismiss.
func showDismiss(cards []report.FindingCard, cat catalog.Catalog, mapOf func() report.WindowMap) (findingChoice, bool) {
	return consoleDismiss(cards, cat, mapOf)
}

// offerFixInWindow does nothing here: «Fix it» on macOS and Linux is
// `rosmarops fix <id>` in the console.
func offerFixInWindow(*fixOffer) func() { return func() {} }

// offerProblemsInWindow does nothing here: the console list has one line per
// finding.
func offerProblemsInWindow(func() []report.Problem) func() { return func() {} }

// offerIntroInWindow does nothing here: there is no map window.
func offerIntroInWindow(string) func() { return func() {} }

// offerFocusInWindow does nothing here: the console list has no panel to open
// on one finding, and the link is only registered on Windows.
func offerFocusInWindow(string) func() { return func() {} }
