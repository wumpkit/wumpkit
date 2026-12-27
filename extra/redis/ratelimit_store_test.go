package redis_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wumpkit/wumpkit"
	wumpkitredis "github.com/wumpkit/wumpkit/extra/redis"
)

func TestRedisRateLimitStore_GlobalLockMonotonicAndReserveExpiry(t *testing.T) {
	backend := setupRedisClient(t)
	defer backend.cleanup()

	store := wumpkitredis.NewRedisRateLimitStore(backend.client)

	far := time.Now().Add(10 * time.Second).Truncate(time.Millisecond)
	near := time.Now().Add(1 * time.Second).Truncate(time.Millisecond)

	store.SetGlobalLock(far)
	assert.Equal(t, far.UnixNano(), store.GetGlobalLock().UnixNano())

	// shorter lock must not move the global lock backwards
	store.SetGlobalLock(near)
	assert.Equal(t, far.UnixNano(), store.GetGlobalLock().UnixNano())

	store.SetBucket("exp-key", wumpkit.RateLimitBucketState{
		Limit:     5,
		Remaining: 0,
		ResetAt:   time.Now().Add(-time.Second),
	})
	wait := store.Reserve("exp-key")
	assert.Zero(t, wait)

	state, ok := store.GetBucket("exp-key")
	require.True(t, ok)
	assert.Equal(t, int64(4), state.Remaining)
	assert.True(t, state.ResetAt.IsZero())
}
