// Package flowise looks at Flowise's folder at rest: no network, no writes,
// and no file opened. Flowise is a tool to build AI agents and workflows; it
// keeps the credentials it connects to, encrypted, in database.sqlite, and
// by default the key that decrypts them, in clear, in encryption.key beside
// it. Whoever can read both can open every credential Flowise stores. The
// program only asks the system whether each of the two files exists and is
// a regular file (os.Stat): the key is never opened, not even to see
// whether it is empty, and the database is never read.
package flowise

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/qtorb/rosmarops/internal/platform"
)

// Names of the two files Flowise keeps in its folder by default. When the
// person moves the key with SECRETKEY_PATH, or gives it through
// FLOWISE_SECRETKEY_OVERWRITE, encryption.key is not there; those settings
// live in Flowise's .env, which the program does not read because it can
// hold the key itself.
const (
	KeyFile = "encryption.key"
	DBFile  = "database.sqlite"
)

// Scan looks at the Flowise folder at folder. A missing folder, or a path
// that is not a folder, gives Present=false and no error. An error other
// than «does not exist» on either file is returned, with the rest of the
// result still filled.
func Scan(folder string) (platform.FlowiseFolder, []error) {
	res := platform.FlowiseFolder{Path: folder}
	if folder == "" {
		return res, nil
	}
	info, err := os.Stat(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return res, nil
	}
	if err != nil {
		return res, []error{fmt.Errorf("stat %s: %w", folder, err)}
	}
	if !info.IsDir() {
		return res, nil
	}
	res.Present = true
	res.KeyPath = filepath.Join(folder, KeyFile)

	var errs []error
	if fi, ok, err := regularFile(res.KeyPath); err != nil {
		errs = append(errs, err)
	} else if ok {
		res.KeyPresent = true
		res.KeyMode, res.KeyOwner = modeOwner(fi)
	}
	if _, ok, err := regularFile(filepath.Join(folder, DBFile)); err != nil {
		errs = append(errs, err)
	} else {
		res.DBPresent = ok
	}
	return res, errs
}

// regularFile reports whether path is a regular file, from its metadata
// only. A missing file is not an error.
func regularFile(path string) (fs.FileInfo, bool, error) {
	fi, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("stat %s: %w", path, err)
	}
	return fi, fi.Mode().IsRegular(), nil
}
