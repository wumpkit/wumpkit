---
title: "Overview"
---

# Wumpkit Documentation

Welcome to the documentation for **Wumpkit**, a Discord API library for Go (`v1.1.0`).

Wumpkit supports real-time WebSocket Gateway bots, HTTP-based serverless interaction workers, in-memory state caching, REST rate limiting, and multi-process scaling over Redis.

## Quick Example

```go
package main

import (
	"context"
	"log/slog"

	"github.com/wumpkit/wumpkit"
)

func main() {
	bot := wumpkit.New(
		context.Background(),
		wumpkit.WithToken("your_bot_token_here"),
		wumpkit.WithGatewayConfig(wumpkit.ShardManagerConfig{
			Intents: wumpkit.GatewayIntentGuilds |
				wumpkit.GatewayIntentGuildMessages |
				wumpkit.GatewayIntentMessageContent,
		}),
	)

	bot.OnMessageCreate(func(ctx context.Context, event wumpkit.MessageCreateEvent) {
		if event.Message.Author.Bot {
			return
		}
		if event.Message.Content == "!ping" {
			_, _ = bot.CreateMessage(ctx, event.Message.ChannelID, wumpkit.CreateMessageOptions{
				Content: "Pong!",
			})
		}
	})

	if err := bot.StartGatewayWithSignals(); err != nil {
		slog.Error("gateway error", "error", err)
	}
}
```

## Where to Start

- **New to Wumpkit?** Read [Installation](getting-started/installation/), [Quickstart](getting-started/quickstart/), and [Client Options](getting-started/client-options/).
- **Confused by interfaces, `any`, or option panics?** Read [Interfaces & Dynamic Types](core-concepts/interfaces-and-types/).
- **Building commands and UI?** Check [Slash Commands](interactions/slash-commands/), [Buttons](interactions/buttons/), [Select Menus](interactions/select-menus/), [Modals & Text Inputs](interactions/modals/), and [Components V2](interactions/components-v2/).
- **Working with state and scale?** Read [Cache-Aside Pattern](caching/cache-aside/), [Listening to Events](gateway/events/), [Rate Limiting & Buckets](rest/rate-limits/), and [Distributed Redis Cache](clustering/redis/).

Tip: Press `/` anywhere on this site to filter the sidebar pages by title or topic.

## All Sections

* [**Getting Started**](getting-started/): Install Go 1.27+, build your first bot, and configure client options.
* [**Core Concepts**](core-concepts/): Polymorphic interfaces (`Channel`, `Interaction`, `Component`, `ApplicationCommand`, `ApplicationCommandOption`), `any` / `RawMessage` fields, option getters, and builder/dispatcher panics.
* [**Gateway**](gateway/): WebSocket connections, intents, event handlers, `Old*`/`New*` update diffs, and presence updates.
* [**State & Caching**](caching/): Cache architecture, `CacheFlags`, message ring buffers, and cache-aside helpers.
* [**REST API & Rate Limits**](rest/): HTTP requests, `DiscordRestError`, bucket tracking, and Redis stores.
* [**Messages & Content**](messages/): Text messages, embeds, file uploads, polls, reactions, and pagination.
* [**Interactions & UI**](interactions/): Slash commands, buttons, select menus, modals, context menus, and Components V2.
* [**Guilds & Moderation**](guilds/): Channels, members, kicks, bans, roles, and audit logs.
* [**Sharding & Redis**](clustering/): Auto/manual sharding, guild shard routing, and Redis cluster state.
* [**Webhooks & HTTP Bots**](webhooks/): Incoming webhooks and Ed25519 HTTP interaction servers.
* [**OAuth2 & Web Auth**](oauth2/): User login flows, token refresh, and bot invite URLs.
* [**Utilities & Formatting**](utilities/): Markdown helpers, timestamps, color palettes, and snowflakes.
