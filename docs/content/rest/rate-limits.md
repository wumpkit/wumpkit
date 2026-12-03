---
title: "Rate Limiting & Buckets"
weight: 2
---

# Rate Limiting & Buckets

Discord uses bucket-based rate limits on REST endpoints. Each route group allows a fixed number of requests inside a reset window.

Wumpkit includes a **pre-emptive rate limiter**. Instead of blindly hitting HTTP `429 Too Many Requests` responses, Wumpkit tracks remaining requests per bucket and waits before sending the next request when a bucket hits `0`.

## How Buckets Work

Discord rate limits are grouped by route pattern and major parameters:
- Channel routes like `/channels/{channel_id}/messages` share limits per `channel_id`.
- Guild routes share limits per `guild_id`.
- Webhook routes share limits per `webhook_id`.

Wumpkit normalizes endpoint URLs so numeric IDs on non-major parameters collapse into the same route bucket, while keeping major parameters separate.

On every response, Wumpkit reads:
- `X-RateLimit-Bucket`: Discord's bucket hash
- `X-RateLimit-Limit`: Max requests per window
- `X-RateLimit-Remaining`: Remaining requests
- `X-RateLimit-Reset-After`: Seconds until reset

If Discord still returns an HTTP `429` (for example, a shared resource limit or global limit), Wumpkit reads both the `Retry-After` header and the JSON body (`retry_after` and `global`) as a fallback, sleeps with small jitter, and retries within `MaxRetries`.

## Pluggable Rate Limit Stores

Rate limit tracking uses the `RateLimitStore` interface.

### In-Memory Store (Default)

For single-process bots, Wumpkit uses `NewMemoryRateLimitStore()` by default with zero setup.

### Redis Store (Multi-Process Setup)

If you run multiple bot processes or separate REST workers against the same bot token, use the Redis store in `github.com/wumpkit/wumpkit/extra/redis` so every process shares the same rate limit state (backed by optimistic locking via Redis `WATCH` and `TxPipelined`):

```go
package main

import (
	"context"
	"os"

	goredis "github.com/redis/go-redis/v9"
	"github.com/wumpkit/wumpkit"
	wumpredis "github.com/wumpkit/wumpkit/extra/redis"
)

func newClusterBot(ctx context.Context) *wumpkit.Client {
	rdb := goredis.NewClient(&goredis.Options{
		Addr: "localhost:6379",
	})

	redisStore := wumpredis.NewRedisRateLimitStore(rdb, "wumpkit:ratelimit:")

	return wumpkit.New(
		ctx,
		wumpkit.WithToken(os.Getenv("DISCORD_TOKEN")),
		wumpkit.WithRequesterConfig(wumpkit.RequesterConfig{
			RateLimitStore: redisStore,
		}),
	)
}
```
