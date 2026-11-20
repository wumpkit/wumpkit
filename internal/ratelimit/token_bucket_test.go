package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestTokenBucket_ConcurrentWindowBound(t *testing.T) {
	b := NewTokenBucket(25, 250*time.Millisecond)
	var consumed atomic.Int64
	var wg sync.WaitGroup

	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				_ = b.Remaining()
				_ = b.Reset()
				if err := b.Add(1); err == nil {
					consumed.Add(1)
				}
			}
		}()
	}
	wg.Wait()

	assert.LessOrEqual(t, consumed.Load(), int64(25))
}
