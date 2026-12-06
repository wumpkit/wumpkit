---
title: "Channels"
weight: 10
---

# Channels

Channels are the spaces where guild conversations and media sharing happen.

## Creating Channels

Use `CreateChannel` on your client to create a text channel, voice channel, category, or forum:

```go
package main

import (
	"context"
	"log"

	"github.com/wumpkit/wumpkit"
)

func createServerChannels(ctx context.Context, client *wumpkit.Client, guildID wumpkit.Snowflake) {
	// create a text channel
	textChannel, err := client.CreateChannel(ctx, guildID, wumpkit.CreateChannelOptions{
		Name:  "announcements",
		Type:  wumpkit.ChannelTypeGuildText,
		Topic: "Official server news and updates",
	})
	if err != nil {
		log.Printf("failed to create text channel: %v", err)
		return
	}

	if textCh, ok := textChannel.(*wumpkit.TextChannel); ok {
		log.Printf("created channel %s (ID: %s)", textCh.Name, textCh.ID)
	}
}
```

## Common Channel Types

* `wumpkit.ChannelTypeGuildText`: Standard text channel.
* `wumpkit.ChannelTypeGuildVoice`: Voice chat channel.
* `wumpkit.ChannelTypeGuildCategory`: Organizational category folder.
* `wumpkit.ChannelTypeGuildAnnouncement`: News channel that other servers can follow.
* `wumpkit.ChannelTypeGuildForum`: Forum channel organizing discussions into dedicated threads.

## Setting Permission Overwrites

You can lock down channels or hide them from specific roles by configuring permission overwrites upon creation:

```go
func createPrivateStaffChannel(ctx context.Context, client *wumpkit.Client, guildID, staffRoleID, everyoneRoleID wumpkit.Snowflake) {
	_, err := client.CreateChannel(ctx, guildID, wumpkit.CreateChannelOptions{
		Name: "staff-only",
		Type: wumpkit.ChannelTypeGuildText,
		PermissionOverwrites: []wumpkit.PermissionOverwrite{
			{
				ID:   everyoneRoleID,
				Type: wumpkit.PermissionOverwriteTypeRole,
				Deny: wumpkit.PermissionViewChannel,
			},
			{
				ID:    staffRoleID,
				Type:  wumpkit.PermissionOverwriteTypeRole,
				Allow: wumpkit.PermissionViewChannel | wumpkit.PermissionSendMessages,
			},
		},
	})
	if err != nil {
		log.Printf("failed to create staff channel: %v", err)
	}
}
```

## Modifying Existing Channels

Use `ModifyGuildChannel` to change a channel's name, topic, category parent, or slowmode:

```go
slowmode := 10 // 10 seconds between user messages

_, err := client.ModifyGuildChannel(ctx, channelID, wumpkit.ModifyGuildChannelOptions{
	Name:                 "general-chat",
	Topic:                "Hang out and talk about code",
	RateLimitPerUser:     &slowmode,
	Reason:               "Updated channel rules",
})
```

## Listing Guild Channels

Fetch every channel in a server using `FetchGuildChannels`:

```go
channels, err := client.FetchGuildChannels(ctx, guildID)
if err != nil {
	log.Printf("failed to list channels: %v", err)
	return
}

for _, ch := range channels {
	if named, ok := ch.(wumpkit.NamedChannel); ok {
		log.Printf("#%s (Type: %v)", named.GetName(), ch.GetType())
	}
}
```

Note that `FetchGuildChannels` only returns channels the bot can view (`VIEW_CHANNEL`), whereas Gateway caches populated by `GUILD_CREATE` or `CHANNEL_CREATE` can include obfuscated hidden channels.

## Obfuscated Channels

Discord obfuscates Gateway channel payloads when the user or bot does not have `VIEW_CHANNEL` permission on a guild channel. In those payloads:

- `ChannelFlagObfuscated` (`1 << 17`) is set in `Flags`.
- `Name` is set to `ChannelObfuscatedName` (`"___hidden___"`).
- `PermissionOverwrites` contains a single `@everyone` deny `VIEW_CHANNEL` overwrite.
- Other sensitive metadata (`Topic`, `RateLimitPerUser`, `NSFW`, and similar fields) is omitted or cleared.

Use `IsObfuscated()` on any `GuildChannel`, `PartialChannel`, or `ChannelFlags`, or `IsChannelObfuscated(ch)` when holding a generic `Channel`:

```go
if chs, ok := client.GetGuildChannels(ctx, guildID); ok {
	for _, ch := range chs {
		if ch.IsObfuscated() {
			continue
		}
		log.Printf("#%s", ch.GetName())
	}
}
```

When the bot later gains `VIEW_CHANNEL` permission on an obfuscated channel (or joins the associated voice channel), Discord dispatches a `CHANNEL_UPDATE` event containing the full unobfuscated channel data and updates the cache.

Because channels share common interfaces (`Channel`, `NamedChannel`, `GuildChannel`, `AudioChannel`) over concrete pointer types (`*TextChannel`, `*VoiceChannel`, `*ForumChannel`, `*ThreadChannel`, and more), see [Interfaces & Dynamic Types](../../core-concepts/interfaces-and-types/#channels) for all channel type switches.
