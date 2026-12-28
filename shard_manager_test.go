package wumpkit

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShardManager_SingleShardCreation(t *testing.T) {
	client := New(context.Background(), WithToken("test_token"))
	d := client.dispatcher
	limiter := NewDefaultShardsRateLimiter(1, 5*time.Second)
	sm := NewShardManager(
		"test_token",
		slog.Default(),
		d,
		WithShardManagerTotalShards(1),
		WithShardManagerIdentify(IdentifyProperties{
			OS:      "linux",
			Browser: "wumpkit",
			Device:  "wumpkit",
		}),
		WithShardManagerIntents(GatewayIntentGuilds),
		WithShardManagerCompression(GatewayCompressionZlibStream),
		WithShardManagerIdentifyRateLimiter(limiter),
	)

	require.NotNil(t, sm)
	assert.Equal(t, 0, sm.ShardCount())
}

func TestShardManager_GuildShardingRouting(t *testing.T) {
	// guild ID: 41771983444115456
	// formula: (41771983444115456 >> 22) % 1 = 0
	guildID := Snowflake(41771983444115456)
	assert.Equal(t, 0, GuildShardID(guildID, 1))

	// sharding with 5 shards
	shardID := GuildShardID(guildID, 5)
	expected := int((uint64(guildID) >> 22) % 5)
	assert.Equal(t, expected, shardID)
}

func TestShardManager_IdentifyRateLimiter(t *testing.T) {
	limiter := NewDefaultShardsRateLimiter(2, 50*time.Millisecond)

	start := time.Now()
	_ = limiter.WaitShard(context.Background(), 0) // consumes bucket 0
	_ = limiter.WaitShard(context.Background(), 1) // consumes bucket 1
	elapsed := time.Since(start)
	assert.Less(t, elapsed, 30*time.Millisecond)
}

func TestShardManager_OptionsAndGetters(t *testing.T) {
	limiter := NewDefaultShardsRateLimiter(1, 5*time.Second)
	sm := NewShardManager(
		"test_token_123",
		slog.Default(),
		nil,
		WithShardManagerTotalShards(8),
		WithShardManagerShardIDs(0, 1, 2, 3),
		WithShardManagerIdentify(IdentifyProperties{
			OS:      "darwin",
			Browser: "my-custom-browser",
			Device:  "my-custom-device",
		}),
		WithShardManagerIntents(GatewayIntentGuilds|GatewayIntentGuildMessages),
		WithShardManagerCompression(GatewayCompressionZlibStream),
		WithShardManagerGatewayURL("wss://custom.gateway.discord.gg"),
		WithShardManagerIdentifyRateLimiter(limiter),
	)

	assert.Equal(t, "test_token_123", sm.Token())
	assert.Equal(t, 8, sm.TotalShards())
	assert.Equal(t, []int{0, 1, 2, 3}, sm.ShardIDs())
	assert.Equal(t, GatewayIntentGuilds|GatewayIntentGuildMessages, sm.Intents())
	assert.Equal(t, GatewayCompressionZlibStream, sm.Compression())
	assert.Equal(t, "darwin", sm.Identify().OS)
	assert.Equal(t, "my-custom-browser", sm.Identify().Browser)
	assert.Equal(t, "my-custom-device", sm.Identify().Device)
	assert.Equal(t, limiter, sm.IdentifyRateLimiter())
	assert.Equal(t, 0, sm.ShardCount())
	assert.Equal(t, time.Duration(0), sm.AverageLatency())
}

func TestClient_CustomizationOptionsAndGetters(t *testing.T) {
	customCache := NewInMemoryCacheManager(CacheFlagsNone, DefaultCacheConfig())
	sm := NewShardManager("custom_token_456", slog.Default(), nil)

	client := New(
		context.Background(),
		WithToken("custom_token_456"),
		WithShardManagerConfig(ShardManagerConfig{
			TotalShards: 16,
			ShardIDs:    []int{0, 1, 2},
			Intents:     GatewayIntentGuilds | GatewayIntentMessageContent,
			Compression: GatewayCompressionNone,
			GatewayURL:  "wss://proxy.gateway.local",
		}),
		WithRequesterConfig(RequesterConfig{
			BaseURL:   "https://proxy.api.local",
			UserAgent: "MyBot/1.0",
		}),
		WithCacheManager(customCache),
		WithShardManager(sm),
	)

	assert.Equal(t, "custom_token_456", client.Token())
	assert.Equal(t, 16, client.TotalShards())
	assert.Equal(t, []int{0, 1, 2}, client.ShardIDs())
	assert.Equal(t, GatewayIntentGuilds|GatewayIntentMessageContent, client.Intents())
	assert.Equal(t, GatewayCompressionNone, client.Compression())
	assert.Equal(t, customCache, client.Cache())
	assert.Equal(t, sm, client.ShardManager())
	assert.NotNil(t, client.Dispatcher())
	assert.NotNil(t, client.Requester())
	assert.NotNil(t, client.Context())
	assert.NotNil(t, client.Logger())
}

func TestClient_GracefulShutdown_Idempotent(t *testing.T) {
	client := New(
		context.Background(),
		WithToken("test_token_shutdown"),
	)

	// calling Shutdown multiple times should be safe and idempotent
	client.Shutdown()
	client.Shutdown()

	err := client.Close()
	assert.NoError(t, err)

	// internal context should be cancelled
	select {
	case <-client.Context().Done():
		// success: context was cancelled on shutdown
	default:
		t.Fatal("expected client context to be cancelled after shutdown")
	}
}

func TestShard_GracefulShutdown_Idempotent(t *testing.T) {
	s := newShard(
		0, 1, "test_token", GatewayIntentGuilds,
		slog.Default(), nil, nil,
		GatewayCompressionNone, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)

	// shard shutdown should be safe to call multiple times without panicking
	err1 := s.Shutdown()
	err2 := s.Shutdown()
	assert.NoError(t, err1)
	assert.NoError(t, err2)
	assert.True(t, s.closed.Load())
}

func TestDispatcher_GracefulShutdown(t *testing.T) {
	d := newDispatcher(context.Background(), nil, slog.Default(), HandlersExecutionSequential)

	d.OnMessageCreate(func(ctx context.Context, e MessageCreateEvent) {
		// handled event
	})

	// dispatch dummy payload
	d.Dispatch(0, "MESSAGE_CREATE", []byte(`{"id":"123","channel_id":"456","content":"hi"}`))

	// graceful shutdown should drain
	d.Shutdown(1 * time.Second)
	assert.True(t, d.closed.Load())
}

func TestToken_PrefixSanitization(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"my_token_raw", "my_token_raw"},
		{"Bot my_bot_token", "my_bot_token"},
		{"bot my_bot_token_lower", "my_bot_token_lower"},
		{"BOT my_bot_token_upper", "my_bot_token_upper"},
		{"Bearer my_bearer_token", "my_bearer_token"},
		{"bearer my_bearer_token_lower", "my_bearer_token_lower"},
		{"BEARER my_bearer_token_upper", "my_bearer_token_upper"},
		{"  Bot   my_spaced_token  ", "my_spaced_token"},
	}

	for _, tt := range tests {
		sm := NewShardManager(tt.input, slog.Default(), nil)
		assert.Equal(t, tt.expected, sm.Token())

		s := newShard(
			0, 1, tt.input, GatewayIntentGuilds,
			slog.Default(), nil, nil,
			GatewayCompressionNone, IdentifyProperties{},
			"wss://gateway.discord.gg", nil,
		)
		assert.Equal(t, tt.expected, s.token)

		c := New(context.Background(), WithToken(tt.input))
		assert.Equal(t, tt.expected, c.Token())
	}
}

func TestShard_ZstdDecompression(t *testing.T) {
	s := newShard(
		0, 1, "test_token", GatewayIntentGuilds,
		slog.Default(), nil, nil,
		GatewayCompressionZstdStream, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)
	defer func() {
		_ = s.Shutdown()
	}()

	original := []byte(
		`{"op":0,"s":1,"t":"READY","d":{"session_id":"abc","resume_gateway_url":"wss://resume.discord.gg"}}`,
	)

	var compressedBuf bytes.Buffer
	enc, err := zstd.NewWriter(&compressedBuf)
	require.NoError(t, err)
	_, err = enc.Write(original)
	require.NoError(t, err)
	require.NoError(t, enc.Close())

	decompressed, err := s.decompressZstd(compressedBuf.Bytes())
	require.NoError(t, err)
	assert.Equal(t, string(original), string(decompressed))
}

func TestShard_CommandRateLimiter(t *testing.T) {
	s := newShard(
		0, 1, "test_token", GatewayIntentGuilds,
		slog.Default(), nil, nil,
		GatewayCompressionNone, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)
	defer func() {
		_ = s.Shutdown()
	}()

	require.NotNil(t, s.commandLimiter)
	assert.Equal(t, uint(110), s.commandLimiter.Capacity())
	assert.Equal(t, uint(110), s.commandLimiter.Remaining())

	err := s.commandLimiter.Add(1)
	assert.NoError(t, err)
	assert.Equal(t, uint(109), s.commandLimiter.Remaining())
}

func TestShard_PresenceRateLimiter(t *testing.T) {
	s := newShard(
		0, 1, "test_token", GatewayIntentGuilds,
		slog.Default(), nil, nil,
		GatewayCompressionNone, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)
	defer func() {
		_ = s.Shutdown()
	}()

	require.NotNil(t, s.presenceLimiter)
	assert.Equal(t, uint(5), s.presenceLimiter.Capacity())
	assert.Equal(t, uint(5), s.presenceLimiter.Remaining())

	err := s.presenceLimiter.Add(1)
	assert.NoError(t, err)
	assert.Equal(t, uint(4), s.presenceLimiter.Remaining())
}

func TestShard_SessionSynchronization(t *testing.T) {
	s := newShard(
		0, 1, "test_token", GatewayIntentGuilds,
		slog.Default(), nil, nil,
		GatewayCompressionNone, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)
	defer func() {
		_ = s.Shutdown()
	}()

	s.setSession("sess123", "wss://resume.discord.gg")
	assert.Equal(t, "sess123", s.SessionID())
	assert.Equal(t, "wss://resume.discord.gg", s.ResumeURL())

	sess, url := s.getSession()
	assert.Equal(t, "sess123", sess)
	assert.Equal(t, "wss://resume.discord.gg", url)

	s.clearSession()
	assert.Empty(t, s.SessionID())
	assert.Empty(t, s.ResumeURL())
}

func TestDefaultShardsRateLimiter_Close(t *testing.T) {
	limiter := NewDefaultShardsRateLimiter(2, 50*time.Millisecond)
	require.NotNil(t, limiter)
	// closing must terminate goroutines without panic
	limiter.Close()
	// multiple close calls must be safe and idempotent
	limiter.Close()
}

func TestDefaultShardsRateLimiter_SlidingSpacing(t *testing.T) {
	limiter := NewDefaultShardsRateLimiter(1, 50*time.Millisecond)
	defer limiter.Close()

	require.NoError(t, limiter.WaitShard(context.Background(), 0))
	start := time.Now()
	require.NoError(t, limiter.WaitShard(context.Background(), 0))
	assert.GreaterOrEqual(t, time.Since(start), 45*time.Millisecond)
}

func TestShard_ZlibStreamMultiMessageAndSplitFlush(t *testing.T) {
	s := newShard(
		0, 1, "test_token", GatewayIntentGuilds,
		slog.Default(), nil, nil,
		GatewayCompressionZlibStream, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)
	defer func() { _ = s.Shutdown() }()

	var wire bytes.Buffer
	zw := zlib.NewWriter(&wire)

	messages := []string{
		`{"op":0,"s":1,"t":"READY","d":{"session_id":"s1","resume_gateway_url":"wss://r.discord.gg","guild_hashes":{"a":"1234567890"}}}`,
		`{"op":0,"s":2,"t":"GUILD_CREATE","d":{"id":"1234567890","name":"Shared dictionary backreference payload test string repeated repeated"}}`,
		`{"op":0,"s":3,"t":"MESSAGE_CREATE","d":{"id":"999999","channel_id":"1234567890","content":"Shared dictionary backreference payload test string repeated repeated!"}}`,
	}

	var packets [][]byte
	for _, msg := range messages {
		wire.Reset()
		_, err := zw.Write([]byte(msg))
		require.NoError(t, err)
		require.NoError(t, zw.Flush())
		packets = append(packets, append([]byte(nil), wire.Bytes()...))
	}

	got1, err := s.decompressZlib(packets[0])
	require.NoError(t, err)
	assert.Equal(t, messages[0], string(got1))

	got2, err := s.decompressZlib(packets[1])
	require.NoError(t, err)
	assert.Equal(t, messages[1], string(got2))

	// split the third message mid-flush suffix across two chunks
	splitAt := len(packets[2]) - 2
	partial, err := s.decompressZlib(packets[2][:splitAt])
	require.NoError(t, err)
	assert.Nil(t, partial)

	got3, err := s.decompressZlib(packets[2][splitAt:])
	require.NoError(t, err)
	assert.Equal(t, messages[2], string(got3))
}

func TestShard_ZstdStreamMultiMessageAndMultiBlock(t *testing.T) {
	s := newShard(
		0, 1, "test_token", GatewayIntentGuilds,
		slog.Default(), nil, nil,
		GatewayCompressionZstdStream, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)
	defer func() { _ = s.Shutdown() }()

	var wire bytes.Buffer
	enc, err := zstd.NewWriter(&wire)
	require.NoError(t, err)

	msg1 := `{"op":0,"s":1,"t":"READY","d":{"session_id":"z1","payload":"` + strings.Repeat(
		"alpha_beta_gamma_",
		40,
	) + `"}}`
	msg2 := `{"op":0,"s":2,"t":"MESSAGE_CREATE","d":{"content":"` + strings.Repeat(
		"alpha_beta_gamma_",
		40,
	) + `_delta"}}`
	// exceed 128 KiB zstd block limit so one websocket frame contains multiple blocks
	largeMsg := `{"op":0,"s":3,"t":"GUILD_MEMBERS_CHUNK","d":{"data":"` + strings.Repeat(
		"0123456789abcdef",
		12000,
	) + `"}}`

	for _, want := range []string{msg1, msg2, largeMsg} {
		wire.Reset()
		_, err := enc.Write([]byte(want))
		require.NoError(t, err)
		require.NoError(t, enc.Flush())

		got, err := s.decompressZstd(wire.Bytes())
		require.NoError(t, err)
		assert.Equal(t, want, string(got))
	}
}

func TestShard_HandshakeReconnectResumeAndZombieRecovery(t *testing.T) {
	var connCount atomic.Int32
	var resumeCount atomic.Int32
	var gotIdentify atomic.Bool
	var readyHandlerObservedSession atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()

		attempt := connCount.Add(1)
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		// send HELLO with short heartbeat interval to verify zombie timeout recovery
		if err := conn.Write(
			ctx,
			websocket.MessageText,
			[]byte(`{"op":10,"d":{"heartbeat_interval":60}}`),
		); err != nil {
			return
		}

		_, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var opPayload struct {
			Op int `json:"op"`
			D  struct {
				SessionID string `json:"session_id"`
				Seq       int64  `json:"seq"`
			} `json:"d"`
		}
		if err := json.Unmarshal(raw, &opPayload); err != nil {
			return
		}

		if attempt == 1 {
			if opPayload.Op != int(gatewayOpcodeIdentify) {
				return
			}
			gotIdentify.Store(true)
			readyPayload, _ := json.Marshal(map[string]any{
				"op": 0,
				"s":  1,
				"t":  "READY",
				"d": map[string]any{
					"v":                  10,
					"session_id":         "sess-abc",
					"resume_gateway_url": "ws://" + r.Host,
					"user":               map[string]any{"id": "123", "username": "bot"},
					"guilds":             []any{},
				},
			})
			if err := conn.Write(ctx, websocket.MessageText, readyPayload); err != nil {
				return
			}
			_ = conn.Write(ctx, websocket.MessageText, []byte(`{"op":7,"d":null}`))
			return
		}

		if opPayload.Op == int(gatewayOpcodeResume) && opPayload.D.SessionID == "sess-abc" {
			n := resumeCount.Add(1)
			if opPayload.D.Seq != int64(n) {
				return
			}
			_ = conn.Write(
				ctx,
				websocket.MessageText,
				[]byte(`{"op":0,"s":2,"t":"RESUMED","d":{}}`),
			)
			if n == 1 {
				// omit HeartbeatACK so zombie detection fires and reconnects
				<-ctx.Done()
				return
			}
			<-r.Context().Done()
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	logger := slog.New(slog.DiscardHandler)
	d := newDispatcher(context.Background(), nil, logger, HandlersExecutionSequential)
	defer d.Shutdown(time.Second)

	readyDone := make(chan struct{}, 1)
	resumedDone := make(chan struct{}, 2)

	var shardRef *Shard
	d.OnReady(func(ctx context.Context, evt ReadyEvent) {
		if shardRef != nil && shardRef.SessionID() == "sess-abc" {
			readyHandlerObservedSession.Store(true)
		}
		select {
		case readyDone <- struct{}{}:
		default:
		}
	})
	d.OnResumed(func(ctx context.Context, evt ResumedEvent) {
		select {
		case resumedDone <- struct{}{}:
		default:
		}
	})

	limiter := NewDefaultShardsRateLimiter(1, 5*time.Millisecond)
	defer limiter.Close()

	shardRef = newShard(
		0,
		1,
		"test_token",
		GatewayIntentGuilds,
		logger,
		d,
		limiter,
		GatewayCompressionNone,
		IdentifyProperties{OS: "linux", Browser: "wumpkit", Device: "wumpkit"},
		wsURL,
		nil,
	)
	defer func() { _ = shardRef.Shutdown() }()

	require.NoError(t, shardRef.connect(context.Background()))

	select {
	case <-readyDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for READY")
	}

	assert.True(t, gotIdentify.Load())
	assert.True(
		t,
		readyHandlerObservedSession.Load(),
		"session metadata must be updated before dispatching READY",
	)

	for i := range 2 {
		select {
		case <-resumedDone:
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for RESUMED #%d", i+1)
		}
	}
	assert.GreaterOrEqual(t, resumeCount.Load(), int32(2))
}

func TestShardManager_RestartShardAndPartialStartCleanup(t *testing.T) {
	var connections atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		connections.Add(1)
		_ = conn.Write(
			r.Context(),
			websocket.MessageText,
			[]byte(`{"op":10,"d":{"heartbeat_interval":60000}}`),
		)
		<-r.Context().Done()
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	logger := slog.New(slog.DiscardHandler)
	d := newDispatcher(context.Background(), nil, logger, HandlersExecutionSequential)
	defer d.Shutdown(time.Second)

	limiter := NewDefaultShardsRateLimiter(1, time.Millisecond)
	sm := NewShardManager(
		"token", logger, d,
		WithShardManagerGatewayURL(wsURL),
		WithShardManagerCompression(GatewayCompressionNone),
		WithShardManagerIdentifyRateLimiter(limiter),
	)
	defer sm.Shutdown()

	require.NoError(t, sm.Start(context.Background(), 2))
	assert.Error(
		t,
		sm.Start(context.Background(), 2),
		"starting an already-started ShardManager must error",
	)
	assert.Equal(t, 2, sm.ShardCount())
	assert.Equal(t, 2, sm.TotalShards())

	oldShard := sm.ShardByID(0)
	require.NotNil(t, oldShard)
	require.NoError(t, sm.RestartShard(context.Background(), 0))
	restarted := sm.ShardByID(0)
	require.NotNil(t, restarted)
	assert.NotSame(t, oldShard, restarted)
	assert.False(t, restarted.closed.Load())
	assert.True(t, restarted.IsConnected())

	require.NoError(t, sm.RestartAll(context.Background()))
	assert.GreaterOrEqual(t, connections.Load(), int32(5))

	// verify Start cleans up already-connected shards if a later dial fails
	failSM := NewShardManager(
		"token", logger, d,
		WithShardManagerGatewayURL("ws://127.0.0.1:1"),
		WithShardManagerCompression(GatewayCompressionNone),
	)
	err := failSM.Start(context.Background(), 2)
	assert.Error(t, err)
	assert.Equal(t, 0, failSM.ShardCount())
}

func TestShard_InvalidSessionImmediateHeartbeatAndFatalClose(t *testing.T) {
	// 1. Op 9 Invalid Session (false clears session -> Identify; true preserves session -> Resume)
	//    plus Op 1 immediate heartbeat response
	var attempt atomic.Int32
	var sawImmediateHeartbeat atomic.Bool
	var secondOp atomic.Int32
	var secondSession atomic.Value

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()

		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()

		n := attempt.Add(1)
		if err := conn.Write(
			ctx,
			websocket.MessageText,
			[]byte(`{"op":10,"d":{"heartbeat_interval":60000}}`),
		); err != nil {
			return
		}

		_, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var msg struct {
			Op int `json:"op"`
			D  struct {
				SessionID string `json:"session_id"`
			} `json:"d"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			return
		}

		if n == 1 {
			// trigger Op 1 immediate heartbeat and verify shard replies with Op 1
			_ = conn.Write(ctx, websocket.MessageText, []byte(`{"op":1,"d":null}`))
			_, hbRaw, err := conn.Read(ctx)
			if err == nil {
				var hb struct {
					Op int `json:"op"`
				}
				if json.Unmarshal(hbRaw, &hb) == nil && hb.Op == int(gatewayOpcodeHeartbeat) {
					sawImmediateHeartbeat.Store(true)
				}
			}

			// send READY then non-resumable InvalidSession (Op 9 false)
			_ = conn.Write(
				ctx,
				websocket.MessageText,
				[]byte(`{"op":0,"s":7,"t":"READY","d":{"session_id":"old-sess"}}`),
			)
			time.Sleep(15 * time.Millisecond)
			_ = conn.Write(ctx, websocket.MessageText, []byte(`{"op":9,"d":false}`))
			return
		}

		secondOp.Store(int32(msg.Op))
		secondSession.Store(msg.D.SessionID)
		if n == 2 {
			// fatal close code 4004 must terminate reconnect attempts cleanly
			_ = conn.Close(websocket.StatusCode(4004), "auth failed")
			return
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	logger := slog.New(slog.DiscardHandler)
	d := newDispatcher(context.Background(), nil, logger, HandlersExecutionSequential)
	defer d.Shutdown(time.Second)

	limiter := NewDefaultShardsRateLimiter(1, time.Millisecond)
	defer limiter.Close()

	s := newShard(
		0,
		1,
		"t",
		GatewayIntentGuilds,
		logger,
		d,
		limiter,
		GatewayCompressionNone,
		IdentifyProperties{},
		wsURL,
		nil,
	)
	defer func() { _ = s.Shutdown() }()
	require.NoError(t, s.connect(context.Background()))

	assert.Eventually(t, func() bool {
		return attempt.Load() == 2 && secondOp.Load() == int32(gatewayOpcodeIdentify)
	}, 7*time.Second, 20*time.Millisecond)

	assert.True(t, sawImmediateHeartbeat.Load())
	assert.Empty(t, secondSession.Load(), "non-resumable Op 9 must clear previous session_id")

	// give enough time to verify fatal close code 4004 does not trigger attempt #3
	time.Sleep(400 * time.Millisecond)
	assert.Equal(t, int32(2), attempt.Load())
}

func TestShard_LiveCompressedStreamReadLoop(t *testing.T) {
	for _, compression := range []GatewayCompression{
		GatewayCompressionZlibStream,
		GatewayCompressionZstdStream,
	} {
		t.Run(string(compression), func(t *testing.T) {
			srv := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					conn, err := websocket.Accept(w, r, nil)
					if err != nil {
						return
					}
					defer conn.CloseNow()

					ctx := r.Context()
					sendCompressed := func(writePayload func(ioTarget *bytes.Buffer) error) error {
						var buf bytes.Buffer
						if err := writePayload(&buf); err != nil {
							return err
						}
						return conn.Write(ctx, websocket.MessageBinary, buf.Bytes())
					}

					hello := `{"op":10,"d":{"heartbeat_interval":60000}}`
					ready := `{"op":0,"s":1,"t":"READY","d":{"session_id":"comp-s1"}}`
					msgCreate := `{"op":0,"s":2,"t":"MESSAGE_CREATE","d":{"id":"90","channel_id":"80","content":"compressed-ok"}}`

					if compression == GatewayCompressionZlibStream {
						var wire bytes.Buffer
						zw := zlib.NewWriter(&wire)
						for _, raw := range []string{hello, ready, msgCreate} {
							err := sendCompressed(func(b *bytes.Buffer) error {
								wire.Reset()
								if _, err := zw.Write([]byte(raw)); err != nil {
									return err
								}
								if err := zw.Flush(); err != nil {
									return err
								}
								b.Write(wire.Bytes())
								return nil
							})
							if err != nil {
								return
							}
						}
					} else {
						var wire bytes.Buffer
						enc, _ := zstd.NewWriter(&wire)
						for _, raw := range []string{hello, ready, msgCreate} {
							err := sendCompressed(func(b *bytes.Buffer) error {
								wire.Reset()
								if _, err := enc.Write([]byte(raw)); err != nil {
									return err
								}
								if err := enc.Flush(); err != nil {
									return err
								}
								b.Write(wire.Bytes())
								return nil
							})
							if err != nil {
								return
							}
						}
					}
					<-ctx.Done()
				}),
			)
			defer srv.Close()

			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
			logger := slog.New(slog.DiscardHandler)
			d := newDispatcher(context.Background(), nil, logger, HandlersExecutionSequential)
			defer d.Shutdown(time.Second)

			gotContent := make(chan string, 1)
			d.OnMessageCreate(func(ctx context.Context, evt MessageCreateEvent) {
				select {
				case gotContent <- evt.Message.Content:
				default:
				}
			})

			s := newShard(
				0,
				1,
				"t",
				GatewayIntentGuilds,
				logger,
				d,
				nil,
				compression,
				IdentifyProperties{},
				wsURL,
				nil,
			)
			defer func() { _ = s.Shutdown() }()
			require.NoError(t, s.connect(context.Background()))

			select {
			case got := <-gotContent:
				assert.Equal(t, "compressed-ok", got)
			case <-time.After(2 * time.Second):
				t.Fatalf("timed out waiting for compressed dispatch (%s)", compression)
			}
			assert.Equal(t, "comp-s1", s.SessionID())
		})
	}
}

func TestShard_ResumeURLFallbackAndManagerOperations(t *testing.T) {
	var sawFallbackIdentify atomic.Bool
	var presenceCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		_ = conn.Write(
			r.Context(),
			websocket.MessageText,
			[]byte(`{"op":10,"d":{"heartbeat_interval":60000}}`),
		)
		for {
			_, raw, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			var payload struct {
				Op int `json:"op"`
			}
			if json.Unmarshal(raw, &payload) == nil {
				if payload.Op == int(gatewayOpcodeIdentify) {
					sawFallbackIdentify.Store(true)
				} else if payload.Op == int(gatewayOpcodePresenceUpdate) {
					presenceCount.Add(1)
				}
			}
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	logger := slog.New(slog.DiscardHandler)
	d := newDispatcher(context.Background(), nil, logger, HandlersExecutionSequential)
	defer d.Shutdown(time.Second)

	// test fallback when stored resumeURL is unreachable
	s := newShard(
		0,
		1,
		"t",
		GatewayIntentGuilds,
		logger,
		d,
		nil,
		GatewayCompressionNone,
		IdentifyProperties{},
		wsURL,
		nil,
	)
	s.setSession("dead-sess", "ws://127.0.0.1:1")
	s.seq.Store(42)
	s.reconnect(true, s.connGen.Load())
	assert.Eventually(t, func() bool {
		return sawFallbackIdentify.Load()
	}, 4*time.Second, 20*time.Millisecond)
	_ = s.Shutdown()

	// test AddShard, RemoveShard, UpdatePresence
	sm := NewShardManager(
		"t",
		logger,
		d,
		WithShardManagerGatewayURL(wsURL),
		WithShardManagerCompression(GatewayCompressionNone),
	)
	defer sm.Shutdown()
	added, err := sm.AddShard(context.Background(), 3, 4)
	require.NoError(t, err)
	assert.Equal(t, 1, sm.ShardCount())
	require.NoError(t, added.UpdatePresence(GatewayPresenceUpdate{Status: UserStatusOnline}))
	assert.Eventually(
		t,
		func() bool { return presenceCount.Load() >= 1 },
		2*time.Second,
		10*time.Millisecond,
	)
	require.NoError(t, sm.RemoveShard(3))
	assert.Equal(t, 0, sm.ShardCount())
}

func TestShard_FatalCloseStopsReconnectAndPayloadValidation(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	s := newShard(
		0, 1, "t", GatewayIntentGuilds,
		logger, nil, nil,
		GatewayCompressionNone, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)
	initialGen := s.connGen.Load()
	hbStop := s.currentHeartbeatStop()

	// fatal close code 4004 must close the shard, advance connGen, and stop heartbeats
	s.handleDisconnectError(
		websocket.CloseError{Code: websocket.StatusCode(4004), Reason: "auth failed"},
		initialGen,
	)
	assert.True(t, s.closed.Load())
	assert.Greater(t, s.connGen.Load(), initialGen)
	select {
	case <-hbStop:
	default:
		t.Fatal("expected heartbeatStop to be closed on fatal close code")
	}
	assert.NoError(t, s.Shutdown())
}

func TestShardManager_ValidationAndCommandPayloadLimit(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	sm := NewShardManager(
		"t", logger, nil,
		WithShardManagerTotalShards(2),
		WithShardManagerShardIDs(0, 2),
	)
	assert.Error(t, sm.Start(context.Background(), 2), "out-of-range shardID must fail")

	dupSM := NewShardManager(
		"t", logger, nil,
		WithShardManagerTotalShards(2),
		WithShardManagerShardIDs(1, 1),
	)
	assert.Error(t, dupSM.Start(context.Background(), 2), "duplicate shardID must fail")

	_, err := sm.AddShard(context.Background(), 0, 0)
	assert.Error(t, err, "totalShards <= 0 must fail")
	_, err = sm.AddShard(context.Background(), 3, 2)
	assert.Error(t, err, "shardID >= totalShards must fail")

	// oversized outbound command (>4096 bytes) must be rejected before write
	s := newShard(
		0, 1, "t", GatewayIntentGuilds,
		logger, nil, nil,
		GatewayCompressionNone, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)
	defer func() { _ = s.Shutdown() }()
	oversized := make([]byte, 4097)
	err = s.writeCommand(gatewayOpcodePresenceUpdate, oversized)
	assert.ErrorContains(t, err, "4096")
}
