//go:build !windows

package main

import "github.com/qtorb/rosmarops/internal/catalog"

// askNetworkWindow off Windows: there is no window, so the question is asked
// in the console.
func askNetworkWindow(catalog.Catalog) networkWindowAnswer { return networkWindowNotShown }
