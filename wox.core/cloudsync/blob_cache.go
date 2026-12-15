package cloudsync

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
	"wox/util"
)

const (
	DefaultBlobCacheMaxBytes int64         = 500 * 1024 * 1024
	DefaultBlobCacheMaxAge   time.Duration = 30 * 24 * time.Hour
)

// BlobCache manages a bounded LRU local cache of decrypted blobs, isolated by (account, sync_generation).
type BlobCache struct {
	rootDir   string
	maxBytes  int64
	maxAge    time.Duration
	protected *util.HashMap[string, int]
	ioMu      sync.Mutex
}

// NewBlobCache creates a bounded local blob cache under rootDir.
func NewBlobCache(rootDir string, maxBytes int64, maxAge time.Duration) *BlobCache {
	if maxBytes <= 0 {
		maxBytes = DefaultBlobCacheMaxBytes
	}
	if maxAge <= 0 {
		maxAge = DefaultBlobCacheMaxAge
	}
	return &BlobCache{
		rootDir:   rootDir,
		maxBytes:  maxBytes,
		maxAge:    maxAge,
		protected: util.NewHashMap[string, int](),
	}
}

func (c *BlobCache) namespaceDir(accountID string, syncGeneration int) string {
	sum := sha256.Sum256([]byte(accountID))
	acctHash := hex.EncodeToString(sum[:8])
	return filepath.Join(c.rootDir, acctHash, fmt.Sprintf("gen_%d", syncGeneration))
}

func (c *BlobCache) entryPath(accountID string, syncGeneration int, blobID string) string {
	return filepath.Join(c.namespaceDir(accountID, syncGeneration), blobID)
}

// Protect marks a cache key as non-evictable while an upload or confirmation is active.
func (c *BlobCache) Protect(accountID string, syncGeneration int, blobID string) {
	key := c.entryPath(accountID, syncGeneration, blobID)
	c.protected.Compute(key, func(val int, _ bool) (int, bool) {
		return val + 1, true
	})
}

// Unprotect releases one protection reference on a cache key.
func (c *BlobCache) Unprotect(accountID string, syncGeneration int, blobID string) {
	key := c.entryPath(accountID, syncGeneration, blobID)
	c.protected.Compute(key, func(val int, exists bool) (int, bool) {
		if !exists || val <= 1 {
			return 0, false
		}
		return val - 1, true
	})
}

// Get returns the cached file path if present and refreshes its mtime for LRU ordering.
func (c *BlobCache) Get(accountID string, syncGeneration int, blobID string) (string, bool) {
	p := c.entryPath(accountID, syncGeneration, blobID)
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return "", false
	}
	now := time.Now()
	_ = os.Chtimes(p, now, now)
	return p, true
}

// Put atomically writes data into the cache and triggers LRU + age eviction if needed.
func (c *BlobCache) Put(accountID string, syncGeneration int, blobID string, data []byte) (string, error) {
	dir := c.namespaceDir(accountID, syncGeneration)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, blobID)

	c.ioMu.Lock()
	tmp, err := os.CreateTemp(dir, ".blob-tmp-*")
	if err != nil {
		c.ioMu.Unlock()
		return "", err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		c.ioMu.Unlock()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		c.ioMu.Unlock()
		return "", err
	}
	if err := os.Rename(tmpName, dest); err != nil {
		_ = os.Remove(tmpName)
		c.ioMu.Unlock()
		return "", err
	}
	c.ioMu.Unlock()

	c.evict(time.Now())
	return dest, nil
}

type cacheEntryInfo struct {
	path    string
	size    int64
	modTime time.Time
}

func (c *BlobCache) listEntries() []cacheEntryInfo {
	var entries []cacheEntryInfo
	_ = filepath.WalkDir(c.rootDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}
		entries = append(entries, cacheEntryInfo{
			path:    p,
			size:    info.Size(),
			modTime: info.ModTime(),
		})
		return nil
	})
	return entries
}

func (c *BlobCache) evict(now time.Time) {
	c.ioMu.Lock()
	defer c.ioMu.Unlock()

	entries := c.listEntries()
	cutoff := now.Add(-c.maxAge)
	var totalBytes int64
	kept := make([]cacheEntryInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.modTime.Before(cutoff) && !c.protected.Exist(entry.path) {
			_ = os.Remove(entry.path)
			continue
		}
		totalBytes += entry.size
		kept = append(kept, entry)
	}
	if totalBytes <= c.maxBytes {
		return
	}

	// Oldest mtime first (LRU)
	sort.Slice(kept, func(i, j int) bool {
		return kept[i].modTime.Before(kept[j].modTime)
	})
	for _, entry := range kept {
		if totalBytes <= c.maxBytes {
			break
		}
		if c.protected.Exist(entry.path) {
			continue
		}
		if err := os.Remove(entry.path); err == nil {
			totalBytes -= entry.size
		}
	}
}

// Stats returns current cache disk usage and file count.
func (c *BlobCache) Stats() BlobLocalCacheStats {
	c.ioMu.Lock()
	defer c.ioMu.Unlock()
	entries := c.listEntries()
	var used int64
	for _, entry := range entries {
		used += entry.size
	}
	return BlobLocalCacheStats{
		UsedBytes:  used,
		LimitBytes: c.maxBytes,
		FileCount:  len(entries),
	}
}

// Clear removes all unprotected cached files and returns the freed byte count.
func (c *BlobCache) Clear() (int64, error) {
	c.ioMu.Lock()
	defer c.ioMu.Unlock()
	entries := c.listEntries()
	var freed int64
	for _, entry := range entries {
		if c.protected.Exist(entry.path) {
			continue
		}
		if err := os.Remove(entry.path); err == nil {
			freed += entry.size
		}
	}
	return freed, nil
}
