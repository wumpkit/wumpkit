package shardedmap

import (
	"sync/atomic"
	"testing"
)

func BenchmarkShardedMap_GetParallel(b *testing.B) {
	m := New[int, int](64)
	for i := range 4096 {
		m.Set(i, i)
	}

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var idx int
		for pb.Next() {
			idx++
			_, _ = m.Get(idx & 4095)
		}
	})
}

func BenchmarkShardedMap_SetParallel(b *testing.B) {
	m := New[int, int](64)
	var seq atomic.Int64

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			k := int(seq.Add(1) & 4095)
			m.Set(k, k)
		}
	})
}

func BenchmarkShardedMap_ComputeParallel(b *testing.B) {
	m := New[int, int](64)
	for i := range 1024 {
		m.Set(i, 0)
	}

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var idx int
		for pb.Next() {
			idx++
			m.ModifyIfPresent(idx&1023, func(v int) int {
				return v + 1
			})
		}
	})
}
