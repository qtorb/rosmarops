// Package guard applies a fix recipe to an AI agent's own settings file, only
// when the person asks for it, and undoes it.
//
// A recipe is closed: the code fixes the agent, the settings file, the key
// and the value. Before writing, the previous value of that key (or which
// list entries did not exist) goes to ~/.rosmarops/guard/log.jsonl, with the
// time, the finding and recipe codes, the file's path and its SHA-256 before
// and after; never any other part of the file. The write is atomic (a new
// file in the same folder, then a rename) and only happens if the file has
// not changed since it was read. A managed or system file, a link or other
// reparse point, or a file that cannot be rewritten without loss is refused
// with nothing written. Undo puts the key back only while it still holds what
// the fix left.
package guard

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Refusals, each with its own text for the person.
var (
	// ErrChanged is a file that changed between the reading and the writing.
	ErrChanged = errors.New("guard: the file changed while it was being read")
	// ErrManaged is a managed, company or system settings file, or one
	// owned by another account.
	ErrManaged = errors.New("guard: managed or system settings")
	// ErrOutsideHome is a settings file outside the person's own folder, such
	// as an agent's configuration folder moved elsewhere.
	ErrOutsideHome = errors.New("guard: the file is outside the user folder")
	// ErrLocked is a file another program holds open, so it cannot be read
	// or replaced (Windows).
	ErrLocked = errors.New("guard: another program has the file open")
	// ErrLink is a file that is a symbolic link, junction or other reparse
	// point.
	ErrLink = errors.New("guard: the file is a link")
	// ErrNoRecord is an Undo with no fix of that finding in the log.
	ErrNoRecord = errors.New("guard: no fix to undo")
)

// MaxFileSize is the largest settings file Guard opens, the same limit as the
// content scan.
const MaxFileSize = 2 << 20

// Retention is how long the log keeps an entry.
const Retention = 400 * 24 * time.Hour

// LogName is the log's file name inside the Guard folder.
const LogName = "log.jsonl"

// Record is one line of log.jsonl.
type Record struct {
	Time          string   `json:"time"`
	Op            string   `json:"op"` // "fix" or "undo"
	Finding       string   `json:"finding"`
	Recipe        string   `json:"recipe"`
	Path          string   `json:"path"`
	Key           string   `json:"key"`
	Before        Before   `json:"before"`
	Added         []string `json:"added,omitempty"`
	ParentCreated bool     `json:"parent_created,omitempty"`
	// KeyHashAfter is the SHA-256 of the key's value after the fix, so Undo
	// can tell whether it still holds what the fix left.
	KeyHashAfter string `json:"key_sha256_after"`
	SHA256Before string `json:"sha256_before"`
	SHA256After  string `json:"sha256_after"`
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Dir is the Guard folder in a home folder.
func Dir(home string) string { return filepath.Join(home, ".rosmarops", "guard") }

// Prepared is a fix read and computed, waiting for the person's «yes».
type Prepared struct {
	Plan   Plan
	exists bool
	sum    string
	mode   fs.FileMode
	ed     edited
	none   bool // the key already holds the recipe's value
}

// Before is the value the recipe's key holds before the change, as Prepare
// read it: what the confirmation shows as replaced.
func (pp *Prepared) Before() Before { return pp.ed.before }

// NoChange reports whether the key already holds the recipe's value.
func (pp *Prepared) NoChange() bool { return pp.none }

// Prepare reads the recipe's file and computes the change, without writing.
func Prepare(p Plan) (*Prepared, error) {
	if err := checkPath(p.Path, p.Home); err != nil {
		return nil, err
	}
	src, exists, mode, err := readSettings(p.Path)
	if err != nil {
		return nil, err
	}
	pp := &Prepared{Plan: p, exists: exists, mode: mode}
	if exists {
		pp.sum = sha256Hex(src)
	} else {
		src = nil
	}
	ed, err := applyChange(src, p.Change)
	if errors.Is(err, errNothing) {
		pp.none = true
		return pp, nil
	}
	if err != nil {
		return nil, err
	}
	pp.ed = ed
	return pp, nil
}

// Commit writes the fix the person accepted, and logs it first.
func (pp *Prepared) Commit(now time.Time) error {
	if pp.none {
		return nil
	}
	p := pp.Plan
	if err := checkPath(p.Path, p.Home); err != nil {
		return err
	}
	if err := pp.unchanged(); err != nil {
		return err
	}
	rec := Record{
		Time: now.UTC().Format(time.RFC3339), Op: "fix", Finding: p.FindingID, Recipe: p.Recipe,
		Path: p.Path, Key: p.Change.Key, Before: pp.ed.before, Added: pp.ed.added,
		ParentCreated: pp.ed.parentCreated, KeyHashAfter: pp.ed.keyHashAfter,
		SHA256Before: pp.sum, SHA256After: sha256Hex(pp.ed.out),
	}
	// The log line goes in only once the new file is ready and the old one
	// is still as it was read: a refusal writes nothing at all.
	return writeAtomic(p.Path, pp.ed.out, pp.mode, pp.exists, pp.unchanged, func() error {
		return appendLog(Dir(p.Home), rec, now)
	})
}

// unchanged reports ErrChanged when the file is not as it was read.
func (pp *Prepared) unchanged() error {
	src, exists, _, err := readSettings(pp.Plan.Path)
	if err != nil {
		if errors.Is(err, ErrLink) || errors.Is(err, ErrManaged) || errors.Is(err, ErrLocked) {
			return err
		}
		return ErrChanged
	}
	if exists != pp.exists || exists && sha256Hex(src) != pp.sum {
		return ErrChanged
	}
	return nil
}

// Undo puts back the key of the last fix of finding in path, only while the
// key holds what the fix left.
func Undo(p Plan, now time.Time) error {
	if err := checkPath(p.Path, p.Home); err != nil {
		return err
	}
	rec, err := lastFix(Dir(p.Home), p.FindingID, p.Path)
	if err != nil {
		return err
	}
	src, exists, mode, err := readSettings(p.Path)
	if err != nil {
		return err
	}
	if !exists {
		return ErrUndoChanged
	}
	out, err := undoChange(src, rec)
	if err != nil {
		return err
	}
	sum := sha256Hex(src)
	same := func() error {
		b, ok, _, err := readSettings(p.Path)
		if errors.Is(err, ErrLocked) {
			return err
		}
		if err != nil || !ok || sha256Hex(b) != sum {
			return ErrChanged
		}
		return nil
	}
	u := Record{
		Time: now.UTC().Format(time.RFC3339), Op: "undo", Finding: rec.Finding, Recipe: rec.Recipe,
		Path: rec.Path, Key: rec.Key, Before: rec.Before, Added: rec.Added, ParentCreated: rec.ParentCreated,
		KeyHashAfter: rec.KeyHashAfter, SHA256Before: sum, SHA256After: sha256Hex(out),
	}
	return writeAtomic(p.Path, out, mode, true, same, func() error {
		return appendLog(Dir(p.Home), u, now)
	})
}

// HasFix reports whether the log has a fix of finding in path not yet undone.
func HasFix(home, finding, path string) bool {
	_, err := lastFix(Dir(home), finding, path)
	return err == nil
}

// readSettings reads a settings file: not a link, at most MaxFileSize.
// exists is false for a file that is not there.
func readSettings(path string) ([]byte, bool, fs.FileMode, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, 0o600, nil
	}
	if err != nil {
		return nil, false, 0, fmt.Errorf("guard: %w", err)
	}
	if isLink(fi) {
		return nil, false, 0, ErrLink
	}
	if !fi.Mode().IsRegular() {
		return nil, false, 0, ErrFormat
	}
	if err := ownedByOther(fi); err != nil {
		return nil, false, 0, err
	}
	if fi.Size() > MaxFileSize {
		return nil, false, 0, ErrFormat
	}
	b, err := os.ReadFile(path)
	if isLocked(err) {
		return nil, false, 0, ErrLocked
	}
	if err != nil {
		return nil, false, 0, fmt.Errorf("guard: %w", err)
	}
	return b, true, fi.Mode().Perm(), nil
}

// writeAtomic writes content as a new file in the same folder and renames it
// over path, only if check still passes right before the rename; logged runs
// between the check and the rename (nil for none).
func writeAtomic(path string, content []byte, mode fs.FileMode, exists bool, check, logged func() error) error {
	tmp, err := createTemp(path, mode, exists)
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(name)
		}
	}()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("guard: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("guard: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("guard: %w", err)
	}
	if err := check(); err != nil {
		return err
	}
	if logged != nil {
		if err := logged(); err != nil {
			return err
		}
	}
	if err := os.Rename(name, path); err != nil {
		if isLocked(err) || replaceDenied(err) {
			return ErrLocked
		}
		return fmt.Errorf("guard: %w", err)
	}
	ok = true
	return nil
}

// checkPath refuses a managed, company or system settings file: Claude
// Code's managed-settings.json, managed-settings.d/ and managed-mcp.json, and
// any file outside the person's own folder (system folders, another
// account's). The folder is resolved, so a link to a system folder counts.
func checkPath(path, home string) error {
	base := strings.ToLower(filepath.Base(path))
	if base == "managed-settings.json" || base == "managed-mcp.json" {
		return ErrManaged
	}
	for _, part := range strings.FieldsFunc(strings.ToLower(path), func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == "managed-settings.d" {
			return ErrManaged
		}
	}
	if home == "" || !filepath.IsAbs(path) {
		return ErrManaged
	}
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return ErrManaged
	}
	realDir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return ErrManaged
	}
	if !under(realDir, realHome) {
		return ErrOutsideHome
	}
	return nil
}

// under reports whether dir is home or inside it.
func under(dir, home string) bool {
	rel, err := filepath.Rel(home, dir)
	if err != nil {
		return false
	}
	return rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// appendLog adds rec to the log, dropping entries older than Retention. The
// folder and the log are readable only by the person.
func appendLog(dir string, rec Record, now time.Time) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("guard: %w", err)
	}
	recs, err := readLog(dir)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	cut := now.Add(-Retention)
	for _, r := range append(recs, rec) {
		if t, err := time.Parse(time.RFC3339, r.Time); err == nil && t.Before(cut) {
			continue
		}
		line, err := json.Marshal(r)
		if err != nil {
			return fmt.Errorf("guard: %w", err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	path := filepath.Join(dir, LogName)
	return writeAtomic(path, b.Bytes(), 0o600, false, func() error { return nil }, nil)
}

// Prune drops log entries older than Retention.
func Prune(home string, now time.Time) error {
	dir := Dir(home)
	if _, err := os.Stat(filepath.Join(dir, LogName)); err != nil {
		return nil
	}
	recs, err := readLog(dir)
	if err != nil {
		return err
	}
	cut := now.Add(-Retention)
	var b bytes.Buffer
	dropped := false
	for _, r := range recs {
		if t, err := time.Parse(time.RFC3339, r.Time); err == nil && t.Before(cut) {
			dropped = true
			continue
		}
		line, _ := json.Marshal(r)
		b.Write(line)
		b.WriteByte('\n')
	}
	if !dropped {
		return nil
	}
	return writeAtomic(filepath.Join(dir, LogName), b.Bytes(), 0o600, false, func() error { return nil }, nil)
}

// readLog reads every record of the log; a missing log is empty.
func readLog(dir string) ([]Record, error) {
	f, err := os.Open(filepath.Join(dir, LogName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("guard: %w", err)
	}
	defer f.Close()
	var out []Record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), MaxFileSize)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) == nil && r.Op != "" {
			out = append(out, r)
		}
	}
	return out, nil
}

// lastFix is the last fix of finding in path, if no Undo came after it.
func lastFix(dir, finding, path string) (Record, error) {
	recs, err := readLog(dir)
	if err != nil {
		return Record{}, err
	}
	for i := len(recs) - 1; i >= 0; i-- {
		r := recs[i]
		if r.Finding != finding || r.Path != path {
			continue
		}
		if r.Op == "fix" {
			return r, nil
		}
		return Record{}, ErrNoRecord
	}
	return Record{}, ErrNoRecord
}
