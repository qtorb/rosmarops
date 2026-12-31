package repos

import (
	"context"
	"crypto/sha256"
	"sync"

	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// contentCache holds, for one ScanAllRepos call, the secret matches of the
// contents already scanned, so that worktrees and clones of one repository
// do not scan the same content again. It lives in memory only and is never
// persisted. It holds secrets.SecretMatch values (pattern, type and
// redacted preview), never a secret in clear. Safe for concurrent use: two
// workers scanning the same content compute the same matches, and the first
// stored wins.
type contentCache struct {
	mu      sync.Mutex
	blobs   map[contentKey][]secrets.SecretMatch
	commits map[string][]secrets.SecretMatch
	// byBlob is what a tracked file read in this run turned out to be,
	// by the blob id the index gave it and the size it had on disk: binary,
	// or its matches. It lets a file the index says still holds that blob
	// (indexBlobKey) be answered without opening it: in another worktree or
	// clone, or a copy of the same file in this repository.
	byBlob map[blobKey]blobVerdict
}

// blobKey is a blob id and the size of the working-tree file that held it.
// The size is part of the key because one blob can be checked out as
// different bytes (line-ending conversion, a filter): their sizes differ.
type blobKey struct {
	id   string
	size int64
}

// blobVerdict is a tracked file's result: binary (not scanned), or the
// matches of its bytes.
type blobVerdict struct {
	binary  bool
	matches []secrets.SecretMatch
}

// contentKey identifies a tracked file's content by the SHA-256 of the bytes
// read from disk, not by the blob id in the index: the key is computed from
// the one read the scan already makes, so the file is never opened a second
// time to decide whether the index still describes it, and two checkouts
// whose bytes are the same (line-ending conversion included) share it.
type contentKey [sha256.Size]byte

func newContentCache() *contentCache {
	return &contentCache{
		blobs: map[contentKey][]secrets.SecretMatch{}, commits: map[string][]secrets.SecretMatch{},
		byBlob: map[blobKey]blobVerdict{},
	}
}

func (c *contentCache) blob(k contentKey) ([]secrets.SecretMatch, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.blobs[k]
	return m, ok
}

func (c *contentCache) putBlob(k contentKey, m []secrets.SecretMatch) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.blobs[k]; !ok {
		c.blobs[k] = m
	}
}

func (c *contentCache) blobByID(k blobKey) (blobVerdict, bool) {
	if c == nil {
		return blobVerdict{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.byBlob[k]
	return v, ok
}

func (c *contentCache) putBlobByID(k blobKey, v blobVerdict) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.byBlob[k]; !ok {
		c.byBlob[k] = v
	}
}

func (c *contentCache) commit(h string) ([]secrets.SecretMatch, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.commits[h]
	return m, ok
}

func (c *contentCache) putCommit(h string, m []secrets.SecretMatch) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.commits[h]; !ok {
		c.commits[h] = m
	}
}

type cacheKey struct{}

func withCache(ctx context.Context, c *contentCache) context.Context {
	return context.WithValue(ctx, cacheKey{}, c)
}

// cacheOf is the run's cache; nil (no caching) when ScanRepo runs alone.
func cacheOf(ctx context.Context) *contentCache {
	c, _ := ctx.Value(cacheKey{}).(*contentCache)
	return c
}
