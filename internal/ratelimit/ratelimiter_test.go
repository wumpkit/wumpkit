package ratelimit

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLimiter_BasicWaitAndUpdate(t *testing.T) {
	limiter := New()

	ctx := context.Background()
	route := "/channels/123456789012345678/messages"
	method := "POST"

	// 1. initial wait should proceed immediately
	start := time.Now()
	err := limiter.Wait(ctx, route, method)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), start, 50*time.Millisecond)

	// 2. simulate Discord response headers
	headers := make(http.Header)
	headers.Set("X-RateLimit-Limit", "5")
	headers.Set("X-RateLimit-Remaining", "4")
	headers.Set("X-RateLimit-Reset-After", "1.5")
	headers.Set("X-RateLimit-Bucket", "hash123")

	limiter.Update(route, method, headers, 200)

	// verify bucket state
	hash, ok := limiter.store.GetBucketHash(NormalizeRoute(route, method))
	assert.True(t, ok)
	assert.Equal(t, "hash123", hash)

	state, ok := limiter.store.GetBucket("123456789012345678:hash123")
	assert.True(t, ok)
	assert.Equal(t, int64(5), state.Limit)
	assert.Equal(t, int64(4), state.Remaining)
	assert.Equal(t, "hash123", state.BucketHash)
}

func TestLimiter_BlocksWhenRemainingZero(t *testing.T) {
	limiter := New()
	ctx := context.Background()
	route := "/channels/123456789012345678/messages"
	method := "POST"

	// set remaining to 0 with reset in 100ms
	headers := make(http.Header)
	headers.Set("X-RateLimit-Limit", "5")
	headers.Set("X-RateLimit-Remaining", "0")
	headers.Set("X-RateLimit-Reset-After", "0.1") // 100ms
	headers.Set("X-RateLimit-Bucket", "hashZero")
	limiter.Update(route, method, headers, 200)

	start := time.Now()
	err := limiter.Wait(ctx, route, method)
	require.NoError(t, err)
	elapsed := time.Since(start)

	assert.GreaterOrEqual(t, elapsed, 80*time.Millisecond)
}

func TestLimiter_GlobalRateLimit(t *testing.T) {
	limiter := New()
	ctx := context.Background()
	route := "/guilds/123456789012345678"
	method := "GET"

	// set global rate limit pause for 100ms
	headers := make(http.Header)
	headers.Set("X-RateLimit-Global", "true")
	headers.Set("Retry-After", "0.1") // 100ms
	limiter.Update(route, method, headers, 429)

	start := time.Now()
	err := limiter.Wait(ctx, route, method)
	require.NoError(t, err)
	elapsed := time.Since(start)

	assert.GreaterOrEqual(t, elapsed, 80*time.Millisecond)
}

func TestLimiter_ContextCancellation(t *testing.T) {
	limiter := New()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	route := "/channels/123456789012345678/messages"
	method := "POST"

	// set remaining to 0 with long reset (5 seconds)
	headers := make(http.Header)
	headers.Set("X-RateLimit-Limit", "5")
	headers.Set("X-RateLimit-Remaining", "0")
	headers.Set("X-RateLimit-Reset-After", "5.0")
	limiter.Update(route, method, headers, 200)

	err := limiter.Wait(ctx, route, method)
	require.Error(t, err)
	assert.Equal(t, context.DeadlineExceeded, err)
}

func TestLimiter_ConcurrentRequests(t *testing.T) {
	limiter := New()
	ctx := context.Background()
	route := "/channels/123456789012345678/messages"
	method := "POST"

	var wg sync.WaitGroup
	workers := 10
	wg.Add(workers)

	for range workers {
		go func() {
			defer wg.Done()
			err := limiter.Wait(ctx, route, method)
			assert.NoError(t, err)
		}()
	}

	wg.Wait()
}

func TestLimiter_InteractionRouteBypassesGlobalBucket(t *testing.T) {
	// create a limiter with global limit of 1 to easily exhaust it
	limiter := New(WithGlobalLimit(1))
	ctx := context.Background()

	// exhaust the single global token with a regular route
	err := limiter.Wait(ctx, "/guilds/103039963636301824", "GET")
	require.NoError(t, err)

	// interaction route must proceed immediately despite exhausted global bucket
	start := time.Now()
	err = limiter.Wait(ctx, "/interactions/203039963636301824/token/callback", "POST")
	require.NoError(t, err)
	elapsed := time.Since(start)

	assert.Less(
		t,
		elapsed,
		50*time.Millisecond,
		"interaction route should not wait for global bucket",
	)
}

func TestLimiter_Shared429MissingRemainingClampsZero(t *testing.T) {
	limiter := New()
	route := "/channels/123456789012345678/messages"

	h := make(http.Header)
	h.Set("Retry-After", "0.08")
	h.Set("X-RateLimit-Bucket", "sharedBucketNoRem")
	h.Set("X-RateLimit-Scope", "shared")
	limiter.Update(route, "POST", h, http.StatusTooManyRequests)

	start := time.Now()
	require.NoError(t, limiter.Wait(context.Background(), route, "POST"))
	assert.GreaterOrEqual(t, time.Since(start), 60*time.Millisecond)
}

func TestNormalizeRoute_DistinguishesHTTPMethods(t *testing.T) {
	getRoute := NormalizeRoute("/channels/123456789012345678/messages", "GET")
	postRoute := NormalizeRoute("/channels/123456789012345678/messages", "POST")
	patchRoute := NormalizeRoute("/channels/123456789012345678/messages", "PATCH")
	delRoute := NormalizeRoute("/channels/123456789012345678/messages", "DELETE")

	assert.NotEqual(t, getRoute, postRoute)
	assert.NotEqual(t, postRoute, patchRoute)
	assert.NotEqual(t, patchRoute, delRoute)
}

func TestMajorParam_SeparatesInteractionFollowups(t *testing.T) {
	p1 := majorParam("POST /webhooks/100000000000000000/111111111111111111/messages/@original")
	p2 := majorParam("POST /webhooks/100000000000000000/222222222222222222/messages/@original")
	pWebhook := majorParam("POST /webhooks/100000000000000000/!/messages/333333333333333333")

	assert.Equal(t, "100000000000000000:111111111111111111", p1)
	assert.Equal(t, "100000000000000000:222222222222222222", p2)
	assert.NotEqual(t, p1, p2)
	assert.Equal(t, "100000000000000000", pWebhook)
}

func TestLimiter_Global429DoesNotOverwriteRouteBucket(t *testing.T) {
	limiter := New()
	route := "/channels/123456789012345678/messages"

	okHeaders := make(http.Header)
	okHeaders.Set("X-RateLimit-Limit", "5")
	okHeaders.Set("X-RateLimit-Remaining", "4")
	okHeaders.Set("X-RateLimit-Reset-After", "2.0")
	okHeaders.Set("X-RateLimit-Bucket", "routeHash")
	limiter.Update(route, "POST", okHeaders, http.StatusOK)

	globalHeaders := make(http.Header)
	globalHeaders.Set("X-RateLimit-Global", "true")
	globalHeaders.Set("Retry-After", "0.5")
	limiter.Update(route, "POST", globalHeaders, http.StatusTooManyRequests)

	state, ok := limiter.store.GetBucket("123456789012345678:routeHash")
	require.True(t, ok)
	assert.Equal(t, int64(5), state.Limit)
	assert.Equal(t, int64(4), state.Remaining)
	assert.True(t, limiter.store.GetGlobalLock().After(time.Now()))
}

func TestLimiter_OutOfOrder200DoesNotClobberActive429(t *testing.T) {
	limiter := New()
	route := "/channels/123456789012345678/messages"

	h429 := make(http.Header)
	h429.Set("X-RateLimit-Limit", "5")
	h429.Set("X-RateLimit-Remaining", "0")
	h429.Set("Retry-After", "2.0")
	h429.Set("X-RateLimit-Bucket", "b429")
	limiter.Update(route, "POST", h429, http.StatusTooManyRequests)

	before, ok := limiter.store.GetBucket("123456789012345678:b429")
	require.True(t, ok)
	assert.Zero(t, before.Remaining)

	h200 := make(http.Header)
	h200.Set("X-RateLimit-Limit", "5")
	h200.Set("X-RateLimit-Remaining", "4")
	h200.Set("X-RateLimit-Reset-After", "0.2")
	h200.Set("X-RateLimit-Bucket", "b429")
	limiter.Update(route, "POST", h200, http.StatusOK)

	after, ok := limiter.store.GetBucket("123456789012345678:b429")
	require.True(t, ok)
	assert.Zero(t, after.Remaining, "out-of-order 200 must not clear active 429 lockout")
	assert.Equal(t, before.ResetAt, after.ResetAt)
}

func TestParseHeaders_RejectsInvalidDurations(t *testing.T) {
	for _, bad := range []string{"NaN", "+Inf", "-Inf", "-5"} {
		h := make(http.Header)
		h.Set("Retry-After", bad)
		info := ParseHeaders(h, http.StatusTooManyRequests)
		assert.Zero(t, info.ResetAfter, "invalid Retry-After %q must yield 0 duration", bad)
	}

	hHuge := make(http.Header)
	hHuge.Set("Retry-After", "1e20")
	info := ParseHeaders(hHuge, http.StatusTooManyRequests)
	assert.Equal(t, maxResetDuration, info.ResetAfter)
}
