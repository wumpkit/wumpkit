package wumpkit

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDispatcher_EventHandling(t *testing.T) {
	client := New(context.Background(), WithToken("dummy_token"))
	d := client.dispatcher

	var wg sync.WaitGroup
	wg.Add(1)

	var receivedMsg string
	d.OnMessageCreate(func(ctx context.Context, e MessageCreateEvent) {
		receivedMsg = e.Message.Content
		wg.Done()
	})

	msgJSON := `{"id":"123","channel_id":"456","content":"hello wumpkit"}`
	d.Dispatch(0, "MESSAGE_CREATE", []byte(msgJSON))

	wg.Wait()

	assert.Equal(t, "hello wumpkit", receivedMsg)
}

func TestDispatcher_CachePopulatedWithoutUserHandlers(t *testing.T) {
	client := New(context.Background(), WithToken("dummy_token"))

	// dispatch GUILD_CREATE without registering any OnGuildCreate user handlers
	guildCreateJSON := `{
		"id": "999",
		"name": "Cached Guild",
		"channels": [
			{"id": "1001", "type": 0, "name": "general"}
		],
		"roles": [
			{"id": "2001", "name": "Member"}
		]
	}`

	client.Dispatch(0, "GUILD_CREATE", []byte(guildCreateJSON))

	// give the dispatch goroutine a moment to finish
	var g Guild
	var found bool
	for range 50 {
		g, found = client.GetGuild(context.Background(), 999)
		if found {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	assert.True(t, found, "Guild should be cached even with no user handlers registered")
	assert.Equal(t, "Cached Guild", g.Name)

	ch, chFound := client.GetChannel(context.Background(), 1001)
	assert.True(t, chFound, "Channel should be cached even with no user handlers registered")
	assert.Equal(t, Snowflake(1001), ch.GetID())

	role, roleFound := client.GetRole(context.Background(), 2001)
	assert.True(t, roleFound, "Role should be cached even with no user handlers registered")
	assert.Equal(t, "Member", role.Name)
}

func TestDispatcher_FIFOSequentialOrder(t *testing.T) {
	client := New(context.Background(), WithToken("dummy_token"))
	d := client.dispatcher

	const totalEvents = 100
	var order []int
	var mu sync.Mutex
	done := make(chan struct{})

	d.OnMessageCreate(func(ctx context.Context, e MessageCreateEvent) {
		mu.Lock()
		defer mu.Unlock()
		var idx int
		for i := range e.Message.Content {
			if e.Message.Content[i] >= '0' && e.Message.Content[i] <= '9' {
				idx = idx*10 + int(e.Message.Content[i]-'0')
			}
		}
		order = append(order, idx)
		if len(order) == totalEvents {
			close(done)
		}
	})

	for i := range totalEvents {
		msgJSON := `{"id":"` + string(
			rune('0'+i%10),
		) + `","channel_id":"1","content":"msg` + string(
			rune('0'+i/100),
		) + string(
			rune('0'+(i/10)%10),
		) + string(
			rune('0'+i%10),
		) + `"}`
		d.Dispatch(0, "MESSAGE_CREATE", []byte(msgJSON))
	}

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for events")
	}

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, totalEvents, len(order))
	for i := range totalEvents {
		assert.Equal(t, i, order[i], "events should be processed in strict fifo order")
	}
}

func TestDispatcher_BurstFIFOAndConcurrentDrain(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	// 1. FIFO ordering across >2048 burst events
	dSeq := newDispatcher(context.Background(), nil, logger, HandlersExecutionSequential)
	const total = 3000
	var mu sync.Mutex
	order := make([]string, 0, total)
	doneCh := make(chan struct{})

	dSeq.OnMessageCreate(func(ctx context.Context, evt MessageCreateEvent) {
		mu.Lock()
		order = append(order, evt.Message.Content)
		if len(order) == total {
			close(doneCh)
		}
		mu.Unlock()
	})

	for i := range total {
		payload := fmt.Sprintf(`{"id":"%d","channel_id":"1","content":"%d"}`, i+1, i)
		dSeq.Dispatch(0, string(GatewayEventMessageCreate), []byte(payload))
	}

	select {
	case <-doneCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out draining 3000 FIFO events")
	}
	dSeq.Shutdown(time.Second)

	for i := range total {
		assert.Equal(t, strconv.Itoa(i), order[i])
	}

	// 2. concurrent handler execution and Shutdown drain
	dConc := newDispatcher(context.Background(), nil, logger, HandlersExecutionConcurrent)
	started := make(chan struct{})
	var slowFinished atomic.Bool
	dConc.OnMessageCreate(func(ctx context.Context, evt MessageCreateEvent) {
		close(started)
		time.Sleep(40 * time.Millisecond)
		slowFinished.Store(true)
	})

	dConc.Dispatch(
		0,
		string(GatewayEventMessageCreate),
		[]byte(`{"id":"10","channel_id":"1","content":"hi"}`),
	)
	<-started
	dConc.Shutdown(time.Second)
	assert.True(t, slowFinished.Load(), "Shutdown must wait for concurrent handlers to drain")

	// 3. handler panics propagate unrecovered in sequential dispatch
	assert.PanicsWithValue(t, "unrecovered boom", func() {
		dispatchHandlers(
			context.Background(),
			[]func(context.Context, MessageCreateEvent){
				func(ctx context.Context, evt MessageCreateEvent) {
					panic("unrecovered boom")
				},
			},
			MessageCreateEvent{},
			false,
		)
	})

	// 3. concurrent registration and dispatch under -race
	dRace := newDispatcher(context.Background(), nil, logger, HandlersExecutionSequential)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 50 {
			dRace.OnMessageCreate(func(ctx context.Context, evt MessageCreateEvent) {})
		}
	}()
	go func() {
		defer wg.Done()
		for i := range 50 {
			dRace.Dispatch(
				ShardID(i%2),
				string(GatewayEventMessageCreate),
				[]byte(`{"id":"1","channel_id":"1"}`),
			)
		}
	}()
	wg.Wait()
	dRace.Shutdown(time.Second)
}
