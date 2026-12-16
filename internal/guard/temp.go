package guard

import (
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
)

// tempName is a new random name for the temporary file of an atomic write of
// path, in path's own folder.
func tempName(path string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".rosmarops-"+hex.EncodeToString(b[:])), nil
}
