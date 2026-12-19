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
}

// contentKey identifies a tracked file's content by the SHA-256 of the bytes
// read from disk, not by the blob id in the index: the key is computed from
// the one read the scan already makes, so the file is never opened a second
// time to decide whether the index still describes it, and two checkouts
// whose bytes are the same (line-ending conversion included) share it.
type contentKey [sha256.Size]byte

func newContentCache() *contentCache {
	return &contentCache{blobs: map[contentKey][]secrets.SecretMatch{}, commits: map[string][]secrets.SecretMatch{}}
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
