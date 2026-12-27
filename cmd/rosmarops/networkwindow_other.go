//go:build !windows

package main

import "github.com/qtorb/rosmarops/internal/catalog"

// newNetworkWindowTalk off Windows: there is no window, so the conversation
// is in the console.
func newNetworkWindowTalk(catalog.Catalog, netTalker, bool) (netTalker, bool) { return nil, false }
