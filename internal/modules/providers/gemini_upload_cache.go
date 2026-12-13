package providers

import (
	"crypto/sha256"
	"sync"
	"time"
)

// Uploaded Gemini Web files stay addressable for hours, and Antigravity sends
// the same screenshots and context files again on later turns. Re-uploading
// them costs a full resumable upload (often a second or more) per turn, so the
// gateway keeps a short-lived, account-scoped copy of each upload result.
const (
	defaultUploadCacheTTL     = 30 * time.Minute
	defaultUploadCacheEntries = 32
)

// uploadKey identifies one uploaded payload for one signed-in account. The
// account part keeps a file ID from being reused after the cookie session
// changes.
type uploadKey struct {
	digest  [32]byte
	account string
}

type uploadCacheEntry struct {
	file     uploadedFile
	storedAt time.Time
}

// uploadCache is a bounded, expiring map of upload results. It is safe for
// concurrent use.
type uploadCache struct {
	mu      sync.Mutex
	entries map[uploadKey]uploadCacheEntry
	ttl     time.Duration
	max     int
	now     func() time.Time
}

func newUploadCache(ttl time.Duration, max int, now func() time.Time) *uploadCache {
	if now == nil {
		now = time.Now
	}
	return &uploadCache{
		entries: make(map[uploadKey]uploadCacheEntry),
		ttl:     ttl,
		max:     max,
		now:     now,
	}
}

func uploadCacheKey(mimeType string, data []byte, account string) uploadKey {
	hash := sha256.New()
	hash.Write([]byte(mimeType))
	hash.Write([]byte{0})
	hash.Write(data)
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	return uploadKey{digest: digest, account: account}
}

// get returns a cached upload that has not expired. Expired entries are
// dropped on the way out so a long-running process does not hold old file IDs.
func (c *uploadCache) get(key uploadKey) (uploadedFile, bool) {
	if c == nil {
		return uploadedFile{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.entries[key]
	if !ok {
		return uploadedFile{}, false
	}
	if c.ttl > 0 && c.now().Sub(entry.storedAt) >= c.ttl {
		delete(c.entries, key)
		return uploadedFile{}, false
	}
	return entry.file, true
}

// put stores an upload result, evicting the oldest entry when the cache is
// full.
func (c *uploadCache) put(key uploadKey, file uploadedFile) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	c.evictExpiredLocked(now)
	if c.max > 0 && len(c.entries) >= c.max {
		c.evictOldestLocked()
	}
	c.entries[key] = uploadCacheEntry{file: file, storedAt: now}
}

func (c *uploadCache) evictExpiredLocked(now time.Time) {
	if c.ttl <= 0 {
		return
	}
	for key, entry := range c.entries {
		if now.Sub(entry.storedAt) >= c.ttl {
			delete(c.entries, key)
		}
	}
}

func (c *uploadCache) evictOldestLocked() {
	var (
		oldestKey  uploadKey
		oldestTime time.Time
		found      bool
	)
	for key, entry := range c.entries {
		if !found || entry.storedAt.Before(oldestTime) {
			oldestKey, oldestTime, found = key, entry.storedAt, true
		}
	}
	if found {
		delete(c.entries, oldestKey)
	}
}
