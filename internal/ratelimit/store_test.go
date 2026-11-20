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
