//go:build !windows

package main

import "github.com/qtorb/rosmarops/internal/catalog"

// decideWindowAvailable: the confirmation window is Windows's, where the
// links are registered. Elsewhere `rosmarops fix` and `rosmarops findings`
// do the same in the console.
func decideWindowAvailable() bool { return false }

func runDecideWindow(catalog.Catalog, *decision, *decideRefusal) {}
