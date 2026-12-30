package windows

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/readscope"
	"github.com/qtorb/rosmarops/internal/scan/credfiles"
)

// ListShannon implements platform.Platform.
func (w *WindowsPlatform) ListShannon(_ context.Context) (platform.ShannonScan, error) {
	home, err := readscope.UserHomeDir()
	if err != nil {
		return platform.ShannonScan{}, fmt.Errorf("resolve home dir: %w", err)
	}
	return ReadShannon(w.layout, home), nil
}

// ReadShannon reads Shannon's <home>/.shannon/config.toml on macOS and Linux
// (KeygraphHQ/shannon at 3bee258, docs/configuration.md:15): only the names
// of its sections and keys, through credfiles.TOMLKeyNames, which never
// decodes a value. On Windows Shannon runs only inside WSL2, which RosmarOps
// does not read, so nothing is read there. Its workspaces, configs/ folder,
// a repository's .shannon folder and its plugin are never opened. The .env of
// a Shannon clone is read by the credential files collector like any other.
func ReadShannon(l agentdirs.Layout, home string) platform.ShannonScan {
	dir := agentdirs.ShannonDir(home)
	scan := platform.ShannonScan{ConfigDir: dir}
	if l == agentdirs.WindowsLayout {
		return scan
	}
	path := filepath.Join(dir, "config.toml")
	c := platform.ShannonConfig{Path: path, Owner: graph.OwnerUnknown}
	raw, status, reason := readBounded(path)
	c.Status, c.Reason = status, reason
	if status == platform.MCPSourceMissing {
		return scan
	}
	scan.Present = true
	if info, err := readscope.Lstat(path); err == nil {
		c.Mode, c.Owner = fileModeOwner(info)
	}
	if status == platform.MCPSourceRead {
		have := map[string]bool{}
		for _, k := range credfiles.TOMLKeyNames(raw) {
			have[k.Path()] = true
		}
		for _, k := range platform.ShannonCredentialKeys {
			if have[k] {
				c.Keys = append(c.Keys, k)
			}
		}
	}
	scan.Config = c
	return scan
}
