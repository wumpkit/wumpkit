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
