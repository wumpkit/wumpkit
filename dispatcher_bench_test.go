package wumpkit

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func BenchmarkShardQueue_EnqueuePop(b *testing.B) {
	q := newShardQueue()
	task := eventTask{
		shardID:   0,
		eventName: string(GatewayEventMessageCreate),
		data:      []byte(`{"id":"1","channel_id":"2","content":"hi"}`),
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, ok := q.pop(); !ok {
				return
			}
		}
	}()

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		q.enqueue(task)
	}
	q.close()
	<-done
}

func BenchmarkDispatcher_DispatchSequential(b *testing.B) {
	d := newDispatcher(
		context.Background(),
		nil,
		slog.New(slog.DiscardHandler),
		HandlersExecutionSequential,
	)
	defer d.Shutdown(5 * time.Second)

	var handled atomic.Int64
	d.OnMessageCreate(func(ctx context.Context, evt MessageCreateEvent) {
		handled.Add(1)
	})

	payload := []byte(`{"id":"123","channel_id":"456","content":"benchmark"}`)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		d.Dispatch(0, string(GatewayEventMessageCreate), payload)
	}
	b.StopTimer()
	d.Shutdown(5 * time.Second)
}
