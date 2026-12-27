//go:build !windows

package main

// lockNetworkWindow off Windows: there is no window, and the conversation
// is in the console the person typed the command in.
func lockNetworkWindow() (release func(), ok bool) { return func() {}, true }

// leaveOwnConsole off Windows: the link is not registered, so there is no
// console of its own to leave.
func leaveOwnConsole() {}
