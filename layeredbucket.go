package ccache

import (
	"sync"
	"time"
)

type layeredBucket[T any] struct {
	sync.RWMutex
	buckets map[string]*bucket[T]
}

func (b *layeredBucket[T]) itemCount() int {
	count := 0
	b.RLock()
	defer b.RUnlock()
	for _, b := range b.buckets {
		count += b.itemCount()
	}
	return count
}

func (b *layeredBucket[T]) get(primary, secondary string) *Item[T] {
	bucket := b.getSecondaryBucket(primary)
	if bucket == nil {
		return nil
	}
	return bucket.get(secondary)
}

func (b *layeredBucket[T]) getSecondaryBucket(primary string) *bucket[T] {
	b.RLock()
	bucket, exists := b.buckets[primary]
	b.RUnlock()
	if !exists {
		return nil
	}
	return bucket
}

func (b *layeredBucket[T]) set(primary, secondary string, value T, duration time.Duration, track bool) (*Item[T], *Item[T]) {
	b.Lock()
	defer b.Unlock()
	bkt, exists := b.buckets[primary]
	if !exists {
		bkt = &bucket[T]{lookup: make(map[string]*Item[T])}
		b.buckets[primary] = bkt
	}
	item, existing := bkt.set(secondary, value, duration, track)
	item.group = primary
	return item, existing
}

func (b *layeredBucket[T]) remove(primary, secondary string) *Item[T] {
	b.Lock()
	defer b.Unlock()
	bucket, exists := b.buckets[primary]
	if !exists {
		return nil
	}
	item := bucket.remove(secondary)
	b.reclaimEmptySecondaryBucket(primary, bucket)
	return item
}

func (b *layeredBucket[T]) delete(primary, secondary string) {
	b.Lock()
	defer b.Unlock()
	bucket, exists := b.buckets[primary]
	if !exists {
		return
	}
	bucket.delete(secondary)
	b.reclaimEmptySecondaryBucket(primary, bucket)
}

func (b *layeredBucket[T]) deletePrefix(primary, prefix string, deletables chan *Item[T]) int {
	b.Lock()
	defer b.Unlock()
	bucket, exists := b.buckets[primary]
	if !exists {
		return 0
	}
	removed := bucket.deletePrefix(prefix, deletables)
	b.reclaimEmptySecondaryBucket(primary, bucket)
	return removed
}

func (b *layeredBucket[T]) deleteFunc(primary string, matches func(key string, item *Item[T]) bool, deletables chan *Item[T]) int {
	b.Lock()
	defer b.Unlock()
	bucket, exists := b.buckets[primary]
	if !exists {
		return 0
	}
	removed := bucket.deleteFunc(matches, deletables)
	b.reclaimEmptySecondaryBucket(primary, bucket)
	return removed
}

func (b *layeredBucket[T]) deleteAll(primary string, deletables chan *Item[T]) bool {
	b.Lock()
	defer b.Unlock()
	bucket, exists := b.buckets[primary]
	if !exists {
		return false
	}

	bucket.Lock()
	for key, item := range bucket.lookup {
		delete(bucket.lookup, key)
		deletables <- item
	}
	bucket.Unlock()

	b.reclaimEmptySecondaryBucket(primary, bucket)
	return true
}

func (b *layeredBucket[T]) forEachFunc(primary string, matches func(key string, item *Item[T]) bool) {
	b.RLock()
	bucket, exists := b.buckets[primary]
	b.RUnlock()
	if exists {
		bucket.forEachFunc(matches)
	}
}

// we expect the caller to have acquired a write lock
func (b *layeredBucket[T]) clear() {
	for _, bucket := range b.buckets {
		bucket.clear()
	}
	b.buckets = make(map[string]*bucket[T])
}

// reclaimEmptySecondaryBucket detaches an empty secondary bucket from the
// primary map. The emptiness check and the detachment run under the layered
// bucket's write lock, so no writer can re-populate the bucket in between. Only
// the secondary bucket currently registered for the given primary key is
// ever removed.
func (b *layeredBucket[T]) reclaimEmptySecondaryBucket(primary string, bucket *bucket[T]) {
	if len(bucket.lookup) != 0 {
		return
	}
	if current, exists := b.buckets[primary]; exists && current == bucket {
		delete(b.buckets, primary)
	}
}
