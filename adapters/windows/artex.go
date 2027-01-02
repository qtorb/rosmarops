package windows

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/readscope"
	"github.com/qtorb/rosmarops/internal/scan/credfiles"
)

// ListArtex implements platform.Platform.
func (w *WindowsPlatform) ListArtex(_ context.Context, repoRoots []string) (platform.ArtexScan, error) {
	return ReadArtex(repoRoots), nil
}

// ReadArtex finds the clones of ARTEX among the repositories the review
// found, the same way on every system: ARTEX has no folder of its own in
// the home folder, its settings live beside its program (BaaRai/ARTEX at
// 9ec6a65, config/config.go:108-123), so its clone is what can be seen at
// rest. For each repository it opens two files and no other:
//
//   - go.mod at the root: only its module line, compared with
//     platform.ArtexModule. A repository without that line is not ARTEX and
//     nothing else of it is read here.
//   - .env at the root of a clone: which credential keys have a value (by
//     name; the value is dropped where it is tested and never kept, logged
//     or hashed), ARTEX_SANDBOX and ARTEX_UNTRUSTED_BOUNDARY as ARTEX reads
//     them, the class of ARTEX_BIND_ADDR (never the address), and whether
//     the two variables that open extra folders to its tasks have a value
//     (never the folders).
//
// A symbolic link is not followed. config.json, keys/, data/ and skills/
// are never opened, and nothing of ARTEX's PostgreSQL database is read. An
// install that only uses Docker, with no clone, is not seen.
func ReadArtex(repoRoots []string) platform.ArtexScan {
	var scan platform.ArtexScan
	seen := map[string]bool{}
	for _, root := range repoRoots {
		key := graph.CanonicalPath(root)
		if seen[key] || !artexModuleAt(filepath.Join(root, "go.mod")) {
			continue
		}
		seen[key] = true
		scan.Clones = append(scan.Clones, platform.ArtexClone{Root: root, Env: readArtexEnv(filepath.Join(root, ".env"))})
	}
	return scan
}

// artexModuleAt reports a go.mod whose module line is ARTEX's.
func artexModuleAt(path string) bool {
	if info, err := readscope.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return false
	}
	raw, status, _ := readBounded(path)
	if status != platform.MCPSourceRead {
		return false
	}
	return goModule(raw) == platform.ArtexModule
}

// goModule is the module path of a go.mod: its «module» directive, on one
// line or in a block, quoted or not. Empty when it has none.
func goModule(raw []byte) string {
	block := false
	for _, line := range strings.Split(string(raw), "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		t := strings.TrimSpace(line)
		switch {
		case t == "":
			continue
		case block:
			if t == ")" {
				return ""
			}
			return strings.Trim(t, "\"`")
		case t == "module (" || t == "module(":
			block = true
		case strings.HasPrefix(t, "module ") || strings.HasPrefix(t, "module\t"):
			return strings.Trim(strings.TrimSpace(t[len("module"):]), "\"`")
		}
	}
	return ""
}

// artexEnvValues are the only keys of the .env whose value is read.
var artexEnvValues = []string{"ARTEX_SANDBOX", "ARTEX_UNTRUSTED_BOUNDARY", "ARTEX_BIND_ADDR"}

// readArtexEnv reads a clone's .env, bounded (invariant 6). Without one,
// ARTEX runs on its factory values: sandbox required, the mark on tool
// output on, the console on this computer only, no extra folder.
func readArtexEnv(path string) platform.ArtexEnv {
	e := platform.ArtexEnv{
		Path: path, Owner: graph.OwnerUnknown, Status: platform.MCPSourceMissing,
		Sandbox: platform.ArtexSandboxRequired, Bind: platform.ArtexBindLoopback,
	}
	info, err := readscope.Lstat(path)
	if err != nil {
		return e
	}
	if !info.Mode().IsRegular() {
		e.Status, e.Reason = platform.MCPSourceFailed, graph.Reason(graph.ReasonSourceUnsupported, "not a regular file; a symbolic link is not followed")
		return e
	}
	raw, status, reason := readBounded(path)
	e.Status, e.Reason = status, reason
	if status != platform.MCPSourceRead {
		return e
	}
	e.Mode, e.Owner = fileModeOwner(info)
	names, values := credfiles.EnvSettings(raw, artexEnvValues...)
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for _, k := range platform.ArtexCredentialKeys {
		if have[k] {
			e.Keys = append(e.Keys, k)
		}
	}
	for _, k := range platform.ArtexExtraBindKeys {
		e.ExtraBinds = e.ExtraBinds || have[k]
	}
	e.Sandbox = platform.ArtexSandbox(values["ARTEX_SANDBOX"])
	e.BoundaryOff = platform.ArtexBoundaryOff(values["ARTEX_UNTRUSTED_BOUNDARY"])
	// The address is classified here and goes no further.
	e.Bind = platform.ArtexBind(values["ARTEX_BIND_ADDR"])
	return e
}
