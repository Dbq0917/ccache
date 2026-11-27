package ccache

import (
	"testing"
	"time"

	"github.com/karlseguin/ccache/v3/assert"
)

func primaryBucketCount[T any](c *LayeredCache[T], primary string) int {
	bkt := c.bucket(primary)
	bkt.RLock()
	defer bkt.RUnlock()
	secondary, exists := bkt.buckets[primary]
	if !exists {
		return -1
	}
	return len(secondary.lookup)
}

func Test_LayeredCache_ReclaimsEmptySecondaryBucketOnDelete(t *testing.T) {
	cache := newLayered[string]()
	defer cache.Stop()

	cache.Set("spice", "flow", "a value", time.Minute)
	assert.Equal(t, primaryBucketCount(cache, "spice"), 1)

	assert.True(t, cache.Delete("spice", "flow"))
	assert.Equal(t, primaryBucketCount(cache, "spice"), -1)
	assert.Equal(t, cache.ItemCount(), 0)
}

func Test_LayeredCache_KeepsNonEmptySecondaryBucketOnDelete(t *testing.T) {
	cache := newLayered[string]()
	defer cache.Stop()

	cache.Set("spice", "flow", "a value", time.Minute)
	cache.Set("spice", "worm", "another value", time.Minute)
	cache.Delete("spice", "flow")

	assert.Equal(t, primaryBucketCount(cache, "spice"), 1)
	assert.Equal(t, cache.Get("spice", "worm").Value(), "another value")
}

func Test_LayeredCache_ReclaimsEmptySecondaryBucketOnDeleteAll(t *testing.T) {
	cache := newLayered[string]()
	defer cache.Stop()

	cache.Set("spice", "flow", "a value", time.Minute)
	cache.Set("spice", "worm", "another value", time.Minute)

	assert.True(t, cache.DeleteAll("spice"))
	assert.Equal(t, primaryBucketCount(cache, "spice"), -1)
	assert.Equal(t, cache.ItemCount(), 0)
}

func Test_LayeredCache_ReclaimsEmptySecondaryBucketOnDeletePrefix(t *testing.T) {
	cache := newLayered[string]()
	defer cache.Stop()

	cache.Set("spice", "aaa", "1", time.Minute)
	cache.Set("spice", "aab", "2", time.Minute)

	assert.Equal(t, cache.DeletePrefix("spice", "aa"), 2)
	assert.Equal(t, primaryBucketCount(cache, "spice"), -1)
}

func Test_LayeredCache_ReclaimsEmptySecondaryBucketOnDeleteFunc(t *testing.T) {
	cache := newLayered[int]()
	defer cache.Stop()

	cache.Set("spice", "a", 1, time.Minute)
	cache.Set("spice", "b", 2, time.Minute)

	assert.Equal(t, cache.DeleteFunc("spice", func(key string, item *Item[int]) bool {
		return true
	}), 2)
	assert.Equal(t, primaryBucketCount(cache, "spice"), -1)
}

func Test_SecondaryCache_RebindsAfterReclaim(t *testing.T) {
	cache := newLayered[string]()
	defer cache.Stop()

	sCache := cache.GetOrCreateSecondaryCache("spice")
	sCache.Set("flow", "a value", time.Minute)
	assert.Equal(t, primaryBucketCount(cache, "spice"), 1)

	cache.Delete("spice", "flow")
	assert.Equal(t, primaryBucketCount(cache, "spice"), -1)

	// The handle was handed out before the bucket got reclaimed. Writing
	// through it must re-attach a bucket instead of writing to the detached one.
	sCache.Set("worm", "another value", time.Minute)
	assert.Equal(t, primaryBucketCount(cache, "spice"), 1)
	assert.Equal(t, sCache.Get("worm").Value(), "another value")
	assert.Equal(t, cache.Get("spice", "worm").Value(), "another value")

	sCache.Delete("worm")
	assert.Equal(t, primaryBucketCount(cache, "spice"), -1)
}

func Test_SecondaryCache_ReclaimDoesNotAffectSiblingPrimary(t *testing.T) {
	cache := newLayered[string]()
	defer cache.Stop()

	cache.Set("spice", "flow", "a", time.Minute)
	cache.Set("leto", "sister", "b", time.Minute)

	cache.Delete("spice", "flow")
	assert.Equal(t, primaryBucketCount(cache, "spice"), -1)
	assert.Equal(t, primaryBucketCount(cache, "leto"), 1)
	assert.Equal(t, cache.Get("leto", "sister").Value(), "b")
}
