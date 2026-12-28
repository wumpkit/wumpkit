/************************************************************************************
 *
 * wumpkit, A Lightweight Go library for Discord API
 *
 * SPDX-License-Identifier: BSD-3-Clause
 *
 * Copyright 2025 Marouane Souiri
 *
 * Licensed under the BSD-3-Clause License.
 * See the LICENSE file for details.
 *
 ************************************************************************************/

// Package ratelimit implements Discord REST API rate limiting with a two-tier design:
//
//  1. A global token bucket enforcing Discord's 50 requests/second limit (with exemptions
//     for interaction endpoints per Discord documentation).
//  2. Per-route bucket tracking using optimistic path normalization and Discord's
//     X-RateLimit-Bucket header for dynamic bucket discovery.
//
// The package uses lock-free atomics for the global bucket and sharded concurrent maps
// for per-route state, achieving high throughput with minimal contention under concurrent load.
package ratelimit

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// Limiter orchestrates pre-request rate limit checks combining a global token bucket
// with per-route bucket state managed through a pluggable Store.
type Limiter struct {
	store        Store
	globalBucket Bucket
}

// Option configures a Limiter during construction.
type Option func(*Limiter)

// WithStore sets a custom Store implementation for rate limit state persistence.
// Pass nil to keep the default in-memory store.
func WithStore(store Store) Option {
	return func(l *Limiter) {
		if store != nil {
			l.store = store
		}
	}
}

// WithGlobalLimit sets the global requests-per-second limit.
// Defaults to 50 per Discord documentation.
func WithGlobalLimit(limit uint) Option {
	return func(l *Limiter) {
		if limit > 0 {
			l.globalBucket = NewTokenBucket(limit, 1*time.Second)
		}
	}
}

// New creates a new Limiter with the given options.
// Default configuration: in-memory store, 50 req/s global limit.
func New(opts ...Option) *Limiter {
	l := &Limiter{
		store:        NewMemoryStore(),
		globalBucket: NewTokenBucket(50, 1*time.Second),
	}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// bucketPath computes the normalized bucket path without caching so message-age rules
// stay accurate and distinct IDs cannot grow an unbounded map
func (l *Limiter) bucketPath(route, method string) string {
	return NormalizeRoute(route, method)
}

// resolveBucketKey maps a normalized route path to a composite bucket key combining
// the Discord bucket hash with the route's major parameter.
func (l *Limiter) resolveBucketKey(bPath string) string {
	hash, ok := l.store.GetBucketHash(bPath)
	if !ok || hash == "" {
		return bPath
	}

	major := majorParam(bPath)
	if major != "" && major != "!" {
		return major + ":" + hash
	}
	return hash
}

// majorParam extracts the major parameter from a normalized route key (optionally prefixed with "METHOD ").
// For interaction followup webhooks (/webhooks/{app_id}/{interaction_id}/...), both app_id and interaction_id
// are included so followups for different interactions do not collapse into the same bucket.
func majorParam(bPath string) string {
	if _, path, ok := strings.Cut(bPath, " "); ok {
		bPath = path
	}
	if len(bPath) == 0 || bPath[0] != '/' {
		return ""
	}
	rest := bPath[1:]

	resource, afterResource, ok := strings.Cut(rest, "/")
	if !ok {
		return ""
	}

	major, afterMajor, hasMore := strings.Cut(afterResource, "/")
	if resource == MajorWebhooks && hasMore {
		sub, _, _ := strings.Cut(afterMajor, "/")
		if IsSnowflake(sub) {
			return major + ":" + sub
		}
	}
	return major
}

// Wait blocks until the caller is permitted to send a request to the given route.
// It enforces both the global rate limit (50 req/s, skipped for interaction endpoints)
// and per-route bucket limits. Returns ctx.Err() if the context is cancelled while waiting.
func (l *Limiter) Wait(ctx context.Context, route, method string) error {
	if ctx == nil {
		ctx = context.Background()
	}

	bPath := l.bucketPath(route, method)
	isInteraction := IsInteractionRoute(bPath)

	// 1. global pause check (skip for interaction endpoints per Discord docs)
	if !isInteraction {
		if globalUntil := l.store.GetGlobalLock(); !globalUntil.IsZero() {
			if wait := time.Until(globalUntil); wait > 0 {
				if err := waitWithContext(ctx, wait); err != nil {
					return err
				}
			}
		}

		// 2. global 50 req/s token bucket (skip for interaction endpoints per Discord docs)
		for {
			if err := l.globalBucket.Add(1); err == nil {
				break
			}
			reset := l.globalBucket.Reset()
			wait := time.Until(reset)
			if wait <= 0 {
				continue
			}
			if err := waitWithContext(ctx, wait); err != nil {
				return err
			}
		}
	}

	// 3. per-route bucket check (applies to all routes including interactions)
	bucketKey := l.resolveBucketKey(bPath)

	for {
		if !isInteraction {
			if globalUntil := l.store.GetGlobalLock(); !globalUntil.IsZero() {
				if wait := time.Until(globalUntil); wait > 0 {
					if err := waitWithContext(ctx, wait); err != nil {
						return err
					}
					continue
				}
			}
		}

		waitDuration := l.store.Reserve(bucketKey)
		if waitDuration <= 0 {
			break
		}

		if err := waitWithContext(ctx, waitDuration); err != nil {
			return err
		}
	}

	return nil
}

func waitWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Update processes Discord rate limit response headers and updates internal state.
// Must be called after every HTTP response to keep bucket state synchronized.
func (l *Limiter) Update(route, method string, headers http.Header, statusCode int) {
	if headers == nil {
		return
	}

	info := ParseHeaders(headers, statusCode)
	bPath := l.bucketPath(route, method)

	// handle global rate limit: pause all non-interaction requests without overwriting per-route bucket state
	if info.IsGlobal || (statusCode == http.StatusTooManyRequests && info.Scope == "global") {
		until := time.Now().Add(info.ResetAfter)
		l.store.SetGlobalLock(until)
		return
	}

	if info.BucketHash != "" {
		l.store.SetBucketHash(bPath, info.BucketHash)
	}

	bucketKey := l.resolveBucketKey(bPath)

	if info.HasHeaders || statusCode == http.StatusTooManyRequests {
		now := time.Now()
		resetAt := now.Add(info.ResetAfter)
		remaining := info.Remaining

		if statusCode == http.StatusTooManyRequests {
			// shared 429s with positive remaining keep bucket quota, otherwise clamp to 0
			if info.Scope != "shared" || remaining < 0 {
				remaining = 0
			}
		}

		// Do not let an out-of-order response clobber an active lockout with a later ResetAt.
		if existing, ok := l.store.GetBucket(bucketKey); ok {
			if existing.Remaining == 0 && existing.ResetAt.After(now) &&
				existing.ResetAt.After(resetAt) {
				if statusCode != http.StatusTooManyRequests {
					return
				}
				resetAt = existing.ResetAt
			}
		}

		l.store.SetBucket(bucketKey, BucketState{
			Limit:      info.Limit,
			Remaining:  remaining,
			ResetAt:    resetAt,
			BucketHash: info.BucketHash,
		})
	}
}
