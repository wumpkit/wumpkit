package wumpkit

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestDispatcherWithCache(t *testing.T) (*dispatcher, *InMemoryCacheManager) {
	t.Helper()
	cache := NewInMemoryCacheManager(CacheFlagsAll, DefaultCacheConfig())
	d := newDispatcher(
		context.Background(),
		cache,
		slog.New(slog.DiscardHandler),
		HandlersExecutionSequential,
	)
	t.Cleanup(func() { d.Shutdown(time.Second) })
	return d, cache
}

func TestEventHandler_GuildChannelAndThreadLifecycle(t *testing.T) {
	d, cache := newTestDispatcherWithCache(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	var updatedOldName, updatedNewName string
	wg.Add(1)
	d.OnGuildUpdate(func(ctx context.Context, evt GuildUpdateEvent) {
		updatedOldName = evt.OldGuild.Name
		updatedNewName = evt.NewGuild.Name
		wg.Done()
	})

	var chOldName, chNewName string
	var chWG sync.WaitGroup
	chWG.Add(1)
	d.OnChannelUpdate(func(ctx context.Context, evt ChannelUpdateEvent) {
		if oldNamed, ok := evt.OldChannel.(NamedChannel); ok {
			chOldName = oldNamed.GetName()
		}
		if newNamed, ok := evt.NewChannel.(NamedChannel); ok {
			chNewName = newNamed.GetName()
		}
		chWG.Done()
	})

	d.Dispatch(0, string(GatewayEventGuildCreate), []byte(`{
		"id":"100","name":"Old Guild","owner_id":"1",
		"roles":[{"id":"100","name":"@everyone","permissions":"0"}],
		"channels":[{"id":"200","type":0,"guild_id":"100","name":"general","rate_limit_per_user":10}],
		"members":[{"user":{"id":"10","username":"alice"},"roles":[]}],
		"emojis":[],"stickers":[]
	}`))
	d.Dispatch(
		0,
		string(GatewayEventGuildUpdate),
		[]byte(`{"id":"100","name":"New Guild","owner_id":"1"}`),
	)

	wg.Wait()
	assert.Equal(t, "Old Guild", updatedOldName)
	assert.Equal(t, "New Guild", updatedNewName)

	g, ok := cache.GetGuild(ctx, 100)
	require.True(t, ok)
	assert.Equal(t, "New Guild", g.Name)
	assert.True(t, cache.HasMember(ctx, 100, 10))
	assert.True(t, cache.HasUser(ctx, 10))

	d.Dispatch(
		0,
		string(GatewayEventChannelUpdate),
		[]byte(
			`{"id":"200","type":0,"guild_id":"100","name":"renamed-general","rate_limit_per_user":30}`,
		),
	)
	chWG.Wait()
	assert.Equal(t, "general", chOldName)
	assert.Equal(t, "renamed-general", chNewName)

	ch, ok := cache.GetChannel(ctx, 200)
	require.True(t, ok)
	assert.Equal(t, 30*time.Second, ch.(*TextChannel).RateLimitPerUser)

	// thread create, update, and delete
	var thOldTopic, thNewTopic string
	var thWG sync.WaitGroup
	thWG.Add(1)
	d.OnThreadUpdate(func(ctx context.Context, evt ThreadUpdateEvent) {
		if evt.OldThread != nil {
			thOldTopic = evt.OldThread.Name
		}
		if evt.NewThread != nil {
			thNewTopic = evt.NewThread.Name
		}
		thWG.Done()
	})
	d.Dispatch(
		0,
		string(GatewayEventThreadCreate),
		[]byte(
			`{"id":"300","type":11,"guild_id":"100","parent_id":"200","name":"thread-v1","owner_id":"10","thread_metadata":{"archived":false,"auto_archive_duration":60,"locked":false}}`,
		),
	)
	d.Dispatch(
		0,
		string(GatewayEventThreadUpdate),
		[]byte(
			`{"id":"300","type":11,"guild_id":"100","parent_id":"200","name":"thread-v2","owner_id":"10","thread_metadata":{"archived":false,"auto_archive_duration":60,"locked":false}}`,
		),
	)
	thWG.Wait()
	assert.Equal(t, "thread-v1", thOldTopic)
	assert.Equal(t, "thread-v2", thNewTopic)

	var delWG sync.WaitGroup
	delWG.Add(2)
	d.OnThreadDelete(func(ctx context.Context, evt ThreadDeleteEvent) { delWG.Done() })
	d.OnGuildDelete(func(ctx context.Context, evt GuildDeleteEvent) { delWG.Done() })
	d.Dispatch(
		0,
		string(GatewayEventThreadDelete),
		[]byte(`{"id":"300","type":11,"guild_id":"100","parent_id":"200"}`),
	)
	d.Dispatch(0, string(GatewayEventGuildDelete), []byte(`{"id":"100"}`))
	delWG.Wait()

	assert.False(t, cache.HasChannel(ctx, 300))
	assert.False(t, cache.HasGuild(ctx, 100))
	assert.False(t, cache.HasChannel(ctx, 200))
	assert.False(t, cache.HasMember(ctx, 100, 10))
}

func TestEventHandler_MemberRoleStickerStageAndAutoModSync(t *testing.T) {
	d, cache := newTestDispatcherWithCache(t)
	ctx := context.Background()

	var done sync.WaitGroup
	done.Add(8)

	var oldNick, newNick string
	d.OnGuildMemberUpdate(func(ctx context.Context, evt GuildMemberUpdateEvent) {
		oldNick = evt.OldMember.Nickname
		newNick = evt.NewMember.Nickname
		done.Done()
	})
	var oldRoleName, newRoleName string
	d.OnGuildRoleUpdate(func(ctx context.Context, evt GuildRoleUpdateEvent) {
		oldRoleName = evt.OldRole.Name
		newRoleName = evt.NewRole.Name
		done.Done()
	})
	var oldStickers []Sticker
	d.OnGuildStickersUpdate(func(ctx context.Context, evt GuildStickersUpdateEvent) {
		oldStickers = evt.OldStickers
		done.Done()
	})
	var oldStageTopic, newStageTopic string
	d.OnStageInstanceUpdate(func(ctx context.Context, evt StageInstanceUpdateEvent) {
		oldStageTopic = evt.OldStageInstance.Topic
		newStageTopic = evt.NewStageInstance.Topic
		done.Done()
	})
	var oldRuleName, newRuleName string
	d.OnAutoModerationRuleUpdate(func(ctx context.Context, evt AutoModerationRuleUpdateEvent) {
		oldRuleName = evt.OldAutoModerationRule.Name
		newRuleName = evt.NewAutoModerationRule.Name
		done.Done()
	})
	d.OnGuildMemberRemove(func(ctx context.Context, evt GuildMemberRemoveEvent) { done.Done() })
	d.OnGuildRoleDelete(func(ctx context.Context, evt GuildRoleDeleteEvent) { done.Done() })
	d.OnAutoModerationRuleDelete(
		func(ctx context.Context, evt AutoModerationRuleDeleteEvent) { done.Done() },
	)

	// members
	d.Dispatch(
		0,
		string(GatewayEventGuildMemberAdd),
		[]byte(`{"guild_id":"1","user":{"id":"2","username":"bob"},"nick":"Bobby","roles":[]}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventGuildMemberUpdate),
		[]byte(`{"guild_id":"1","user":{"id":"2","username":"bob"},"nick":"Robert","roles":["5"]}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventGuildMembersChunk),
		[]byte(
			`{"guild_id":"1","chunk_index":0,"chunk_count":1,"members":[{"user":{"id":"3","username":"carol"},"roles":[]}]}`,
		),
	)

	// roles
	d.Dispatch(
		0,
		string(GatewayEventGuildRoleCreate),
		[]byte(`{"guild_id":"1","role":{"id":"5","name":"Mod","permissions":"8"}}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventGuildRoleUpdate),
		[]byte(`{"guild_id":"1","role":{"id":"5","name":"Admin","permissions":"8"}}`),
	)

	// stickers
	cache.AddSticker(ctx, Sticker{ID: 50, GuildID: 1, Name: "old-sticker"})
	d.Dispatch(
		0,
		string(GatewayEventGuildStickersUpdate),
		[]byte(`{"guild_id":"1","stickers":[{"id":"51","name":"new-sticker"}]}`),
	)

	// stage instances
	d.Dispatch(
		0,
		string(GatewayEventStageInstanceCreate),
		[]byte(`{"id":"60","guild_id":"1","channel_id":"61","topic":"Opening"}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventStageInstanceUpdate),
		[]byte(`{"id":"60","guild_id":"1","channel_id":"61","topic":"Q&A"}`),
	)

	// automod rules
	d.Dispatch(
		0,
		string(GatewayEventAutoModerationRuleCreate),
		[]byte(`{"id":"70","guild_id":"1","name":"Rule1"}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventAutoModerationRuleUpdate),
		[]byte(`{"id":"70","guild_id":"1","name":"Rule2"}`),
	)

	// deletes
	d.Dispatch(
		0,
		string(GatewayEventGuildMemberRemove),
		[]byte(`{"guild_id":"1","user":{"id":"2","username":"bob"}}`),
	)
	d.Dispatch(0, string(GatewayEventGuildRoleDelete), []byte(`{"guild_id":"1","role_id":"5"}`))
	d.Dispatch(
		0,
		string(GatewayEventAutoModerationRuleDelete),
		[]byte(`{"id":"70","guild_id":"1","name":"Rule2"}`),
	)

	done.Wait()

	assert.Equal(t, "Bobby", oldNick)
	assert.Equal(t, "Robert", newNick)
	assert.Equal(t, "Mod", oldRoleName)
	assert.Equal(t, "Admin", newRoleName)
	assert.Len(t, oldStickers, 1)
	assert.Equal(t, "Opening", oldStageTopic)
	assert.Equal(t, "Q&A", newStageTopic)
	assert.Equal(t, "Rule1", oldRuleName)
	assert.Equal(t, "Rule2", newRuleName)

	assert.False(t, cache.HasMember(ctx, 1, 2))
	assert.True(t, cache.HasMember(ctx, 1, 3))
	assert.False(t, cache.HasRole(ctx, 5))
	assert.False(t, cache.HasSticker(ctx, 50))
	assert.True(t, cache.HasSticker(ctx, 51))
	assert.False(t, cache.HasAutoModerationRule(ctx, 70))
}

func TestEventHandler_VoiceMessageAndUserSync(t *testing.T) {
	d, cache := newTestDispatcherWithCache(t)
	ctx := context.Background()

	var done sync.WaitGroup
	done.Add(4)

	var oldUserName, newUserName string
	d.OnUserUpdate(func(ctx context.Context, evt UserUpdateEvent) {
		oldUserName = evt.OldUser.Username
		newUserName = evt.NewUser.Username
		done.Done()
	})
	var oldMsgContent, newMsgContent string
	d.OnMessageUpdate(func(ctx context.Context, evt MessageUpdateEvent) {
		oldMsgContent = evt.OldMessage.Content
		newMsgContent = evt.NewMessage.Content
		done.Done()
	})
	d.OnMessageDeleteBulk(func(ctx context.Context, evt MessageDeleteBulkEvent) { done.Done() })

	voiceSteps := 0
	d.OnVoiceStateUpdate(func(ctx context.Context, evt VoiceStateUpdateEvent) {
		voiceSteps++
		if voiceSteps == 3 {
			assert.Equal(t, Snowflake(902), evt.OldState.ChannelID)
			assert.Zero(t, evt.NewState.ChannelID)
			done.Done()
		}
	})

	cache.AddUser(ctx, User{ID: 1, Username: "before"})
	d.Dispatch(0, string(GatewayEventUserUpdate), []byte(`{"id":"1","username":"after"}`))

	d.Dispatch(
		0,
		string(GatewayEventMessageCreate),
		[]byte(`{"id":"10","channel_id":"20","content":"hello"}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventMessageUpdate),
		[]byte(`{"id":"10","channel_id":"20","content":"edited"}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventMessageCreate),
		[]byte(`{"id":"11","channel_id":"20","content":"second"}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventMessageDeleteBulk),
		[]byte(`{"ids":["10","11"],"channel_id":"20","guild_id":"1"}`),
	)

	// join 901 -> move to 902 -> leave (channel_id null)
	d.Dispatch(
		0,
		string(GatewayEventVoiceStateUpdate),
		[]byte(`{"guild_id":"1","channel_id":"901","user_id":"5","session_id":"s"}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventVoiceStateUpdate),
		[]byte(`{"guild_id":"1","channel_id":"902","user_id":"5","session_id":"s"}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventVoiceStateUpdate),
		[]byte(`{"guild_id":"1","channel_id":null,"user_id":"5","session_id":"s"}`),
	)

	done.Wait()

	assert.Equal(t, "before", oldUserName)
	assert.Equal(t, "after", newUserName)
	assert.Equal(t, "hello", oldMsgContent)
	assert.Equal(t, "edited", newMsgContent)
	assert.False(t, cache.HasMessage(ctx, 10))
	assert.False(t, cache.HasMessage(ctx, 11))
	assert.False(t, cache.HasVoiceState(ctx, 1, 5))
}

func TestEventHandler_PartialMessageUpdateAndExtraCacheSync(t *testing.T) {
	d, cache := newTestDispatcherWithCache(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	wg.Add(5)

	d.OnMessageUpdate(func(ctx context.Context, evt MessageUpdateEvent) { wg.Done() })
	d.OnThreadListSync(func(ctx context.Context, evt ThreadListSyncEvent) { wg.Done() })
	d.OnGuildBanAdd(func(ctx context.Context, evt GuildBanAddEvent) { wg.Done() })
	d.OnVoiceStateUpdate(func(ctx context.Context, evt VoiceStateUpdateEvent) { wg.Done() })
	d.OnChannelDelete(func(ctx context.Context, evt ChannelDeleteEvent) { wg.Done() })

	// message create caches author user, partial embed update preserves author and content
	d.Dispatch(
		0,
		string(GatewayEventMessageCreate),
		[]byte(
			`{"id":"501","channel_id":"200","guild_id":"100","content":"check link","author":{"id":"42","username":"bob"},"timestamp":"2026-01-01T00:00:00Z"}`,
		),
	)
	d.Dispatch(
		0,
		string(GatewayEventMessageUpdate),
		[]byte(`{"id":"501","channel_id":"200","embeds":[{"title":"Link Preview"}]}`),
	)

	// thread list sync caches active threads
	d.Dispatch(
		0,
		string(GatewayEventThreadListSync),
		[]byte(
			`{"guild_id":"100","threads":[{"id":"701","type":11,"parent_id":"200","name":"synced"}]}`,
		),
	)

	// guild ban add decaches member
	cache.AddMember(ctx, Member{ID: 77, GuildID: 100})
	d.Dispatch(
		0,
		string(GatewayEventGuildBanAdd),
		[]byte(`{"guild_id":"100","user":{"id":"77","username":"banned"}}`),
	)

	// voice state update with member caches member + user, then channel delete decaches voice state
	d.Dispatch(
		0,
		string(GatewayEventChannelCreate),
		[]byte(`{"id":"800","type":2,"guild_id":"100","name":"voice"}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventVoiceStateUpdate),
		[]byte(
			`{"guild_id":"100","channel_id":"800","user_id":"88","session_id":"vs","member":{"user":{"id":"88","username":"vcuser"},"roles":[]}}`,
		),
	)
	d.Dispatch(
		0,
		string(GatewayEventChannelDelete),
		[]byte(`{"id":"800","type":2,"guild_id":"100","name":"voice"}`),
	)

	wg.Wait()

	assert.True(t, cache.HasUser(ctx, 42))
	cachedMsg, ok := cache.GetMessage(ctx, 501)
	require.True(t, ok)
	assert.Equal(t, Snowflake(42), cachedMsg.Author.ID)
	assert.Equal(t, "check link", cachedMsg.Content)
	assert.Len(t, cachedMsg.Embeds, 1)

	assert.True(t, cache.HasChannel(ctx, 701))
	assert.False(t, cache.HasMember(ctx, 100, 77))
	assert.True(t, cache.HasMember(ctx, 100, 88))
	assert.True(t, cache.HasUser(ctx, 88))
	assert.False(t, cache.HasChannel(ctx, 800))
	assert.False(t, cache.HasVoiceState(ctx, 100, 88))
}

func TestEventHandler_ObfuscatedChannelUnmaskLifecycle(t *testing.T) {
	d, cache := newTestDispatcherWithCache(t)
	ctx := context.Background()

	var createWG, wg sync.WaitGroup
	var oldWasObfuscated, newWasObfuscated bool
	var oldName, newName string
	createWG.Add(1)
	d.OnChannelCreate(func(ctx context.Context, evt ChannelCreateEvent) {
		createWG.Done()
	})
	wg.Add(1)
	d.OnChannelUpdate(func(ctx context.Context, evt ChannelUpdateEvent) {
		oldWasObfuscated = IsChannelObfuscated(evt.OldChannel)
		newWasObfuscated = IsChannelObfuscated(evt.NewChannel)
		if oldCh, ok := evt.OldChannel.(NamedChannel); ok {
			oldName = oldCh.GetName()
		}
		if newCh, ok := evt.NewChannel.(NamedChannel); ok {
			newName = newCh.GetName()
		}
		wg.Done()
	})

	d.Dispatch(0, string(GatewayEventChannelCreate), []byte(
		`{"id":"950","type":0,"guild_id":"100","name":"___hidden___",`+
			`"flags":131072,"topic":null,"rate_limit_per_user":null,`+
			`"permission_overwrites":[{"id":"100","type":0,"allow":"0","deny":"1024"}]}`,
	))
	createWG.Wait()

	cachedHidden, ok := cache.GetChannel(ctx, 950)
	require.True(t, ok)
	assert.True(t, IsChannelObfuscated(cachedHidden))

	d.Dispatch(0, string(GatewayEventChannelUpdate), []byte(
		`{"id":"950","type":0,"guild_id":"100","name":"staff-chat",`+
			`"flags":0,"topic":"Secret chat","rate_limit_per_user":5,`+
			`"permission_overwrites":[{"id":"100","type":0,"allow":"1024","deny":"0"}]}`,
	))

	wg.Wait()

	assert.True(t, oldWasObfuscated)
	assert.False(t, newWasObfuscated)
	assert.Equal(t, ChannelObfuscatedName, oldName)
	assert.Equal(t, "staff-chat", newName)

	cachedVisible, ok := cache.GetChannel(ctx, 950)
	require.True(t, ok)
	assert.False(t, IsChannelObfuscated(cachedVisible))
	tc, ok := cachedVisible.(*TextChannel)
	require.True(t, ok)
	assert.Equal(t, "staff-chat", tc.GetName())
	assert.Equal(t, "Secret chat", tc.Topic)
	assert.Equal(t, 5*time.Second, tc.GetRateLimitPerUser())
}

func TestEventHandler_RoleGuildIDUnavailableDeleteBannerAndPartialMessage(t *testing.T) {
	d, cache := newTestDispatcherWithCache(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	wg.Add(5)

	var updatedBanner string
	d.OnGuildRoleCreate(func(ctx context.Context, evt GuildRoleCreateEvent) {
		assert.Equal(t, Snowflake(100), evt.Role.GuildID)
		wg.Done()
	})
	d.OnGuildRoleUpdate(func(ctx context.Context, evt GuildRoleUpdateEvent) {
		assert.Equal(t, Snowflake(100), evt.NewRole.GuildID)
		wg.Done()
	})
	d.OnGuildDelete(func(ctx context.Context, evt GuildDeleteEvent) {
		wg.Done()
	})
	d.OnGuildMemberUpdate(func(ctx context.Context, evt GuildMemberUpdateEvent) {
		updatedBanner = evt.NewMember.Banner
		wg.Done()
	})
	d.OnMessageUpdate(func(ctx context.Context, evt MessageUpdateEvent) {
		wg.Done()
	})

	// role create & update must copy GuildID onto cached role
	d.Dispatch(
		0,
		string(GatewayEventGuildRoleCreate),
		[]byte(`{"guild_id":"100","role":{"id":"500","name":"Helper","permissions":"0"}}`),
	)
	d.Dispatch(
		0,
		string(GatewayEventGuildRoleUpdate),
		[]byte(`{"guild_id":"100","role":{"id":"500","name":"Senior Helper","permissions":"0"}}`),
	)

	// GUILD_DELETE with unavailable: true must NOT wipe cached guild
	cache.AddGuild(ctx, Guild{ID: 100, Name: "Outage Guild"})
	d.Dispatch(0, string(GatewayEventGuildDelete), []byte(`{"id":"100","unavailable":true}`))

	// GUILD_MEMBER_UPDATE preserves Banner
	d.Dispatch(
		0,
		string(GatewayEventGuildMemberUpdate),
		[]byte(
			`{"guild_id":"100","user":{"id":"2","username":"bob"},"nick":"Bobby","banner":"bhash123","roles":[]}`,
		),
	)

	// partial MESSAGE_UPDATE preserves omitted fields (flags, attachments, mentions) while updating provided fields
	d.Dispatch(
		0,
		string(GatewayEventMessageCreate),
		[]byte(
			`{"id":"900","channel_id":"200","guild_id":"100","content":"hello","flags":4,"author":{"id":"42","username":"bob"},"attachments":[{"id":"1","filename":"pic.png","size":10,"url":"https://x","proxy_url":"https://y"}],"mentions":[{"id":"7","username":"alice"}]}`,
		),
	)
	d.Dispatch(
		0,
		string(GatewayEventMessageUpdate),
		[]byte(`{"id":"900","channel_id":"200","embeds":[{"title":"Preview"}]}`),
	)

	wg.Wait()

	cachedRole, ok := cache.GetRole(ctx, 500)
	require.True(t, ok)
	assert.Equal(t, Snowflake(100), cachedRole.GuildID)

	cachedGuild, ok := cache.GetGuild(ctx, 100)
	require.True(t, ok)
	assert.True(t, cachedGuild.Unavailable)

	assert.Equal(t, "bhash123", updatedBanner)

	cachedMsg, ok := cache.GetMessage(ctx, 900)
	require.True(t, ok)
	assert.Equal(t, "hello", cachedMsg.Content)
	assert.Equal(t, MessageFlags(4), cachedMsg.Flags)
	assert.Len(t, cachedMsg.Attachments, 1)
	assert.Len(t, cachedMsg.Mentions, 1)
	assert.Len(t, cachedMsg.Embeds, 1)
}
