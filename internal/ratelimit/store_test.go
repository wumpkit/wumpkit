package ratelimit

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMemoryStore_ReserveDoesNotLeakMissingKeys(t *testing.T) {
	store := NewMemoryStore()

	for i := range 100 {
		key := fmt.Sprintf("missing-route-%d", i)
		wait := store.Reserve(key)
		assert.Zero(t, wait)
		_, ok := store.GetBucket(key)
		assert.False(t, ok, "Reserve on unseen bucket must not insert a zero BucketState")
	}
	assert.Equal(t, 0, store.buckets.Len())
}

func TestMemoryStore_ReserveExpiredZeroLimit(t *testing.T) {
	store := NewMemoryStore()
	store.SetBucket("zero-limit", BucketState{
		Limit:     0,
		Remaining: 0,
		ResetAt:   time.Now().Add(-time.Second),
	})

	wait := store.Reserve("zero-limit")
	assert.Zero(t, wait)
	state, ok := store.GetBucket("zero-limit")
	require.True(t, ok)
	assert.Zero(t, state.Remaining)
	assert.True(t, state.ResetAt.IsZero())
}

func TestMemoryStore_CleanupRemovesZeroResetAtAndStaleHashes(t *testing.T) {
	store := NewMemoryStore()
	now := time.Now()

	store.buckets.Set("stale-zero-reset", bucketEntry{
		state:    BucketState{Limit: 5, Remaining: 4},
		lastSeen: now.Add(-10 * time.Minute),
	})
	store.buckets.Set("fresh-zero-reset", bucketEntry{
		state:    BucketState{Limit: 5, Remaining: 4},
		lastSeen: now,
	})
	store.bucketHashes.Set("GET /old", hashEntry{
		hash:     "h1",
		lastUsed: now.Add(-2 * time.Hour),
	})
	store.bucketHashes.Set("GET /fresh", hashEntry{
		hash:     "h2",
		lastUsed: now,
	})

	store.Cleanup()

	_, ok := store.GetBucket("stale-zero-reset")
	assert.False(t, ok, "zero-ResetAt bucket past grace period must be cleaned up")
	_, ok = store.GetBucket("fresh-zero-reset")
	assert.True(t, ok, "recent zero-ResetAt bucket must remain")

	_, ok = store.GetBucketHash("GET /old")
	assert.False(t, ok, "stale bucketHash mapping must be cleaned up")
	hash, ok := store.GetBucketHash("GET /fresh")
	assert.True(t, ok, "fresh bucketHash mapping must remain")
	assert.Equal(t, "h2", hash)
}
