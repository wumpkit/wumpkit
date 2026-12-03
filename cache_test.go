package wumpkit

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCacheManager_CRUD(t *testing.T) {
	ctx := context.Background()
	cm := NewInMemoryCacheManager(CacheFlagsAll, DefaultCacheConfig())

	guildID := Snowflake(1001)
	userID := Snowflake(2001)
	channelID := Snowflake(3001)
	roleID := Snowflake(4001)

	// test Guild
	guild := Guild{ID: guildID, Name: "Test Guild"}
	cm.AddGuild(ctx, guild)
	g, ok := cm.GetGuild(ctx, guildID)
	require.True(t, ok)
	assert.Equal(t, "Test Guild", g.Name)
	assert.True(t, cm.HasGuild(ctx, guildID))

	// test Channel
	ch := &TextChannel{
		GuildChannelFields: GuildChannelFields{
			ChannelFields: ChannelFields{
				ID:   channelID,
				Type: ChannelTypeGuildText,
			},
			GuildID: guildID,
			Name:    "general",
		},
	}
	cm.AddChannel(ctx, ch)
	c, ok := cm.GetChannel(ctx, channelID)
	require.True(t, ok)
	nc, ok := c.(NamedChannel)
	require.True(t, ok)
	assert.Equal(t, "general", nc.GetName())

	channels, ok := cm.GetGuildChannels(ctx, guildID)
	require.True(t, ok)
	assert.Len(t, channels, 1)

	// test Member & User
	user := User{ID: userID, Username: "testuser"}
	member := Member{ID: userID, GuildID: guildID, Nickname: "Tester"}
	cm.AddUser(ctx, user)
	cm.AddMember(ctx, member)

	u, ok := cm.GetUser(ctx, userID)
	require.True(t, ok)
	assert.Equal(t, "testuser", u.Username)

	m, ok := cm.GetMember(ctx, guildID, userID)
	require.True(t, ok)
	assert.Equal(t, "Tester", m.Nickname)

	members, ok := cm.GetGuildMembers(ctx, guildID)
	require.True(t, ok)
	assert.Len(t, members, 1)

	// test Role
	role := Role{ID: roleID, GuildID: guildID, Name: "Admin"}
	cm.AddRole(ctx, role)
	r, ok := cm.GetRole(ctx, roleID)
	require.True(t, ok)
	assert.Equal(t, "Admin", r.Name)

	roles, ok := cm.GetGuildRoles(ctx, guildID)
	require.True(t, ok)
	assert.Len(t, roles, 1)

	// test Deletion
	assert.True(t, cm.DelRole(ctx, guildID, roleID))
	assert.False(t, cm.HasRole(ctx, roleID))

	assert.True(t, cm.DelMember(ctx, guildID, userID))
	assert.False(t, cm.HasMember(ctx, guildID, userID))

	assert.True(t, cm.DelChannel(ctx, channelID))
	assert.False(t, cm.HasChannel(ctx, channelID))

	assert.True(t, cm.DelGuild(ctx, guildID))
	assert.False(t, cm.HasGuild(ctx, guildID))
}

func TestCacheManager_MessageRingBuffer_JDAStyle(t *testing.T) {
	ctx := context.Background()
	cfg := DefaultCacheConfig()
	cfg.MaxMessagesPerChannel = 3
	cm := NewInMemoryCacheManager(CacheFlagsAll, cfg)

	channelA := Snowflake(100)
	channelB := Snowflake(200)

	// add 5 messages to channel A (capacity is 3)
	for i := 1; i <= 5; i++ {
		cm.AddMessage(ctx, Message{
			ID:        Snowflake(i),
			ChannelID: channelA,
			Content:   "msg",
		})
	}

	// messages 1 and 2 should be evicted; 3, 4, 5 should remain
	assert.False(t, cm.HasMessage(ctx, 1))
	assert.False(t, cm.HasMessage(ctx, 2))
	assert.True(t, cm.HasMessage(ctx, 3))
	assert.True(t, cm.HasMessage(ctx, 4))
	assert.True(t, cm.HasMessage(ctx, 5))
	assert.Equal(t, 3, cm.CountMessages(ctx))

	// add 2 messages to channel B
	cm.AddMessage(ctx, Message{ID: 201, ChannelID: channelB, Content: "b1"})
	cm.AddMessage(ctx, Message{ID: 202, ChannelID: channelB, Content: "b2"})
	assert.True(t, cm.HasMessage(ctx, 201))
	assert.True(t, cm.HasMessage(ctx, 202))
	assert.Equal(t, 5, cm.CountMessages(ctx))

	// deleting a message updates channel index
	assert.True(t, cm.DelMessage(ctx, 201))
	assert.False(t, cm.HasMessage(ctx, 201))
	assert.True(t, cm.HasMessage(ctx, 202))

	// deleting channel A evicts all its cached messages
	chA := &TextChannel{
		GuildChannelFields: GuildChannelFields{
			ChannelFields: ChannelFields{ID: channelA, Type: ChannelTypeGuildText},
		},
	}
	cm.AddChannel(ctx, chA)
	cm.DelChannel(ctx, channelA)
	assert.False(t, cm.HasMessage(ctx, 3))
	assert.False(t, cm.HasMessage(ctx, 4))
	assert.False(t, cm.HasMessage(ctx, 5))
	assert.True(t, cm.HasMessage(ctx, 202))
}

func TestCacheManager_DelGuildCleansAutoModScheduledAndMessages(t *testing.T) {
	ctx := context.Background()
	cm := NewInMemoryCacheManager(CacheFlagsAll, DefaultCacheConfig())

	cm.AddAutoModerationRule(ctx, AutoModerationRule{ID: 601, GuildID: 900, Name: "r"})
	cm.AddGuildScheduledEvent(ctx, GuildScheduledEvent{ID: 801, GuildID: 900, Name: "ev"})
	cm.AddGuild(ctx, Guild{ID: 900, Name: "g"})
	cm.AddChannel(ctx, &TextChannel{
		GuildChannelFields: GuildChannelFields{
			ChannelFields: ChannelFields{ID: 701, Type: ChannelTypeGuildText},
			GuildID:       900,
		},
	})
	cm.AddMessage(ctx, Message{ID: 702, ChannelID: 701, Content: "hello"})

	assert.True(t, cm.DelGuild(ctx, 900))
	assert.False(t, cm.HasAutoModerationRule(ctx, 601))
	assert.False(t, cm.HasGuildScheduledEvent(ctx, 801))
	assert.False(t, cm.HasMessage(ctx, 702))
}

func TestCacheManager_UpdateMessageNoDuplicateEvictionAndDelChannelVoiceStates(t *testing.T) {
	ctx := context.Background()
	cfg := DefaultCacheConfig()
	cfg.MaxMessagesPerChannel = 2
	cm := NewInMemoryCacheManager(CacheFlagsAll, cfg)

	chID := Snowflake(500)
	cm.AddMessage(ctx, Message{ID: 1, ChannelID: chID, Content: "first"})
	cm.AddMessage(ctx, Message{ID: 2, ChannelID: chID, Content: "second"})
	// updating message 1 must not consume a second slot in the ring buffer or later evict it
	cm.AddMessage(ctx, Message{ID: 1, ChannelID: chID, Content: "first-edited"})

	assert.True(t, cm.HasMessage(ctx, 1))
	assert.True(t, cm.HasMessage(ctx, 2))
	updated, ok := cm.GetMessage(ctx, 1)
	require.True(t, ok)
	assert.Equal(t, "first-edited", updated.Content)

	// adding message 3 should evict message 1 (still oldest) without leaving duplicates
	cm.AddMessage(ctx, Message{ID: 3, ChannelID: chID, Content: "third"})
	assert.False(t, cm.HasMessage(ctx, 1))
	assert.True(t, cm.HasMessage(ctx, 2))
	assert.True(t, cm.HasMessage(ctx, 3))

	// DelChannel should also clean up voice states and stage instances in that channel
	cm.AddChannel(ctx, &VoiceChannel{
		GuildChannelFields: GuildChannelFields{
			ChannelFields: ChannelFields{ID: 600, Type: ChannelTypeGuildVoice},
			GuildID:       999,
		},
	})
	cm.AddVoiceState(ctx, VoiceState{GuildID: 999, ChannelID: 600, UserID: 42})
	cm.AddStageInstance(ctx, StageInstance{ID: 601, GuildID: 999, ChannelID: 600, Topic: "talk"})

	assert.True(t, cm.DelChannel(ctx, 600))
	assert.False(t, cm.HasVoiceState(ctx, 999, 42))
	assert.False(t, cm.HasStageInstance(ctx, 600))
}

func TestCacheManager_DelGuildWithoutGuildsFlagCleansChildren(t *testing.T) {
	ctx := context.Background()
	cm := NewInMemoryCacheManager(
		CacheFlagRoles|CacheFlagMembers|CacheFlagChannels,
		DefaultCacheConfig(),
	)

	cm.AddRole(ctx, Role{ID: 10, GuildID: 888, Name: "mod"})
	cm.AddMember(ctx, Member{ID: 20, GuildID: 888, Nickname: "nick"})
	cm.AddChannel(ctx, &TextChannel{
		GuildChannelFields: GuildChannelFields{
			ChannelFields: ChannelFields{ID: 30, Type: ChannelTypeGuildText},
			GuildID:       888,
		},
	})

	// returns false because guild itself was not cached, yet children must be removed
	assert.False(t, cm.DelGuild(ctx, 888))
	assert.False(t, cm.HasRole(ctx, 10))
	assert.False(t, cm.HasMember(ctx, 888, 20))
	assert.False(t, cm.HasChannel(ctx, 30))
}
