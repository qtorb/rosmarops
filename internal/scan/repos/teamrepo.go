package repos

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // git's object id, not a security hash
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentfiles"
	"github.com/qtorb/rosmarops/internal/gitremote"
)

// checkNameTeamRepository is the analysis that compares a team repository's
// agent files with its last commit.
const checkNameTeamRepository = "team_repository"

// TeamRepo is what the team-repository check found in one clone of a team
// repository. The remote is the clean form only: the address as written in
// .git/config, which can carry a user name or a token, never leaves this
// package.
type TeamRepo struct {
	Root   string // the clone's folder
	Remote string // the clean remote that matched team_repositories
	// HeadCommit is HEAD's commit id (40 or 64 hex characters); empty when
	// the repository has no commit yet.
	HeadCommit string
	// Checked is true when the agent files were compared. It is false when
	// there is no commit or a git command failed (that failure comes out as
	// a repo_check_failed finding).
	Checked bool
	// Uncommitted are the tracked agent files that differ from HEAD, in the
	// index or on disk, as sorted git paths.
	Uncommitted []string
	// Staged is true when one of them differs in the index (added to the
	// index and not committed, or a conflict).
	Staged bool
}

// maxTeamFileSize is the content-scan limit (invariant 6): a larger agent
// file is not read and counts as not checked, never as uncommitted.
const maxTeamFileSize = 2 * 1024 * 1024

// lfsPointerPrefix starts a git-lfs pointer blob. The file on disk then holds
// the real content, so the hashes cannot be compared: not checked.
const lfsPointerPrefix = "version https://git-lfs.github.com/spec/"

// lsTreeBatch bounds how many paths go on one ls-tree command line, well
// under Windows' command-line limit.
const lsTreeBatch = 200

// gitRemoteURLs returns the url of every remote in .git/config, as written,
// in the order git prints them. No remote is not an error.
func gitRemoteURLs(ctx context.Context, repoRoot string) ([]string, error) {
	out, err := runGit(ctx, repoRoot, "config", "--get-regexp", `^remote\..*\.url$`)
	var exit *exec.ExitError
	if err != nil {
		// git config exits 1 when nothing matches.
		if ctx.Err() == nil && errors.As(err, &exit) && exit.ExitCode() == 1 {
			return nil, nil
		}
		return nil, fmt.Errorf("git config remotes: %w", err)
	}
	var urls []string
	for _, line := range splitLines(out) {
		if _, url, ok := strings.Cut(line, " "); ok {
			urls = append(urls, strings.TrimSpace(url))
		}
	}
	return urls, nil
}

// teamRemote is the clean remote of repoRoot that is in team, the first in
// alphabetical order when several are; "" when none is.
func teamRemote(urls []string, team map[string]bool) string {
	var match []string
	for _, u := range urls {
		if c, ok := gitremote.Clean(u); ok && team[c] {
			match = append(match, c)
		}
	}
	if len(match) == 0 {
		return ""
	}
	sort.Strings(match)
	return match[0]
}

// checkTeamRepository compares the tracked agent files of a team repository
// with its last commit. It returns nil when the repository is not a team
// repository. Only git commands that run no program of the repository are
// used: rev-parse, ls-files, ls-tree and, for a file that differs on disk,
// cat-file to tell a git-lfs pointer apart. git diff-files and git status are
// not used, because they run the clean filters .git/config names. The disk is
// compared with the index in Go (sameAsBlob).
func checkTeamRepository(ctx context.Context, repoRoot string, team map[string]bool) *TeamRepo {
	urls, err := gitRemoteURLs(ctx, repoRoot)
	if err != nil {
		markCheckFailed(ctx, checkNameTeamRepository)
		return nil
	}
	remote := teamRemote(urls, team)
	if remote == "" {
		return nil
	}
	tr := &TeamRepo{Root: repoRoot, Remote: remote}
	head, err := runGit(ctx, repoRoot, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	var exit *exec.ExitError
	switch {
	case err == nil:
		tr.HeadCommit = strings.TrimSpace(head)
	case ctx.Err() == nil && errors.As(err, &exit) && exit.ExitCode() == 1:
		return tr // no commit yet: nothing to compare
	default:
		markCheckFailed(ctx, checkNameTeamRepository)
		return tr
	}
	if !isCommitID(tr.HeadCommit) {
		markCheckFailed(ctx, checkNameTeamRepository)
		tr.HeadCommit = ""
		return tr
	}
	uncommitted, staged, err := teamUncommitted(ctx, repoRoot)
	if err != nil {
		markCheckFailed(ctx, checkNameTeamRepository)
		return tr
	}
	tr.Checked, tr.Uncommitted, tr.Staged = true, uncommitted, staged
	return tr
}

// isCommitID reports whether s is a full sha1 or sha256 object id.
func isCommitID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// zEntry is one NUL-terminated record of ls-files -s -z or ls-tree -z.
type zEntry struct{ mode, blob, stage, path string }

// gitIndexZ lists the index with blob ids (`git ls-files -s -z --full-name`):
// "mode blob stage<TAB>path", NUL-terminated, the path unquoted.
func gitIndexZ(ctx context.Context, repoRoot string) ([]zEntry, error) {
	out, err := runGitBytes(ctx, repoRoot, "ls-files", "-s", "-z", "--full-name")
	if err != nil {
		return nil, fmt.Errorf("git ls-files -s -z: %w", err)
	}
	var es []zEntry
	for _, rec := range bytes.Split(out, []byte{0}) {
		meta, path, ok := strings.Cut(string(rec), "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 || path == "" {
			continue
		}
		es = append(es, zEntry{mode: f[0], blob: f[1], stage: f[2], path: path})
	}
	return es, nil
}

// gitHeadBlobs returns HEAD's blob id for each of paths that HEAD has
// (`git ls-tree -r -z --full-tree HEAD -- <paths>`, literal pathspecs).
func gitHeadBlobs(ctx context.Context, repoRoot string, paths []string) (map[string]string, error) {
	blobs := map[string]string{}
	for len(paths) > 0 {
		n := min(len(paths), lsTreeBatch)
		args := append([]string{"--literal-pathspecs", "ls-tree", "-r", "-z", "--full-tree", "HEAD", "--"}, paths[:n]...)
		paths = paths[n:]
		out, err := runGitBytes(ctx, repoRoot, args...)
		if err != nil {
			return nil, fmt.Errorf("git ls-tree: %w", err)
		}
		for _, rec := range bytes.Split(out, []byte{0}) {
			meta, path, ok := strings.Cut(string(rec), "\t")
			f := strings.Fields(meta)
			if !ok || len(f) != 3 || f[1] != "blob" {
				continue
			}
			blobs[path] = f[0] + " " + f[2] // mode and blob id
		}
	}
	return blobs, nil
}

// teamUncommitted lists the tracked agent files that differ from HEAD (in
// the index) or from the index (on disk), and whether one differs in the
// index. Untracked agent files do not count.
func teamUncommitted(ctx context.Context, repoRoot string) (files []string, staged bool, err error) {
	index, err := gitIndexZ(ctx, repoRoot)
	if err != nil {
		return nil, false, err
	}
	type entry struct {
		mode, blob string
		conflict   bool
	}
	agent := map[string]*entry{}
	var paths []string
	for _, e := range index {
		if !agentfiles.Match(e.path) || e.mode == "160000" {
			continue // not an agent file, or a submodule
		}
		x := agent[e.path]
		if x == nil {
			x = &entry{}
			agent[e.path] = x
			paths = append(paths, e.path)
		}
		if e.stage != "0" {
			x.conflict = true
			continue
		}
		x.mode, x.blob = e.mode, e.blob
	}
	if len(paths) == 0 {
		return nil, false, nil
	}
	sort.Strings(paths)
	head, err := gitHeadBlobs(ctx, repoRoot, paths)
	if err != nil {
		return nil, false, err
	}
	for _, p := range paths {
		e := agent[p]
		if e.conflict || head[p] != e.mode+" "+e.blob {
			files, staged = append(files, p), true
			continue
		}
		same, checked, err := worktreeSame(ctx, repoRoot, p, e.mode, e.blob)
		if err != nil {
			return nil, false, err
		}
		if checked && !same {
			files = append(files, p)
		}
	}
	return files, staged, nil
}

// worktreeSame compares the file on disk with its index blob. checked is
// false when it cannot be compared: larger than the content limit, or a
// git-lfs pointer in the index. A deleted file differs.
func worktreeSame(ctx context.Context, repoRoot, rel, mode, blob string) (same, checked bool, err error) {
	abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
	fi, err := os.Lstat(abs)
	if errors.Is(err, os.ErrNotExist) {
		return false, true, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("stat agent file: %w", err)
	}
	if mode == "120000" { // a symbolic link: its blob is the link's target
		if fi.Mode()&os.ModeSymlink == 0 {
			return false, true, nil
		}
		target, err := os.Readlink(abs)
		if err != nil {
			return false, false, fmt.Errorf("read link: %w", err)
		}
		return gitBlobID([]byte(filepath.ToSlash(target)), len(blob)) == blob, true, nil
	}
	if !fi.Mode().IsRegular() {
		return false, true, nil
	}
	if fi.Size() > maxTeamFileSize {
		return false, false, nil
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return false, false, fmt.Errorf("read agent file: %w", err)
	}
	if sameAsBlob(data, blob) {
		return true, true, nil
	}
	lfs, err := isLFSPointer(ctx, repoRoot, blob)
	if err != nil {
		return false, false, err
	}
	return false, !lfs, nil
}

// isLFSPointer reports whether the blob is a git-lfs pointer. cat-file
// prints the object as stored: it runs no filter or textconv.
func isLFSPointer(ctx context.Context, repoRoot, blob string) (bool, error) {
	size, err := runGit(ctx, repoRoot, "cat-file", "-s", blob)
	if err != nil {
		return false, fmt.Errorf("git cat-file -s: %w", err)
	}
	if n, err := strconv.Atoi(strings.TrimSpace(size)); err != nil || n > 1024 {
		return false, nil // a pointer is a few lines
	}
	out, err := runGitBytes(ctx, repoRoot, "cat-file", "blob", blob)
	if err != nil {
		return false, fmt.Errorf("git cat-file blob: %w", err)
	}
	return bytes.HasPrefix(out, []byte(lfsPointerPrefix)), nil
}

// sameAsBlob reports whether data, a file's content on disk, is the blob:
// first byte for byte, then, for text, with every CRLF read as LF. Git for
// Windows checks text files out with CRLF (core.autocrlf, from its system
// configuration, which the hardened git does not load), while the blob keeps
// LF: a file nobody touched must not count as changed. Text is git's own
// test: no NUL byte in the first 8,000 bytes.
func sameAsBlob(data []byte, blob string) bool {
	if gitBlobID(data, len(blob)) == blob {
		return true
	}
	if bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 || !bytes.Contains(data, []byte("\r\n")) {
		return false
	}
	return gitBlobID(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), len(blob)) == blob
}

// gitBlobID is git's object id of a blob with content data: sha1 for a
// 40-character id, sha256 for a 64-character one (the repository's object
// format), over "blob <size>\x00" and the content.
func gitBlobID(data []byte, idLen int) string {
	header := "blob " + strconv.Itoa(len(data)) + "\x00"
	if idLen == 64 {
		h := sha256.New()
		h.Write([]byte(header))
		h.Write(data)
		return hex.EncodeToString(h.Sum(nil))
	}
	h := sha1.New() //nolint:gosec // git's object id
	h.Write([]byte(header))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}
