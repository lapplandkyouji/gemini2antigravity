package providers

import (
	"testing"
	"time"
)

func TestUploadCacheReusesEntryForSamePayload(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	cache := newUploadCache(30*time.Minute, 4, func() time.Time { return now })
	key := uploadCacheKey("image/png", []byte("pixels"), "account")
	cache.put(key, uploadedFile{ID: "file-1", Name: "shot.png"})

	file, ok := cache.get(key)
	if !ok || file.ID != "file-1" {
		t.Fatalf("get = %#v, %v; want the cached upload", file, ok)
	}
	if _, ok := cache.get(uploadCacheKey("image/png", []byte("other pixels"), "account")); ok {
		t.Fatal("different content must not hit the cache")
	}
	if _, ok := cache.get(uploadCacheKey("image/jpeg", []byte("pixels"), "account")); ok {
		t.Fatal("different MIME type must not hit the cache")
	}
	if _, ok := cache.get(uploadCacheKey("image/png", []byte("pixels"), "another-account")); ok {
		t.Fatal("another account must not reuse the file ID")
	}
}

func TestUploadCacheExpiresEntries(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	cache := newUploadCache(time.Minute, 4, func() time.Time { return now })
	key := uploadCacheKey("image/png", []byte("pixels"), "account")
	cache.put(key, uploadedFile{ID: "file-1"})

	now = now.Add(time.Minute)
	if _, ok := cache.get(key); ok {
		t.Fatal("entry should have expired")
	}
	if _, ok := cache.entries[key]; ok {
		t.Fatal("expired entry should be dropped")
	}
}

func TestUploadCacheEvictsOldestWhenFull(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	cache := newUploadCache(30*time.Minute, 2, func() time.Time { return now })

	first := uploadCacheKey("image/png", []byte("one"), "account")
	cache.put(first, uploadedFile{ID: "one"})
	now = now.Add(time.Second)
	second := uploadCacheKey("image/png", []byte("two"), "account")
	cache.put(second, uploadedFile{ID: "two"})
	now = now.Add(time.Second)
	third := uploadCacheKey("image/png", []byte("three"), "account")
	cache.put(third, uploadedFile{ID: "three"})

	if _, ok := cache.get(first); ok {
		t.Fatal("oldest entry should have been evicted")
	}
	if file, ok := cache.get(second); !ok || file.ID != "two" {
		t.Fatalf("second = %#v, %v; want it retained", file, ok)
	}
	if file, ok := cache.get(third); !ok || file.ID != "three" {
		t.Fatalf("third = %#v, %v; want it retained", file, ok)
	}
	if len(cache.entries) != 2 {
		t.Fatalf("cache holds %d entries, want 2", len(cache.entries))
	}
}

func TestNilUploadCacheIsSafe(t *testing.T) {
	var cache *uploadCache
	cache.put(uploadCacheKey("image/png", []byte("x"), "a"), uploadedFile{ID: "file"})
	if _, ok := cache.get(uploadCacheKey("image/png", []byte("x"), "a")); ok {
		t.Fatal("nil cache must not return an entry")
	}
}
