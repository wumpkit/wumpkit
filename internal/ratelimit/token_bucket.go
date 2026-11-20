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

package ratelimit

import (
	"sync"
	"time"
)

// ErrBucketExhausted is returned by Bucket.Add when no tokens are available
// and the caller must wait until the bucket resets.
var ErrBucketExhausted = errBucketExhausted{}

type errBucketExhausted struct{}

func (errBucketExhausted) Error() string { return "rate limit bucket exhausted" }

// Bucket is a generic rate limiting token bucket interface used for the global rate limit gate.
type Bucket interface {
	// Capacity returns the maximum number of tokens in the bucket.
	Capacity() uint
	// Remaining returns the current number of available tokens.
	Remaining() uint
	// Reset returns the time at which the bucket will next replenish.
	Reset() time.Time
	// Add attempts to consume the specified number of tokens.
	// Returns ErrBucketExhausted if insufficient tokens are available.
	Add(amount uint) error
}

// tokenBucket is a synchronized fixed-window counter suitable for Discord's global 50 req/s limit.
type tokenBucket struct {
	mu          sync.Mutex
	capacity    uint64
	rateNano    int64
	remaining   int64
	resetAtNano int64
}

// NewTokenBucket creates a new token bucket with the given capacity and replenishment rate.
// The bucket starts fully replenished.
func NewTokenBucket(capacity uint, rate time.Duration) Bucket {
	return &tokenBucket{
		capacity:    uint64(capacity),
		rateNano:    rate.Nanoseconds(),
		remaining:   int64(capacity),
		resetAtNano: time.Now().Add(rate).UnixNano(),
	}
}

// Capacity returns the maximum number of tokens in the bucket.
func (b *tokenBucket) Capacity() uint {
	return uint(b.capacity)
}

// Remaining returns the current number of available tokens after replenishing if needed.
func (b *tokenBucket) Remaining() uint {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.replenishLocked(time.Now().UnixNano())
	if b.remaining < 0 {
		return 0
	}
	return uint(b.remaining)
}

// Reset returns the time at which the bucket will next replenish.
func (b *tokenBucket) Reset() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.replenishLocked(time.Now().UnixNano())
	return time.Unix(0, b.resetAtNano)
}

func (b *tokenBucket) replenishLocked(now int64) {
	if now >= b.resetAtNano {
		b.resetAtNano = now + b.rateNano
		b.remaining = int64(b.capacity)
	}
}

// Add attempts to consume the specified number of tokens from the bucket.
// Returns nil on success, or ErrBucketExhausted if insufficient tokens are available.
func (b *tokenBucket) Add(amount uint) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.replenishLocked(time.Now().UnixNano())

	req := int64(amount)
	if b.remaining < req {
		return ErrBucketExhausted
	}
	b.remaining -= req
	return nil
}
