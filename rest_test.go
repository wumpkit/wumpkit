package wumpkit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestClientWithServer(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	ts := httptest.NewServer(handler)
	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	c := New(
		context.Background(),
		WithToken("test_token_secret"),
		WithRequesterConfig(cfg),
	)
	return c, ts
}

func TestDiscordRestError_Parsing(t *testing.T) {
	// simulate 403 Forbidden with Discord JSON error code 50013
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{
			"code": 50013,
			"message": "Missing Permissions"
		}`))
	}))
	defer ts.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	c := New(
		context.Background(),
		WithToken("test_token"),
		WithRequesterConfig(cfg),
	)

	_, err := c.FetchChannel(context.Background(), 123456789)
	require.Error(t, err)

	var discordErr *DiscordRestError
	require.True(t, errors.As(err, &discordErr), "error must wrap DiscordRestError")
	assert.Equal(t, http.StatusForbidden, discordErr.StatusCode)
	assert.Equal(t, 50013, discordErr.Code)
	assert.Equal(t, "Missing Permissions", discordErr.Message)
	assert.Contains(t, discordErr.Error(), "code 50013")
}

func TestClient_UserREST(t *testing.T) {
	c, ts := newTestClientWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bot test_token_secret", r.Header.Get("Authorization"))
		switch r.URL.Path {
		case "/users/@me":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"id": "10001",
				"username": "bot_user",
				"discriminator": "0001"
			}`))
		case "/users/10002":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"id": "10002",
				"username": "target_user"
			}`))
		case "/users/@me/guilds":
			assert.Equal(t, "1", r.URL.Query().Get("shard"))
			assert.Equal(t, "true", r.URL.Query().Get("with_counts"))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[
				{
					"id": "20001",
					"name": "Guild One",
					"approximate_member_count": 42
				}
			]`))
		default:
			http.NotFound(w, r)
		}
	})
	defer ts.Close()

	ctx := context.Background()

	// fetch current user
	me, err := c.FetchCurrentUser(ctx)
	require.NoError(t, err)
	assert.Equal(t, Snowflake(10001), me.ID)
	assert.Equal(t, "bot_user", me.Username)

	// fetch user by ID
	user, err := c.FetchUser(ctx, 10002)
	require.NoError(t, err)
	assert.Equal(t, Snowflake(10002), user.ID)
	assert.Equal(t, "target_user", user.Username)

	// fetch current user guilds with shard pagination
	shardID := 1
	guilds, err := c.FetchCurrentUserGuilds(ctx, FetchCurrentUserGuildsOptions{
		Shard:      &shardID,
		WithCounts: true,
	})
	require.NoError(t, err)
	require.Len(t, guilds, 1)
	assert.Equal(t, Snowflake(20001), guilds[0].ID)
	assert.Equal(t, "Guild One", guilds[0].Name)
}

func TestClient_ChannelAndMessageREST(t *testing.T) {
	c, ts := newTestClientWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/channels/30001":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"id": "30001",
				"type": 0,
				"name": "general",
				"guild_id": "20001"
			}`))
		case r.Method == http.MethodPost && r.URL.Path == "/channels/30001/messages":
			var payload CreateMessageOptions
			err := json.NewDecoder(r.Body).Decode(&payload)
			assert.NoError(t, err)
			assert.Equal(t, "hello wumpkit", payload.Content)

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"id": "40001",
				"channel_id": "30001",
				"content": "hello wumpkit"
			}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/channels/30001/messages/40001":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/reactions/"):
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	defer ts.Close()

	ctx := context.Background()

	// fetch channel
	ch, err := c.FetchChannel(ctx, 30001)
	require.NoError(t, err)
	assert.Equal(t, Snowflake(30001), ch.GetID())

	// create message
	msg, err := c.CreateMessage(ctx, 30001, CreateMessageOptions{
		Content: "hello wumpkit",
	})
	require.NoError(t, err)
	assert.Equal(t, Snowflake(40001), msg.ID)
	assert.Equal(t, "hello wumpkit", msg.Content)

	// add reaction
	err = c.CreateReaction(ctx, 30001, 40001, "👍")
	require.NoError(t, err)

	// delete message
	err = c.DeleteMessage(ctx, 30001, 40001)
	require.NoError(t, err)
}

func TestClient_GuildREST(t *testing.T) {
	c, ts := newTestClientWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/guilds/20001":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"id": "20001",
				"name": "Super Guild",
				"owner_id": "10001"
			}`))
		case r.Method == http.MethodPost && r.URL.Path == "/guilds/20001/channels":
			var opts CreateChannelOptions
			err := json.NewDecoder(r.Body).Decode(&opts)
			assert.NoError(t, err)
			assert.Equal(t, "announcements", opts.Name)

			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{
				"id": "30002",
				"guild_id": "20001",
				"name": "announcements",
				"type": 0
			}`))
		default:
			http.NotFound(w, r)
		}
	})
	defer ts.Close()

	ctx := context.Background()

	guild, err := c.FetchGuild(ctx, 20001)
	require.NoError(t, err)
	assert.Equal(t, Snowflake(20001), guild.ID)
	assert.Equal(t, "Super Guild", guild.Name)

	newChan, err := c.CreateChannel(ctx, 20001, CreateChannelOptions{
		Name: "announcements",
	})
	require.NoError(t, err)
	assert.Equal(t, Snowflake(30002), newChan.GetID())
}

func TestClient_WebhookREST(t *testing.T) {
	c, ts := newTestClientWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/channels/30001/webhooks":
			var opts CreateWebhookOptions
			err := json.NewDecoder(r.Body).Decode(&opts)
			assert.NoError(t, err)
			assert.Equal(t, "Captain Hook", opts.Name)

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"id": "50001",
				"channel_id": "30001",
				"name": "Captain Hook",
				"token": "hook_token_123"
			}`))
		case r.Method == http.MethodPost && r.URL.Path == "/webhooks/50001/hook_token_123":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	defer ts.Close()

	ctx := context.Background()

	wh, err := c.CreateWebhook(ctx, 30001, CreateWebhookOptions{
		Name: "Captain Hook",
	})
	require.NoError(t, err)
	assert.Equal(t, Snowflake(50001), wh.ID)
	assert.Equal(t, "Captain Hook", wh.Name)

	_, err = c.ExecuteWebhook(ctx, 50001, "hook_token_123", ExecuteWebhookOptions{
		Content: "Ahoy from webhook",
	})
	require.NoError(t, err)
}

func TestClient_ApplicationCommandREST(t *testing.T) {
	c, ts := newTestClientWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/applications/88755900418551454/commands":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[
				{
					"id": "60001",
					"application_id": "88755900418551454",
					"name": "ping",
					"description": "ping pong command",
					"type": 1
				}
			]`))
		case r.Method == http.MethodPost && r.URL.Path == "/applications/88755900418551454/commands":
			var cmd ChatInputCommand
			err := json.NewDecoder(r.Body).Decode(&cmd)
			assert.NoError(t, err)
			assert.Equal(t, "ping", cmd.Name)

			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{
				"id": "60001",
				"application_id": "88755900418551454",
				"name": "ping",
				"description": "ping pong command",
				"type": 1
			}`))
		default:
			http.NotFound(w, r)
		}
	})
	defer ts.Close()

	ctx := context.Background()
	appID := Snowflake(88755900418551454)

	cmds, err := c.FetchGlobalApplicationCommands(ctx, appID)
	require.NoError(t, err)
	require.Len(t, cmds, 1)
	assert.Equal(t, Snowflake(60001), cmds[0].GetID())
	assert.Equal(t, "ping", cmds[0].GetName())

	cmdToCreate := &ChatInputCommand{
		Name:        "ping",
		Type:        ApplicationCommandTypeChatInput,
		Description: "ping pong command",
	}
	newCmd, err := c.CreateGlobalApplicationCommand(ctx, appID, cmdToCreate)
	require.NoError(t, err)
	assert.Equal(t, Snowflake(60001), newCmd.GetID())
}

func TestREST_WebhookMultipartNoAuthAndGuildOptions(t *testing.T) {
	var gotAuthHeader atomic.Value
	var gotBody atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthHeader.Store(r.Header.Get("Authorization"))
		body, _ := io.ReadAll(r.Body)
		gotBody.Store(string(body))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"1","channel_id":"2","content":"ok"}`))
	}))
	defer srv.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = srv.URL
	client := New(
		context.Background(),
		WithToken("secret_bot_token"),
		WithRESTConfig(cfg),
		WithLogger(slog.New(slog.DiscardHandler)),
	)
	defer client.Shutdown()

	_, err := client.ExecuteWebhook(context.Background(), 123, "wh_token", ExecuteWebhookOptions{
		Content: "hello",
		Wait:    true,
		Files: []File{
			{Name: `evil"name.txt`, Reader: strings.NewReader("payload")},
		},
	})
	require.NoError(t, err)
	assert.Empty(
		t,
		gotAuthHeader.Load().(string),
		"ExecuteWebhook multipart must not send bot Authorization",
	)
	assert.Contains(t, gotBody.Load().(string), `filename="evil\"name.txt"`)

	tooMany := make([]Snowflake, 201)
	_, err = client.BulkBanMembers(context.Background(), 1, BulkBanMembersOptions{UserIDs: tooMany})
	assert.Error(t, err)

	modBytes, err := json.Marshal(ModifyGuildOptions{Name: "new-name"})
	require.NoError(t, err)
	assert.Equal(t, `{"name":"new-name"}`, string(modBytes))

	widgetURL := client.FetchGuildWidgetImage(
		context.Background(),
		42,
		FetchGuildWidgetImageOptions{Style: GuildWidgetStyleBanner2},
	)
	assert.Equal(t, srv.URL+"/guilds/42/widget.png?style=banner2", widgetURL)
}

func TestClient_ChannelPinsAndMessageActor(t *testing.T) {
	c, ts := newTestClientWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/channels/300/messages/pins":
			w.WriteHeader(http.StatusOK)
			qBefore := r.URL.Query().Get("before")
			if qBefore == "" {
				assert.Equal(t, "50", r.URL.Query().Get("limit"))
				_, _ = w.Write([]byte(`{
					"has_more": true,
					"items": [
						{
							"pinned_at": "2026-12-01T12:00:00Z",
							"message": {"id": "10", "channel_id": "300", "content": "newest pin"}
						}
					]
				}`))
				return
			}
			if qBefore == "2026-12-01T13:00:00Z" {
				assert.Equal(t, "25", r.URL.Query().Get("limit"))
			}
			_, _ = w.Write([]byte(`{
				"has_more": false,
				"items": [
					{
						"pinned_at": "2026-12-01T10:00:00Z",
						"message": {"id": "9", "channel_id": "300", "content": "older pin"}
					}
				]
			}`))
		case r.Method == http.MethodPut && r.URL.Path == "/channels/300/messages/pins/10":
			assert.Equal(t, "pin reason", r.Header.Get("X-Audit-Log-Reason"))
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/channels/300/messages/pins/10":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
	})
	defer ts.Close()
	defer c.Shutdown()

	ctx := context.Background()
	before := time.Date(2026, 12, 1, 13, 0, 0, 0, time.UTC)
	page, err := c.FetchChannelPins(ctx, 300, FetchChannelPinsOptions{
		Before: &before,
		Limit:  25,
	})
	require.NoError(t, err)
	assert.False(t, page.HasMore)
	require.Len(t, page.Items, 1)
	assert.Equal(t, Snowflake(9), page.Items[0].Message.ID)

	all, err := c.FetchPinnedMessages(ctx, 300)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, Snowflake(10), all[0].ID)
	assert.Equal(t, Snowflake(9), all[1].ID)

	require.NoError(t, c.PinMessage(ctx, 300, 10, "pin reason"))
	require.NoError(t, c.UnpinMessage(ctx, 300, 10))

	rawJoin := []byte(`{
		"id": "500",
		"channel_id": "300",
		"type": 7,
		"author": {"id": "1", "username": "my_bot", "bot": true},
		"actor": {"id": "77", "username": "inviter_user"}
	}`)
	var msg Message
	require.NoError(t, json.Unmarshal(rawJoin, &msg))
	assert.Equal(t, MessageTypeUserJoin, msg.Type)
	require.NotNil(t, msg.Actor)
	assert.Equal(t, Snowflake(77), msg.Actor.ID)
	assert.Equal(t, "inviter_user", msg.Actor.Username)
}

func TestAuditLog_GuildWidget_Webhook_OnboardingUnmarshal(t *testing.T) {
	// AuditLog with polymorphic application_commands and threads.
	var al AuditLog
	rawAL := `{
		"application_commands": [{"type":1,"id":"10","name":"ping","description":"pong"}],
		"threads": [{"id":"20","type":11,"guild_id":"1","name":"thread-1","rate_limit_per_user":3}],
		"audit_log_entries": [],
		"auto_moderation_rules": [],
		"guild_scheduled_events": [],
		"integrations": [],
		"users": [],
		"webhooks": []
	}`
	require.NoError(t, json.Unmarshal([]byte(rawAL), &al))
	require.Len(t, al.ApplicationCommands, 1)
	assert.IsType(t, &ChatInputCommand{}, al.ApplicationCommands[0])
	require.Len(t, al.Threads, 1)
	assert.IsType(t, &ThreadChannel{}, al.Threads[0])

	// Reusing AuditLog clears stale slices when fields are omitted/null.
	require.NoError(t, json.Unmarshal([]byte(`{"application_commands":null}`), &al))
	assert.Nil(t, al.ApplicationCommands)
	assert.Nil(t, al.Threads)

	// GuildWidget channels omit "type" -> decode as *UnknownChannel preserving ID & Raw.
	var widget GuildWidget
	rawWidget := `{"id":"1","name":"Guild","channels":[{"id":"42","name":"General","position":0}],"members":[],"presence_count":1}`
	require.NoError(t, json.Unmarshal([]byte(rawWidget), &widget))
	require.Len(t, widget.Channels, 1)
	unkCh, ok := widget.Channels[0].(*UnknownChannel)
	require.True(t, ok)
	assert.Equal(t, Snowflake(42), unkCh.ID)
	assert.JSONEq(t, `{"id":"42","name":"General","position":0}`, string(unkCh.Raw))

	// GatewayGuild skips non-GuildChannel entries instead of aborting.
	var gg GatewayGuild
	rawGG := `{"id":"1","name":"Guild","channels":[{"id":"10","type":0,"name":"ok"},{"id":"11","type":999}]}`
	require.NoError(t, json.Unmarshal([]byte(rawGG), &gg))
	require.Len(t, gg.Channels, 1)
	assert.Equal(t, Snowflake(10), gg.Channels[0].GetID())

	// OnboardingPromptOption supports nested emoji object.
	var opt OnboardingPromptOption
	rawOpt := `{"id":"5","channel_ids":[],"role_ids":[],"title":"Pick","emoji":{"id":"99","name":"fire","animated":true}}`
	require.NoError(t, json.Unmarshal([]byte(rawOpt), &opt))
	assert.Equal(t, Snowflake(99), opt.EmojiID)
	assert.Equal(t, "fire", opt.EmojiName)
	assert.True(t, opt.EmojiAnimated)

	// Webhook unmarshals partial source_channel without "type".
	var wh Webhook
	rawWH := `{"id":"7","type":2,"source_channel":{"id":"88","name":"announcements"}}`
	require.NoError(t, json.Unmarshal([]byte(rawWH), &wh))
	srcUnk, ok := wh.SourceChannel.(*UnknownChannel)
	require.True(t, ok)
	assert.Equal(t, Snowflake(88), srcUnk.ID)
}

func TestREST_Batch4Regressions(t *testing.T) {
	var gotStickerBody string
	var gotBulkBody string
	var gotInteractionAuth string
	var gotCallbackFiles bool

	c, ts := newTestClientWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/webhooks/123/tok":
			// ExecuteWebhook with Files + Wait: false returns 204 No Content.
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == "/guilds/1/members/2":
			// AddGuildMember when already in guild returns 204 No Content.
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/guilds/1/bans/99":
			// FetchGuildBan returns 404 when user is not banned.
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":10026,"message":"Unknown Ban"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/guilds/1/stickers":
			bodyBytes, _ := io.ReadAll(r.Body)
			gotStickerBody = string(bodyBytes)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"55","name":"smile","tags":"smile","format_type":1}`))
		case r.Method == http.MethodPut && r.URL.Path == "/applications/1/commands":
			bodyBytes, _ := io.ReadAll(r.Body)
			gotBulkBody = string(bodyBytes)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodPost && r.URL.Path == "/interactions/7/itok/callback":
			gotInteractionAuth = r.Header.Get("Authorization")
			bodyBytes, _ := io.ReadAll(r.Body)
			gotCallbackFiles = strings.Contains(string(bodyBytes), `filename="note.txt"`)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"interaction": {"id":"7","type":2,"response_message_id":"88"},
				"resource": {"type":4,"message":{"id":"88","channel_id":"9","content":"ok"}}
			}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
	})
	defer ts.Close()
	defer c.Shutdown()

	ctx := context.Background()

	// ExecuteWebhook with files + Wait: false must succeed on 204.
	_, err := c.ExecuteWebhook(ctx, 123, "tok", ExecuteWebhookOptions{
		Content: "file test",
		Wait:    false,
		Files:   []File{{Name: "a.txt", Reader: strings.NewReader("hi")}},
	})
	require.NoError(t, err)

	// AddGuildMember returns zero FullMember, nil on 204.
	member, err := c.AddGuildMember(ctx, 1, 2, AddMemberOptions{AccessToken: "oauth"})
	require.NoError(t, err)
	assert.Equal(t, FullMember{}, member)

	// FetchGuildBan returns (nil, nil) on 404.
	ban, err := c.FetchGuildBan(ctx, 1, 99)
	require.NoError(t, err)
	assert.Nil(t, ban)

	// CreateGuildSticker always includes description field even when empty.
	sticker, err := c.CreateGuildSticker(ctx, 1, CreateGuildStickerOptions{
		Name:        "smile",
		Description: "",
		Tags:        "smile",
		File:        File{Name: "s.png", Reader: strings.NewReader("png")},
	})
	require.NoError(t, err)
	assert.Equal(t, Snowflake(1), sticker.GuildID)
	assert.Contains(t, gotStickerBody, `name="description"`)

	// BulkOverwriteGlobalApplicationCommands encodes nil slice as [].
	_, err = c.BulkOverwriteGlobalApplicationCommands(ctx, 1, nil)
	require.NoError(t, err)
	assert.Equal(t, "[]", gotBulkBody)

	// CreateInteractionResponse forwards InteractionCallbackDataMessage.Files, skips bot auth,
	// and decodes InteractionCallbackResponse schema.
	resp, err := c.CreateInteractionResponse(ctx, 7, "itok", CreateInteractionResponseOptions{
		WithResponse: true,
		Response: InteractionResponse{
			Type: InteractionCallbackTypeChannelMessageWithSource,
			Data: InteractionCallbackDataMessage{
				Files: []File{{Name: "note.txt", Reader: strings.NewReader("hello")}},
			},
		},
	})
	require.NoError(t, err)
	assert.Empty(t, gotInteractionAuth)
	assert.True(t, gotCallbackFiles)
	require.NotNil(t, resp)
	assert.Equal(t, Snowflake(7), resp.Interaction.ID)
	assert.Equal(t, Snowflake(88), resp.Interaction.ResponseMessageID)
	require.NotNil(t, resp.Resource)
	assert.Equal(t, InteractionCallbackTypeChannelMessageWithSource, resp.Resource.Type)
	require.NotNil(t, resp.Resource.Message)
	assert.Equal(t, Snowflake(88), resp.Resource.Message.ID)
}

func TestModels_EmojiUserMemberApplicationFlags(t *testing.T) {
	// ApplicationFlags iota constant must have type ApplicationFlags.
	flag := ApplicationFlagAutoModerationRuleCreateBadge
	assert.Equal(t, ApplicationFlags(1<<6), flag)
	assert.True(t, flag.Has(ApplicationFlagAutoModerationRuleCreateBadge))

	// Emoji URL helpers return empty string for unicode emojis (ID == 0).
	unicodeEmoji := Emoji{Name: "👍"}
	assert.Empty(t, unicodeEmoji.URL())
	assert.Empty(t, unicodeEmoji.URLWith(ImageFormatPNG, ImageSize64))

	// User.DefaultAvatarIndex treats empty discriminator like "0".
	u := User{ID: Snowflake(1 << 22), Discriminator: ""}
	assert.Equal(t, 1, u.DefaultAvatarIndex())

	// User.GuildTagBadgeURL guards against zero guild ID and empty badge.
	zeroGuildID := Snowflake(0)
	emptyBadge := ""
	u.PrimaryGuild = &UserPrimaryGuild{IdentityGuildID: &zeroGuildID, Badge: &emptyBadge}
	assert.Empty(t, u.GuildTagBadgeURL())

	// FullMember URL helpers fall back to User.ID when Member.ID == 0.
	fm := FullMember{
		GuildID: 10, Avatar: "av", Banner: "bn",
		User: User{ID: 20},
	}
	assert.Contains(t, fm.AvatarURL(), "/users/20/")
	assert.Contains(t, fm.AvatarURLWith(ImageFormatPNG, ImageSize128), "/users/20/")
	assert.Contains(t, fm.BannerURL(), "/users/20/")
	assert.Contains(t, fm.BannerURLWith(ImageFormatPNG, ImageSize128), "/users/20/")

	// Member.PartialMember clones RoleIDs slice.
	m := Member{ID: 1, GuildID: 2, RoleIDs: []Snowflake{10, 20}}
	pm := m.PartialMember()
	pm.RoleIDs[0] = 99
	assert.Equal(t, Snowflake(10), m.RoleIDs[0])
}

func TestThreeStateSlices_OmitZero(t *testing.T) {
	// nil omits the field (leave unchanged).
	data, err := json.Marshal(ModifyMemberOptions{})
	require.NoError(t, err)
	assert.NotContains(t, string(data), `"roles"`)

	// Empty non-nil slice encodes [] (clear all roles).
	data, err = json.Marshal(ModifyMemberOptions{Roles: []Snowflake{}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"roles":[]}`, string(data))

	// Populated slice replaces roles.
	data, err = json.Marshal(ModifyMemberOptions{Roles: []Snowflake{42}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"roles":["42"]}`, string(data))

	// AllowedMentions.Parse: nil omits, empty slice encodes [] (disable all mentions).
	data, err = json.Marshal(AllowedMentions{})
	require.NoError(t, err)
	assert.NotContains(t, string(data), `"parse"`)

	data, err = json.Marshal(AllowedMentions{Parse: []AllowedMentionType{}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"parse":[]}`, string(data))
}
