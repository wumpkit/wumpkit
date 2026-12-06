---
title: "Listening to Events"
weight: 3
---

# Listening to Events

Wumpkit dispatches real-time Discord events directly to typed callback functions registered on your `*Client`.

## Registering Event Callbacks

Register callbacks before or after connecting to the Gateway. Each callback receives a `context.Context` and a typed event struct containing the event payload:

```go
package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/wumpkit/wumpkit"
)

func registerEvents(bot *wumpkit.Client) {
	// fired when the bot finishes identifying with discord
	bot.OnReady(func(ctx context.Context, evt wumpkit.ReadyEvent) {
		slog.Info("Connected to Discord",
			"user", evt.User.Username,
			"guilds_count", len(evt.Guilds),
			"shard_id", evt.ShardID,
		)
	})

	// fired when a guild member joins
	bot.OnGuildMemberAdd(func(ctx context.Context, evt wumpkit.GuildMemberAddEvent) {
		fmt.Printf("User %s joined guild %s\n", evt.Member.User.Username, evt.GuildID)
	})

	// fired when an interaction (slash command, button, modal) arrives
	bot.OnInteractionCreate(func(ctx context.Context, evt wumpkit.InteractionCreateEvent) {
		switch in := evt.Interaction.(type) {
		case *wumpkit.ChatInputCommandInteraction:
			fmt.Printf("Received slash command /%s\n", in.Data.Name)
		case *wumpkit.ComponentInteraction:
			fmt.Printf("Received component click: %s\n", in.Data.CustomID)
		}
	})
}
```

## Frequently Used Event Listeners

| Registration Method | Event Payload Struct | When Fired |
| :--- | :--- | :--- |
| `bot.OnReady` | `ReadyEvent` | Initial gateway handshake finished |
| `bot.OnResumed` | `ResumedEvent` | Gateway session resumed after a disconnect |
| `bot.OnMessageCreate` | `MessageCreateEvent` | A message was created in a channel or DM |
| `bot.OnMessageUpdate` | `MessageUpdateEvent` | A message was edited or pinned |
| `bot.OnMessageDelete` | `MessageDeleteEvent` | A single message was deleted |
| `bot.OnInteractionCreate` | `InteractionCreateEvent` | Slash command or button/select/modal interaction |
| `bot.OnGuildCreate` | `GuildCreateEvent` | Bot joined a server or server became available |
| `bot.OnGuildDelete` | `GuildDeleteEvent` | Bot was kicked, banned, or left a server |
| `bot.OnGuildMemberAdd` | `GuildMemberAddEvent` | New member joined a server |
| `bot.OnGuildMemberRemove` | `GuildMemberRemoveEvent` | Member left, was kicked, or banned |
| `bot.OnVoiceStateUpdate` | `VoiceStateUpdateEvent` | Member joined, left, muted, or moved voice channels |

## Dispatch Execution Modes

By default, Wumpkit runs handlers sequentially on each shard's ordered worker queue (`HandlersExecutionSequential`). This preserves event order per shard and avoids races on shared state.

If your bot handles heavy traffic and each event can run independently in its own goroutine, switch to `HandlersExecutionConcurrent`:

```go
bot := wumpkit.New(
	context.Background(),
	wumpkit.WithToken(token),
	wumpkit.WithDispatcherConfig(wumpkit.DispatcherConfig{
		ExecutionMode: wumpkit.HandlersExecutionConcurrent,
	}),
)
```

In concurrent mode, each registered handler spawns a new goroutine as soon as the event payload is unmarshaled.

## Update Events and `Old*` / `New*` Diffs

Many update events carry both the previous cached snapshot and the updated value, such as:

- `ChannelUpdateEvent`: `OldChannel` and `NewChannel` (both `wumpkit.Channel`)
- `GuildUpdateEvent`: `OldGuild` and `NewGuild`
- `GuildMemberUpdateEvent`: `OldMember` and `NewMember`
- `GuildRoleUpdateEvent`: `OldRole` and `NewRole`
- `MessageUpdateEvent`: `OldMessage` (and embedded `Message`)
- `UserUpdateEvent`: `OldUser` and `NewUser`

Before saving the incoming update into cache, Wumpkit reads the existing copy and attaches it to `Old*`.

If the entity was never cached (for example, that `CacheFlag` is off, or an older message was evicted), `Old*` will be nil or its zero value. Always check before comparing:

```go
bot.OnGuildRoleUpdate(func(ctx context.Context, event wumpkit.GuildRoleUpdateEvent) {
	if event.OldRole.ID == 0 {
		return
	}
	if event.OldRole.Name != event.NewRole.Name {
		log.Printf("Role renamed: %s -> %s", event.OldRole.Name, event.NewRole.Name)
	}
})
```

## Handling Panics Yourself

Wumpkit does not catch panics inside your event handlers. If a handler panics, the bot crashes with the normal Go stack trace so bugs are easy to spot.

If you want to keep your bot running when a handler panics, wrap your handler with `defer recover()`:

```go
func withRecovery[E any](fn func(context.Context, E)) func(context.Context, E) {
	return func(ctx context.Context, evt E) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("handler panic: %v", r)
			}
		}()
		fn(ctx, evt)
	}
}

bot.OnInteractionCreate(withRecovery(func(ctx context.Context, evt wumpkit.InteractionCreateEvent) {
	// your handler code
}))
```
