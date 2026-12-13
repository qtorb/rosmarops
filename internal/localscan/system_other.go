//go:build !linux && !windows

package localscan

// readSystem: macOS keeps its routing and neighbour tables behind sysctl
// interfaces the program does not read yet.
func readSystem() (route, []neighbourEntry, error) {
	return route{}, nil, ErrUnsupported
}
