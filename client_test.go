package wumpkit

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_ClusterShardRouting(t *testing.T) {
	var g1, g2 Snowflake
	for i := uint64(1); i < 1000; i++ {
		id := Snowflake(i << 22)
		sid := GuildShardID(id, 4)
		if sid == 1 && g1 == 0 {
			g1 = id
		} else if sid == 2 && g2 == 0 {
			g2 = id
		}
		if g1 != 0 && g2 != 0 {
			break
		}
	}
	require.NotZero(t, g1)
	require.NotZero(t, g2)

	var mu sync.Mutex
	received := make(map[int][]string)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sid, _ := strconv.Atoi(r.URL.Query().Get("sid"))
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		for {
			_, data, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			mu.Lock()
			received[sid] = append(received[sid], string(data))
			mu.Unlock()
		}
	}))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	ctx := t.Context()

	logger := slog.New(slog.DiscardHandler)
	client := New(ctx, WithToken("t"), WithLogger(logger))
	defer client.Shutdown()

	sm := client.shardManager
	sm.totalShards = 4
	s1 := newShard(
		1,
		4,
		"t",
		0,
		logger,
		client.dispatcher,
		nil,
		GatewayCompressionNone,
		IdentifyProperties{},
		wsURL+"?sid=1",
		nil,
	)
	s2 := newShard(
		2,
		4,
		"t",
		0,
		logger,
		client.dispatcher,
		nil,
		GatewayCompressionNone,
		IdentifyProperties{},
		wsURL+"?sid=2",
		nil,
	)
	require.NoError(t, s1.connect(ctx))
	require.NoError(t, s2.connect(ctx))
	sm.shards = []*Shard{s1, s2}

	require.NoError(t, client.UpdateVoiceState(g1, nil, false, false))
	require.NoError(t, client.RequestGuildMembers(RequestGuildMembersOptions{GuildID: g2}))
	require.NoError(t, client.RequestChannelInfo(RequestChannelInfoOptions{GuildID: g1}))
	require.NoError(t, client.RequestSoundboardSounds([]Snowflake{g1, g2}))

	assert.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(received[1]) == 3 && len(received[2]) == 2
	}, 2*time.Second, 10*time.Millisecond)
}

func TestClient_SetContextPreservesShutdownCancel(t *testing.T) {
	parent := t.Context()

	client := New(context.Background(), WithToken("t"), WithLogger(slog.New(slog.DiscardHandler)))
	client.setContext(parent)

	client.Shutdown()
	select {
	case <-client.Context().Done():
	case <-time.After(time.Second):
		t.Fatal("client context was not cancelled by Shutdown after setContext")
	}
}

func TestClient_WebhookEventsHandlerLazyKeyConcurrency(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	whClient := New(
		context.Background(),
		WithPublicKey(hex.EncodeToString(pub)),
		WithLogger(slog.New(slog.DiscardHandler)),
	)
	whClient.publicKeyBytes = nil // trigger lazy hex decoding concurrently
	handler := whClient.WebhookEventsHandler()

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"type":0}`))
			req.Header.Set("X-Signature-Ed25519", strings.Repeat("00", 64))
			req.Header.Set("X-Signature-Timestamp", "1")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
		})
	}
	wg.Wait()
}

func TestClient_ComputePermissionsHierarchy(t *testing.T) {
	ctx := context.Background()
	cache := NewInMemoryCacheManager(CacheFlagsAll, DefaultCacheConfig())
	client := New(
		ctx,
		WithToken("t"),
		WithCacheManager(cache),
		WithLogger(slog.New(slog.DiscardHandler)),
	)
	defer client.Shutdown()

	const guildID = Snowflake(1000)
	const roleMod = Snowflake(2001)
	const roleAdmin = Snowflake(2002)

	cache.AddGuild(ctx, Guild{ID: guildID, OwnerID: 9999})
	cache.AddRole(
		ctx,
		Role{
			ID:          guildID,
			GuildID:     guildID,
			Permissions: PermissionViewChannel | PermissionSendMessages,
		},
	)
	cache.AddRole(ctx, Role{ID: roleMod, GuildID: guildID, Permissions: PermissionManageMessages})
	cache.AddRole(ctx, Role{ID: roleAdmin, GuildID: guildID, Permissions: PermissionAdministrator})

	// 1. guild owner receives PermissionAll
	ownerPerms := client.ComputeMemberPermissions(ctx, Member{GuildID: guildID, ID: 9999})
	assert.Equal(t, PermissionAll, ownerPerms)

	// 2. regular member inherits @everyone + assigned role permissions
	mod := Member{GuildID: guildID, ID: 55, RoleIDs: []Snowflake{roleMod}}
	modPerms := client.ComputeMemberPermissions(ctx, mod)
	assert.True(
		t,
		modPerms.Has(PermissionViewChannel, PermissionSendMessages, PermissionManageMessages),
	)
	assert.False(t, modPerms.Has(PermissionAdministrator))

	// 3. channel overwrites precedence: @everyone deny -> role allow -> member deny
	ch := &TextChannel{
		ID: 3001, Type: ChannelTypeGuildText,
		GuildID: guildID,
		PermissionOverwrites: []PermissionOverwrite{
			{ID: guildID, Type: PermissionOverwriteTypeRole, Deny: PermissionSendMessages},
			{
				ID:    roleMod,
				Type:  PermissionOverwriteTypeRole,
				Allow: PermissionSendMessages | PermissionEmbedLinks,
			},
			{ID: 55, Type: PermissionOverwriteTypeMember, Deny: PermissionEmbedLinks},
		},
	}
	chPerms := client.ComputeChannelPermissions(ctx, mod, ch)
	assert.True(t, chPerms.Has(PermissionSendMessages))
	assert.False(t, chPerms.Has(PermissionEmbedLinks))

	// 4. administrator ignores channel denies
	admin := Member{GuildID: guildID, ID: 77, RoleIDs: []Snowflake{roleAdmin}}
	assert.Equal(t, PermissionAll, client.ComputeChannelPermissions(ctx, admin, ch))
}

func TestClient_OptionsNoFatalOnNilOrEmpty(t *testing.T) {
	opts := []ClientOption{
		WithToken(""),
		WithCacheManager(nil),
		WithShardManager(nil),
		WithLogger(slog.New(slog.DiscardHandler)),
	}
	client := New(context.Background(), opts...)
	require.NotNil(t, client)
	require.NotNil(t, client.CacheManager)
	require.NotNil(t, client.shardManager)

	err := client.StartGateway()
	require.ErrorContains(t, err, "bot token is required")
}

func TestClient_SetContextDoesNotCancelDispatcherContext(t *testing.T) {
	parent, parentCancel := context.WithCancel(context.Background())
	defer parentCancel()

	client := New(context.Background(), WithToken("t"), WithLogger(slog.New(slog.DiscardHandler)))
	defer client.Shutdown()

	client.setContext(parent)
	assert.NoError(
		t,
		client.dispatcher.context().Err(),
		"dispatcher context must remain active after setContext",
	)

	parentCancel()
	select {
	case <-client.dispatcher.context().Done():
	case <-time.After(time.Second):
		t.Fatal("dispatcher context should follow the new parent context")
	}
}

func TestClient_WithWebhookEventsConfigAndCustomShardManager(t *testing.T) {
	whCfg := WebhookEventsConfig{
		Path:         "/custom-hooks",
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 20 * time.Second,
		IdleTimeout:  90 * time.Second,
	}
	customSM := NewShardManager(
		"custom_token",
		slog.New(slog.DiscardHandler),
		nil,
		WithShardManagerIntents(GatewayIntentMessageContent),
		WithShardManagerCompression(GatewayCompressionNone),
	)

	client := New(
		context.Background(),
		WithToken("custom_token"),
		WithWebhookEventsConfig(whCfg),
		WithShardManager(customSM),
		WithLogger(slog.New(slog.DiscardHandler)),
	)
	defer client.Shutdown()

	assert.Equal(t, whCfg, client.webhookEventsConfig)
	assert.Equal(t, GatewayIntentMessageContent, client.Intents())
	assert.Equal(t, GatewayCompressionNone, client.Compression())
}

func TestClient_ComputeMemberPermissionsAdminReturnsAll(t *testing.T) {
	ctx := context.Background()
	cache := NewInMemoryCacheManager(CacheFlagsAll, DefaultCacheConfig())
	client := New(
		ctx,
		WithToken("t"),
		WithCacheManager(cache),
		WithLogger(slog.New(slog.DiscardHandler)),
	)
	defer client.Shutdown()

	const guildID = Snowflake(1000)
	const roleAdmin = Snowflake(2002)
	cache.AddGuild(ctx, Guild{ID: guildID, OwnerID: 9999})
	cache.AddRole(ctx, Role{ID: roleAdmin, GuildID: guildID, Permissions: PermissionAdministrator})

	admin := Member{GuildID: guildID, ID: 77, RoleIDs: []Snowflake{roleAdmin}}
	assert.Equal(t, PermissionAll, client.ComputeMemberPermissions(ctx, admin))
}
