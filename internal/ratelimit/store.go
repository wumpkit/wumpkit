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
	"sync/atomic"
	"time"

	"github.com/wumpkit/wumpkit/internal/shardedmap"
)

// BucketState represents the quota state for a Discord rate limit bucket.
type BucketState struct {
	Limit      int64     // Maximum requests allowed in the window.
	Remaining  int64     // Remaining requests in the current window.
	ResetAt    time.Time // Time at which the bucket resets.
	BucketHash string    // Opaque bucket identifier from Discord.
}

// Store abstracts the storage of rate limit bucket states and global locks.
// Implementations must be safe for concurrent use.
//
// The default implementation is MemoryStore (single-process).
// For multi-cluster deployments, use an external store (e.g. Redis).
type Store interface {
	// Reserve atomically checks and consumes 1 quota token from the bucket.
	// Returns 0 if quota was available, or waitDuration > 0 if caller must sleep until reset.
	Reserve(bucketKey string) (waitDuration time.Duration)

	// SetBucket stores the bucket state for the given key.
	SetBucket(bucketKey string, state BucketState)

	// GetBucket retrieves the bucket state for the given key.
	GetBucket(bucketKey string) (BucketState, bool)

	// GetGlobalLock returns the time until which all requests should be paused.
	// Returns zero time if no global lock is active.
	GetGlobalLock() time.Time

	// SetGlobalLock sets a global pause until the given time.
	// Implementations should only advance the lock (never move it backwards).
	SetGlobalLock(until time.Time)

	// GetBucketHash returns the Discord bucket hash mapped to the given optimistic route key.
	GetBucketHash(optimisticKey string) (string, bool)

	// SetBucketHash maps an optimistic route key to a Discord bucket hash.
	SetBucketHash(optimisticKey, bucketHash string)
}

const (
	bucketGracePeriod = 5 * time.Minute
	bucketHashTTL     = 1 * time.Hour
	hashTouchInterval = 1 * time.Minute
)

type bucketEntry struct {
	state    BucketState
	lastSeen time.Time
}

type hashEntry struct {
	hash     string
	lastUsed time.Time
}

// MemoryStore is a high-performance, single-process Store implementation using sharded
// concurrent maps and atomic operations for minimal lock contention.
type MemoryStore struct {
	buckets      shardedmap.Map[string, bucketEntry]
	bucketHashes shardedmap.Map[string, hashEntry]
	globalLock   atomic.Pointer[time.Time]
	writes       atomic.Uint64
}

// NewMemoryStore creates a new in-memory rate limit store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		buckets:      shardedmap.New[string, bucketEntry](64),
		bucketHashes: shardedmap.New[string, hashEntry](32),
	}
}

// Reserve atomically checks and consumes 1 quota token from the bucket.
// Returns 0 if quota was available, or a positive duration if the caller must wait.
//
// When the bucket has expired (now > ResetAt), remaining is restored to the bucket limit
// and ResetAt is cleared (set to zero time). The next Update() from Discord's response
// will re-establish the correct window timing.
func (s *MemoryStore) Reserve(bucketKey string) time.Duration {
	var wait time.Duration
	s.buckets.ModifyIfPresent(bucketKey, func(entry bucketEntry) bucketEntry {
		now := time.Now()
		state := entry.state
		entry.lastSeen = now

		// bucket has expired — reset remaining and clear the window
		// the next Update() call will set a fresh ResetAt from Discord's headers
		if !state.ResetAt.IsZero() && now.After(state.ResetAt) {
			state.Remaining = max(state.Limit, 0)
			state.ResetAt = time.Time{}
		} else if state.Remaining <= 0 && !state.ResetAt.IsZero() {
			wait = max(0, time.Until(state.ResetAt))
			return entry
		}

		if state.Remaining > 0 {
			state.Remaining--
		}
		entry.state = state
		wait = 0
		return entry
	})
	return wait
}

// GetBucket retrieves the bucket state for the given key.
func (s *MemoryStore) GetBucket(bucketKey string) (BucketState, bool) {
	entry, ok := s.buckets.Get(bucketKey)
	if !ok {
		return BucketState{}, false
	}
	return entry.state, true
}

// SetBucket stores the bucket state for the given key.
func (s *MemoryStore) SetBucket(bucketKey string, state BucketState) {
	s.buckets.Set(bucketKey, bucketEntry{
		state:    state,
		lastSeen: time.Now(),
	})
	// periodically sweep expired buckets so long-lived processes stay bounded
	if s.writes.Add(1)%4096 == 0 {
		s.Cleanup()
	}
}

// GetGlobalLock returns the time until which all requests should be paused.
// Returns zero time if no global lock is active.
func (s *MemoryStore) GetGlobalLock() time.Time {
	p := s.globalLock.Load()
	if p == nil {
		return time.Time{}
	}
	return *p
}

// SetGlobalLock sets a global pause until the given time.
// Uses CAS to ensure the lock only advances forward (never moves backwards).
func (s *MemoryStore) SetGlobalLock(until time.Time) {
	for {
		cur := s.globalLock.Load()
		if cur != nil && !until.After(*cur) {
			return
		}
		next := until
		if s.globalLock.CompareAndSwap(cur, &next) {
			return
		}
	}
}

// GetBucketHash returns the Discord bucket hash mapped to the given optimistic route key.
func (s *MemoryStore) GetBucketHash(optimisticKey string) (string, bool) {
	entry, ok := s.bucketHashes.Get(optimisticKey)
	if !ok {
		return "", false
	}
	now := time.Now()
	if now.Sub(entry.lastUsed) >= hashTouchInterval {
		s.bucketHashes.ModifyIfPresent(optimisticKey, func(cur hashEntry) hashEntry {
			cur.lastUsed = now
			return cur
		})
	}
	return entry.hash, true
}

// SetBucketHash maps an optimistic route key to a Discord bucket hash.
func (s *MemoryStore) SetBucketHash(optimisticKey, bucketHash string) {
	s.bucketHashes.Set(optimisticKey, hashEntry{
		hash:     bucketHash,
		lastUsed: time.Now(),
	})
	if s.writes.Add(1)%4096 == 0 {
		s.Cleanup()
	}
}

func isBucketExpired(entry bucketEntry, now time.Time) bool {
	if !entry.state.ResetAt.IsZero() {
		return now.After(entry.state.ResetAt.Add(bucketGracePeriod))
	}
	return now.After(entry.lastSeen.Add(bucketGracePeriod))
}

// Cleanup removes expired bucket entries and stale route-to-bucket-hash mappings
// to prevent unbounded memory growth.
// This method is only available on MemoryStore (not on the Store interface)
// to avoid breaking external Store implementations.
func (s *MemoryStore) Cleanup() {
	now := time.Now()

	// collect candidate keys first (Range holds a read lock per shard), then
	// re-check and delete atomically under the shard write lock via ComputeDelete
	var expiredBuckets []string
	s.buckets.Range(func(key string, entry bucketEntry) bool {
		if isBucketExpired(entry, now) {
			expiredBuckets = append(expiredBuckets, key)
		}
		return true
	})

	for _, key := range expiredBuckets {
		s.buckets.ComputeDelete(key, func(entry bucketEntry, exists bool) (bucketEntry, bool) {
			if !exists {
				return entry, false
			}
			return entry, !isBucketExpired(entry, now)
		})
	}

	var expiredHashes []string
	s.bucketHashes.Range(func(key string, entry hashEntry) bool {
		if now.After(entry.lastUsed.Add(bucketHashTTL)) {
			expiredHashes = append(expiredHashes, key)
		}
		return true
	})

	for _, key := range expiredHashes {
		s.bucketHashes.ComputeDelete(key, func(entry hashEntry, exists bool) (hashEntry, bool) {
			if !exists {
				return entry, false
			}
			return entry, !now.After(entry.lastUsed.Add(bucketHashTTL))
		})
	}
}
