---
title: "How Caching Works"
weight: 1
---

# How Caching Works

When building Discord bots, making HTTP requests for every command or event is slow and will quickly exhaust your Discord rate limits. Wumpkit solves this by maintaining an in-memory representation of server state.

## Automatic Gateway Synchronization

The cache is not static. When your bot connects to the Gateway, Wumpkit automatically populates and updates the in-memory cache as Discord events stream in:

1. **On Connect (`READY` & `GUILD_CREATE`)**: Wumpkit registers initial guild structures, roles, channels, and member information.
2. **On Changes (`CHANNEL_UPDATE`, `GUILD_ROLE_UPDATE`)**: Updated properties are applied directly to existing cached objects.
3. **On Member Joins/Leaves (`GUILD_MEMBER_ADD`, `GUILD_MEMBER_REMOVE`)**: The internal member collection adds or removes the corresponding user.
4. **On Deletions (`CHANNEL_DELETE`, `GUILD_ROLE_DELETE`)**: Stale entries are immediately purged from memory.

## Thread Safety & Sharded Maps

All cached data in Wumpkit is stored using internal concurrent sharded maps (`internal/shardedmap`). Instead of relying on a single global `sync.RWMutex` that creates contention across shards, keys are distributed across multiple stripes. This allows concurrent reads and writes across different shards without blocking each other.

## Direct In-Memory Lookups

If you need instant access to an object already stored in memory, use the `Get*` family of methods on your client. These methods never perform network calls:

```go
package main

import (
	"context"
	"fmt"

	"github.com/wumpkit/wumpkit"
)

func checkCachedData(ctx context.Context, client *wumpkit.Client, guildID, channelID, userID wumpkit.Snowflake) {
	// look up guild from memory
	if guild, ok := client.GetGuild(ctx, guildID); ok {
		fmt.Printf("Guild Name: %s (Owner: %s)\n", guild.Name, guild.OwnerID)
	}

	// look up channel from memory (returns a wumpkit.Channel interface)
	if channel, ok := client.GetChannel(ctx, channelID); ok {
		if named, ok := channel.(wumpkit.NamedChannel); ok {
			fmt.Printf("Channel Name: #%s\n", named.GetName())
		}
	}

	// look up member in a specific guild
	if member, ok := client.GetMember(ctx, guildID, userID); ok {
		fmt.Printf("Member Nickname: %s\n", member.Nickname)
	}
}
```

Wait: notice `GetChannel` returns the `wumpkit.Channel` interface, so you type-assert `wumpkit.NamedChannel` (or `*wumpkit.TextChannel`) to read the name. See [Interfaces & Dynamic Types](../../core-concepts/interfaces-and-types/#channels) for all channel types.

## Message Ring Buffer (`MaxMessagesPerChannel`)

Message caching (`CacheFlagMessages`) is off by default because busy servers produce large volumes of messages.

When you turn on `CacheFlagMessages`, `InMemoryCacheManager` keeps a bounded per-channel ring buffer controlled by `CacheConfig.MaxMessagesPerChannel` (default `100`). Older messages are overwritten once a channel reaches that cap, preventing memory from growing forever.

```go
cfg := wumpkit.DefaultCacheConfig()
cfg.MaxMessagesPerChannel = 250

cacheMgr := wumpkit.NewInMemoryCacheManager(
	wumpkit.CacheFlagGuilds|
		wumpkit.CacheFlagChannels|
		wumpkit.CacheFlagMessages,
	cfg,
)
```

## Safe `READY` Guild Hydration

On Gateway `READY`, Discord initially sends minimal stub objects for guilds until each full `GUILD_CREATE` arrives. If a shard reconnects and receives `READY` while the cache is already populated, Wumpkit preserves existing cached guild data instead of overwriting it with empty stubs.
