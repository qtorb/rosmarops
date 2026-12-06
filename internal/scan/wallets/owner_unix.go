//go:build !windows

package wallets

import (
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"github.com/qtorb/rosmarops/internal/graph"
)

// modeOwner is a folder's permission bits in octal and who owns it relative
// to the user RosmarOps runs as, from its metadata.
func modeOwner(info fs.FileInfo) (mode, owner string) {
	mode = fmt.Sprintf("%04o", info.Mode().Perm())
	owner = graph.OwnerUnknown
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		if int(st.Uid) == os.Getuid() {
			owner = graph.OwnerCurrentUser
		} else {
			owner = graph.OwnerOtherUser
		}
	}
	return mode, owner
}
