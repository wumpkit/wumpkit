package wumpkit

import (
	"context"
	"testing"
)

func BenchmarkInMemoryCache_MessageRingBuffer(b *testing.B) {
	cfg := DefaultCacheConfig()
	cfg.MaxMessagesPerChannel = 128
	cm := NewInMemoryCacheManager(CacheFlagMessages, cfg)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		cm.AddMessage(ctx, Message{
			ID:        Snowflake(i + 1),
			ChannelID: Snowflake(100),
			Content:   "message content",
		})
	}
}

func BenchmarkInMemoryCache_GetMemberParallel(b *testing.B) {
	cm := NewInMemoryCacheManager(CacheFlagsAll, DefaultCacheConfig())
	ctx := context.Background()
	cm.AddMember(ctx, Member{
		ID:      123456,
		GuildID: 654321,
		RoleIDs: []Snowflake{1, 2, 3},
	})

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, ok := cm.GetMember(ctx, 654321, 123456); !ok {
				b.Fatal("expected cached member")
			}
		}
	})
}

func BenchmarkChannel_PermissionsFor(b *testing.B) {
	ch := &TextChannel{
		GuildChannelFields: GuildChannelFields{
			ChannelFields: ChannelFields{ID: 3001, Type: ChannelTypeGuildText},
			GuildID:       1000,
			PermissionOverwrites: []PermissionOverwrite{
				{ID: 1000, Type: PermissionOverwriteTypeRole, Deny: PermissionSendMessages},
				{
					ID:    2001,
					Type:  PermissionOverwriteTypeRole,
					Allow: PermissionSendMessages | PermissionEmbedLinks,
				},
				{ID: 55, Type: PermissionOverwriteTypeMember, Deny: PermissionEmbedLinks},
			},
		},
	}
	member := Member{ID: 55, GuildID: 1000, RoleIDs: []Snowflake{2001, 2002}}
	basePerms := PermissionViewChannel | PermissionSendMessages

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = ch.PermissionsFor(basePerms, member)
	}
}
