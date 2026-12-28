package wumpkit

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvent_JSONUnmarshaling(t *testing.T) {
	// guildMemberAddEvent
	memberAddJSON := `{
		"guild_id": "111",
		"roles": ["222"],
		"user": {
			"id": "333",
			"username": "wumpkit_user",
			"discriminator": "0"
		}
	}`

	var gma GuildMemberAddEvent
	err := json.Unmarshal([]byte(memberAddJSON), &gma)
	require.NoError(t, err)
	assert.Equal(t, Snowflake(111), gma.GuildID)
	assert.Equal(t, "wumpkit_user", gma.Member.User.Username)
	assert.Equal(t, Snowflake(111), gma.Member.GuildID)

	// threadCreateEvent
	threadJSON := `{
		"id": "555",
		"type": 11,
		"guild_id": "111",
		"name": "cool-thread",
		"newly_created": true
	}`
	var tc ThreadCreateEvent
	err = json.Unmarshal([]byte(threadJSON), &tc)
	require.NoError(t, err)
	require.NotNil(t, tc.Thread)
	assert.Equal(t, Snowflake(555), tc.Thread.ID)
	assert.Equal(t, "cool-thread", tc.Thread.Name)
	assert.True(t, tc.NewlyCreated)

	// channelUpdateEvent
	channelUpdateJSON := `{
		"id": "777",
		"type": 0,
		"name": "general-updated"
	}`
	var cu ChannelUpdateEvent
	err = json.Unmarshal([]byte(channelUpdateJSON), &cu)
	require.NoError(t, err)
	require.NotNil(t, cu.NewChannel)
	assert.Equal(t, Snowflake(777), cu.NewChannel.GetID())
	textCh, ok := cu.NewChannel.(*TextChannel)
	require.True(t, ok)
	assert.Equal(t, "general-updated", textCh.Name)

	// threadUpdateEvent
	threadUpdateJSON := `{
		"id": "555",
		"type": 11,
		"name": "thread-updated"
	}`
	var tu ThreadUpdateEvent
	err = json.Unmarshal([]byte(threadUpdateJSON), &tu)
	require.NoError(t, err)
	require.NotNil(t, tu.NewThread)
	assert.Equal(t, Snowflake(555), tu.NewThread.ID)
	assert.Equal(t, "thread-updated", tu.NewThread.Name)

	// guildRoleUpdateEvent
	roleUpdateJSON := `{
		"guild_id": "111",
		"role": {
			"id": "888",
			"name": "Admin-Updated",
			"color": 255
		}
	}`
	var ru GuildRoleUpdateEvent
	err = json.Unmarshal([]byte(roleUpdateJSON), &ru)
	require.NoError(t, err)
	assert.Equal(t, Snowflake(111), ru.GuildID)
	assert.Equal(t, Snowflake(888), ru.NewRole.ID)
	assert.Equal(t, "Admin-Updated", ru.NewRole.Name)

	// rateLimitedEvent
	rateLimitedJSON := `{
		"opcode": 8,
		"retry_after": 2.5,
		"meta": {
			"guild_id": "111",
			"nonce": "test-nonce"
		}
	}`
	var rle RateLimitedEvent
	err = json.Unmarshal([]byte(rateLimitedJSON), &rle)
	require.NoError(t, err)
	assert.Equal(t, gatewayOpcode(8), rle.Opcode)
	assert.Equal(t, 2.5, rle.RetryAfter)
	assert.Equal(t, Snowflake(111), rle.Meta.GuildID)
	require.NotNil(t, rle.Meta.Nonce)
	assert.Equal(t, "test-nonce", *rle.Meta.Nonce)

	// lobbyMessageCreateEvent
	lobbyMsgJSON := `{
		"id": "1397729799727878254",
		"type": 0,
		"content": "welcome to the party!",
		"lobby_id": "1397729744753266719",
		"channel_id": "1397729744753266719",
		"author": {
			"id": "111",
			"username": "gamer"
		}
	}`
	var lmc LobbyMessageCreateEvent
	err = json.Unmarshal([]byte(lobbyMsgJSON), &lmc)
	require.NoError(t, err)
	assert.Equal(t, Snowflake(1397729799727878254), lmc.ID)
	assert.Equal(t, Snowflake(1397729744753266719), lmc.LobbyID)
	assert.Equal(t, "welcome to the party!", lmc.Content)

	// gameDirectMessageCreateEvent
	gdmJSON := `{
		"id": "1405614357781545021",
		"type": 0,
		"content": "get in friend, we are raiding",
		"channel_id": "1405604229820715098",
		"author": {
			"id": "222",
			"username": "raider"
		}
	}`
	var gdm GameDirectMessageCreateEvent
	err = json.Unmarshal([]byte(gdmJSON), &gdm)
	require.NoError(t, err)
	assert.Equal(t, Snowflake(1405614357781545021), gdm.ID)
	assert.Equal(t, Snowflake(1405604229820715098), gdm.ChannelID)
	assert.Equal(t, "get in friend, we are raiding", gdm.Content)
}

func TestEvents_UpdateParsingShardIDAndCacheSync(t *testing.T) {
	ctx := context.Background()
	cache := NewInMemoryCacheManager(CacheFlagsAll, DefaultCacheConfig())
	d := newDispatcher(ctx, cache, slog.New(slog.DiscardHandler), HandlersExecutionSequential)
	defer d.Shutdown(time.Second)

	// ShardID preservation in custom UnmarshalJSON implementations
	var chunk GuildMembersChunkEvent
	chunk.ShardID = 3
	require.NoError(t, json.Unmarshal([]byte(`{"guild_id":"100","members":[]}`), &chunk))
	assert.Equal(t, ShardID(3), chunk.ShardID)

	var react MessageReactionAddEvent
	react.ShardID = 4
	require.NoError(
		t,
		json.Unmarshal([]byte(`{"user_id":"1","channel_id":"2","message_id":"3"}`), &react),
	)
	assert.Equal(t, ShardID(4), react.ShardID)

	var typing TypingStartEvent
	typing.ShardID = 5
	require.NoError(
		t,
		json.Unmarshal([]byte(`{"user_id":"1","channel_id":"2","timestamp":1}`), &typing),
	)
	assert.Equal(t, ShardID(5), typing.ShardID)

	// verify Update events populate New* fields on json.Unmarshal
	var vsEvt VoiceStateUpdateEvent
	vsEvt.ShardID = 2
	require.NoError(
		t,
		json.Unmarshal(
			[]byte(`{"guild_id":"10","channel_id":"20","user_id":"30","session_id":"vs"}`),
			&vsEvt,
		),
	)
	assert.Equal(t, ShardID(2), vsEvt.ShardID)
	assert.Equal(t, Snowflake(20), vsEvt.NewState.ChannelID)

	var permEvt ApplicationCommandPermissionsUpdateEvent
	require.NoError(
		t,
		json.Unmarshal([]byte(`{"id":"1","application_id":"2","guild_id":"3"}`), &permEvt),
	)
	assert.Equal(t, Snowflake(1), permEvt.NewGuildApplicationCommandPermissions.ID)

	var amEvt AutoModerationRuleUpdateEvent
	require.NoError(
		t,
		json.Unmarshal([]byte(`{"id":"55","guild_id":"3","name":"no-spam"}`), &amEvt),
	)
	assert.Equal(t, "no-spam", amEvt.NewAutoModerationRule.Name)

	var tmEvt ThreadMemberUpdateEvent
	require.NoError(
		t,
		json.Unmarshal([]byte(`{"id":"88","user_id":"99","guild_id":"77","flags":1}`), &tmEvt),
	)
	assert.Equal(t, Snowflake(77), tmEvt.GuildID)
	assert.Equal(t, Snowflake(88), tmEvt.NewMember.ThreadID)

	var entEvt EntitlementUpdateEvent
	require.NoError(t, json.Unmarshal([]byte(`{"id":"111","sku_id":"222"}`), &entEvt))
	assert.Equal(t, Snowflake(111), entEvt.NewEntitlement.ID)

	var presEvt PresenceUpdateEvent
	require.NoError(
		t,
		json.Unmarshal([]byte(`{"user":{"id":"333"},"guild_id":"444","status":"dnd"}`), &presEvt),
	)
	assert.Equal(t, UserStatusDoNotDisturb, presEvt.NewPresence.Status)

	var stageEvt StageInstanceUpdateEvent
	require.NoError(
		t,
		json.Unmarshal([]byte(`{"id":"12","channel_id":"13","topic":"Town Hall"}`), &stageEvt),
	)
	assert.Equal(t, "Town Hall", stageEvt.NewStageInstance.Topic)

	var subEvt SubscriptionUpdateEvent
	require.NoError(t, json.Unmarshal([]byte(`{"id":"91","user_id":"92"}`), &subEvt))
	assert.Equal(t, Snowflake(91), subEvt.NewSubscription.ID)

	var userEvt UserUpdateEvent
	require.NoError(t, json.Unmarshal([]byte(`{"id":"777","username":"updated"}`), &userEvt))
	assert.Equal(t, "updated", userEvt.NewUser.Username)

	// cache synchronization through dispatcher
	var emojiUpdateWG sync.WaitGroup
	emojiUpdateWG.Add(1)
	var observedOldEmojis []Emoji
	d.OnGuildEmojisUpdate(func(ctx context.Context, evt GuildEmojisUpdateEvent) {
		observedOldEmojis = evt.OldEmojis
		emojiUpdateWG.Done()
	})

	readyDone := make(chan struct{})
	d.OnReady(func(ctx context.Context, evt ReadyEvent) { close(readyDone) })
	d.Dispatch(
		0,
		string(GatewayEventReady),
		[]byte(`{"v":10,"user":{"id":"500","username":"botname"},"session_id":"s"}`),
	)
	<-readyDone
	botUser, ok := cache.GetUser(ctx, 500)
	require.True(t, ok)
	assert.Equal(t, "botname", botUser.Username)

	cache.AddEmoji(ctx, Emoji{ID: 1, GuildID: 900, Name: "old1"})
	cache.AddEmoji(ctx, Emoji{ID: 2, GuildID: 900, Name: "kept"})
	d.Dispatch(
		0,
		string(GatewayEventGuildEmojisUpdate),
		[]byte(`{"guild_id":"900","emojis":[{"id":"2","name":"kept"},{"id":"3","name":"added"}]}`),
	)
	emojiUpdateWG.Wait()
	assert.Len(t, observedOldEmojis, 2)
	_, hasOld1 := cache.GetEmoji(ctx, 1)
	assert.False(t, hasOld1, "removed emoji must be deleted from cache")
	_, hasAdded := cache.GetEmoji(ctx, 3)
	assert.True(t, hasAdded)

	seDone := make(chan struct{}, 3)
	d.OnGuildScheduledEventCreate(
		func(ctx context.Context, evt GuildScheduledEventCreateEvent) { seDone <- struct{}{} },
	)
	d.OnGuildScheduledEventUpdate(func(ctx context.Context, evt GuildScheduledEventUpdateEvent) {
		assert.Equal(t, "v1", evt.OldGuildScheduledEvent.Name)
		assert.Equal(t, "v2", evt.NewGuildScheduledEvent.Name)
		seDone <- struct{}{}
	})
	d.OnGuildScheduledEventDelete(
		func(ctx context.Context, evt GuildScheduledEventDeleteEvent) { seDone <- struct{}{} },
	)

	d.Dispatch(
		0,
		string(GatewayEventGuildScheduledEventCreate),
		[]byte(`{"id":"800","guild_id":"900","name":"v1"}`),
	)
	<-seDone
	assert.True(t, cache.HasGuildScheduledEvent(ctx, 800))

	d.Dispatch(
		0,
		string(GatewayEventGuildScheduledEventUpdate),
		[]byte(`{"id":"800","guild_id":"900","name":"v2"}`),
	)
	<-seDone
	cachedSE, ok := cache.GetGuildScheduledEvent(ctx, 800)
	require.True(t, ok)
	assert.Equal(t, "v2", cachedSE.Name)

	d.Dispatch(
		0,
		string(GatewayEventGuildScheduledEventDelete),
		[]byte(`{"id":"800","guild_id":"900","name":"v2"}`),
	)
	<-seDone
	assert.False(t, cache.HasGuildScheduledEvent(ctx, 800))
}

func TestEvent_ThreadCreateSlowmodeAndFlatUpdateEvents(t *testing.T) {
	var tc ThreadCreateEvent
	require.NoError(
		t,
		json.Unmarshal(
			[]byte(
				`{"id":"555","type":11,"guild_id":"111","name":"slow-thread","rate_limit_per_user":15,"newly_created":true}`,
			),
			&tc,
		),
	)
	require.NotNil(t, tc.Thread)
	assert.Equal(t, 15*time.Second, tc.Thread.RateLimitPerUser)
	assert.True(t, tc.NewlyCreated)

	var soundEvt GuildSoundboardSoundUpdateEvent
	require.NoError(
		t,
		json.Unmarshal(
			[]byte(
				`{"sound_id":"77","name":"horn","volume":0.8,"available":true,"guild_id":"111"}`,
			),
			&soundEvt,
		),
	)
	assert.Equal(t, Snowflake(77), soundEvt.NewSound.SoundID)
	assert.Equal(t, "horn", soundEvt.NewSound.Name)

	var intEvt IntegrationUpdateEvent
	require.NoError(
		t,
		json.Unmarshal(
			[]byte(`{"id":"88","name":"twitch","type":"twitch","enabled":true,"guild_id":"111"}`),
			&intEvt,
		),
	)
	assert.Equal(t, Snowflake(111), intEvt.GuildID)
	assert.Equal(t, Snowflake(88), intEvt.NewIntegration.ID)
	assert.Equal(t, "twitch", intEvt.NewIntegration.Name)
}
