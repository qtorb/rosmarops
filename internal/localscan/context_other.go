//go:build !windows && !linux

package localscan

func look(Network) Context { return Context{} }
