package wumpkit

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannel_FollowedChannelInterface(t *testing.T) {
	fc := &FollowedChannel{
		ChannelID: Snowflake(123456789012345678),
		WebhookID: Snowflake(987654321098765432),
	}

	// verify Channel interface compliance
	var ch Channel = fc
	assert.Equal(t, Snowflake(123456789012345678), ch.GetID())
	assert.Equal(t, ChannelTypeGuildAnnouncement, ch.GetType())
	assert.Equal(t, "<#123456789012345678>", ch.Mention())
	assert.Equal(t, "<#123456789012345678>", ch.String())

	data, err := ch.MarshalJSON()
	require.NoError(t, err)
	assert.True(t, json.Valid(data))
}

func TestChannel_RateLimitSecondsAndFallbackTypes(t *testing.T) {
	ch, err := UnmarshalChannel(
		[]byte(`{"id":"1","type":0,"guild_id":"2","rate_limit_per_user":120}`),
	)
	require.NoError(t, err)
	tc, ok := ch.(*TextChannel)
	require.True(t, ok)
	assert.Equal(t, 120*time.Second, tc.RateLimitPerUser)
	chJSON, err := json.Marshal(tc)
	require.NoError(t, err)
	assert.Contains(t, string(chJSON), `"rate_limit_per_user":120`)

	dirCh, err := UnmarshalChannel([]byte(`{"id":"2","type":14,"guild_id":"2","name":"hub"}`))
	require.NoError(t, err)
	assert.IsType(t, &DirectoryChannel{}, dirCh)

	unkCh, err := UnmarshalChannel([]byte(`{"id":"3","type":999}`))
	require.NoError(t, err)
	assert.IsType(t, &UnknownChannel{}, unkCh)
}

func TestChannel_UnmarshalAllTypesAndRateLimit(t *testing.T) {
	tests := []struct {
		name      string
		payload   string
		checkType any
	}{
		{
			"text",
			`{"id":"1","type":0,"guild_id":"10","name":"t","rate_limit_per_user":5}`,
			&TextChannel{},
		},
		{"dm", `{"id":"2","type":1,"recipients":[]}`, &DMChannel{}},
		{
			"voice",
			`{"id":"3","type":2,"guild_id":"10","bitrate":64000,"rate_limit_per_user":3}`,
			&VoiceChannel{},
		},
		{"group_dm", `{"id":"4","type":3,"recipients":[]}`, &GroupDMChannel{}},
		{"category", `{"id":"5","type":4,"guild_id":"10","name":"cat"}`, &CategoryChannel{}},
		{
			"announcement",
			`{"id":"6","type":5,"guild_id":"10","rate_limit_per_user":9}`,
			&AnnouncementChannel{},
		},
		{
			"announcement_thread",
			`{"id":"7","type":10,"guild_id":"10","parent_id":"6","rate_limit_per_user":2}`,
			&ThreadChannel{},
		},
		{
			"public_thread",
			`{"id":"8","type":11,"guild_id":"10","parent_id":"1","rate_limit_per_user":4}`,
			&ThreadChannel{},
		},
		{
			"private_thread",
			`{"id":"9","type":12,"guild_id":"10","parent_id":"1","rate_limit_per_user":6}`,
			&ThreadChannel{},
		},
		{
			"stage",
			`{"id":"10","type":13,"guild_id":"10","rate_limit_per_user":8}`,
			&StageVoiceChannel{},
		},
		{"directory", `{"id":"11","type":14,"guild_id":"10"}`, &DirectoryChannel{}},
		{
			"forum",
			`{"id":"12","type":15,"guild_id":"10","rate_limit_per_user":12}`,
			&ForumChannel{},
		},
		{
			"media",
			`{"id":"13","type":16,"guild_id":"10","rate_limit_per_user":14}`,
			&MediaChannel{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ch, err := UnmarshalChannel([]byte(tc.payload))
			require.NoError(t, err)
			assert.IsType(t, tc.checkType, ch)

			marshaled, err := json.Marshal(ch)
			require.NoError(t, err)
			roundtrip, err := UnmarshalChannel(marshaled)
			require.NoError(t, err)
			assert.Equal(t, ch.GetID(), roundtrip.GetID())
			if mc, ok := ch.(GuildMessageChannel); ok {
				assert.Equal(
					t,
					mc.GetRateLimitPerUser(),
					roundtrip.(GuildMessageChannel).GetRateLimitPerUser(),
				)
			}
		})
	}
}

func TestChannel_ObfuscatedChannel(t *testing.T) {
	assert.Equal(t, ChannelFlags(1<<17), ChannelFlagObfuscated)
	assert.Equal(t, ChannelFlags(131072), ChannelFlagObfuscated)

	raw := `{
		"id": "999",
		"type": 0,
		"guild_id": "100",
		"name": "___hidden___",
		"position": 3,
		"parent_id": "200",
		"flags": 131072,
		"topic": null,
		"nsfw": null,
		"rate_limit_per_user": null,
		"permission_overwrites": [
			{"id": "100", "type": 0, "allow": "0", "deny": "1024"}
		]
	}`

	ch, err := UnmarshalChannel([]byte(raw))
	require.NoError(t, err)

	tc, ok := ch.(*TextChannel)
	require.True(t, ok)
	assert.Equal(t, ChannelObfuscatedName, tc.GetName())
	assert.True(t, tc.GetFlags().Has(ChannelFlagObfuscated))
	assert.True(t, tc.GetFlags().IsObfuscated())
	assert.True(t, tc.IsObfuscated())
	assert.True(t, IsChannelObfuscated(tc))
	assert.False(t, IsChannelObfuscated(nil))
	assert.False(t, IsChannelObfuscated(&DMChannel{ID: 1}))

	perms := tc.PermissionsFor(PermissionViewChannel|PermissionSendMessages, Member{
		ID:      5,
		GuildID: 100,
	})
	assert.False(t, perms.Has(PermissionViewChannel))

	var pc PartialChannel
	require.NoError(t, json.Unmarshal([]byte(`{"id":"999","type":0,"flags":131072}`), &pc))
	assert.True(t, pc.IsObfuscated())

	// verify ThreadChannelFields.IsObfuscated() and GuildChannel interface behavior
	rawThread := `{
		"id": "1001",
		"type": 11,
		"guild_id": "100",
		"parent_id": "999",
		"name": "___hidden___",
		"flags": 131072
	}`
	threadCh, err := UnmarshalChannel([]byte(rawThread))
	require.NoError(t, err)
	gc, ok := threadCh.(GuildChannel)
	require.True(t, ok)
	assert.True(t, gc.IsObfuscated())
}

func TestUnmarshalChannel_NilOnError(t *testing.T) {
	types := []ChannelType{
		ChannelTypeGuildText,
		ChannelTypeDM,
		ChannelTypeGuildVoice,
		ChannelTypeGroupDM,
		ChannelTypeGuildCategory,
		ChannelTypeGuildAnnouncement,
		ChannelTypeAnnouncementThread,
		ChannelTypePublicThread,
		ChannelTypePrivateThread,
		ChannelTypeGuildStageVoice,
		ChannelTypeGuildDirectory,
		ChannelTypeGuildForum,
		ChannelTypeGuildMedia,
		ChannelType(999),
	}

	for _, typ := range types {
		payload := fmt.Appendf(nil, `{"id":123,"type":%d}`, typ)
		ch, err := UnmarshalChannel(payload)
		assert.Error(t, err, "type=%d", typ)
		assert.Nil(t, ch, "type=%d", typ)
	}
}

func TestResolvedThread_PermissionsRoundTrip(t *testing.T) {
	raw := `{"id":"101","type":11,"guild_id":"10","parent_id":"20","name":"help","rate_limit_per_user":5,"permissions":"2048"}`
	var rt ResolvedThread
	require.NoError(t, json.Unmarshal([]byte(raw), &rt))
	assert.Equal(t, Snowflake(101), rt.ID)
	assert.Equal(t, 5*time.Second, rt.RateLimitPerUser)
	assert.Equal(t, PermissionSendMessages, rt.Permissions)

	encoded, err := json.Marshal(&rt)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"permissions":"2048"`)
	assert.Contains(t, string(encoded), `"rate_limit_per_user":5`)

	var rt2 ResolvedThread
	require.NoError(t, json.Unmarshal(encoded, &rt2))
	assert.Equal(t, PermissionSendMessages, rt2.Permissions)
	assert.Equal(t, 5*time.Second, rt2.RateLimitPerUser)

	// Reusing struct clears stale Permissions when omitted.
	require.NoError(t, json.Unmarshal([]byte(`{"id":"102","type":11}`), &rt))
	assert.Equal(t, Permissions(0), rt.Permissions)
}
