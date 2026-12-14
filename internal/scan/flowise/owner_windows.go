//go:build windows

package flowise

import (
	"io/fs"

	"github.com/qtorb/rosmarops/internal/graph"
)

// modeOwner: Windows has no Unix permission bits, and the file's owner is
// not read (as for Paperclip's files).
func modeOwner(fs.FileInfo) (mode, owner string) {
	return "", graph.OwnerUnknown
}
