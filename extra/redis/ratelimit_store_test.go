package redis_test

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wumpkit/wumpkit"
	wumpkitredis "github.com/wumpkit/wumpkit/extra/redis"
)

func TestRedisRateLimitStore_GlobalLockMonotonicAndReserveExpiry(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	store := wumpkitredis.NewRedisRateLimitStore(rdb)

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
