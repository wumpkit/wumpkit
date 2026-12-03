---
title: "Bot Presence & Status"
weight: 4
---

# Bot Presence & Status

You can set your bot's online indicator (`online`, `idle`, `dnd`, `invisible`) and custom activity text ("Playing...", "Watching...", "Listening to...") while connected to the Discord Gateway.

## Updating Presence on Startup and Runtime

Call `bot.UpdatePresence(...)` once your shards are connected (for example inside `OnReady`, or later from a timer or admin command):

```go
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/wumpkit/wumpkit"
)

func main() {
	bot := wumpkit.New(
		context.Background(),
		wumpkit.WithToken(os.Getenv("DISCORD_TOKEN")),
		wumpkit.WithGatewayConfig(wumpkit.ShardManagerConfig{
			Intents: wumpkit.GatewayIntentGuilds,
		}),
	)

	bot.OnReady(func(ctx context.Context, event wumpkit.ReadyEvent) {
		err := bot.UpdatePresence(wumpkit.GatewayPresenceUpdate{
			Status: wumpkit.UserStatusOnline,
			Activities: []wumpkit.Activity{
				{
					Name: "with Go & Wumpkit",
					Type: wumpkit.ActivityTypeGame,
				},
			},
			AFK: false,
		})
		if err != nil {
			slog.Error("failed to update presence", "error", err)
		}
	})

	if err := bot.StartGatewayWithSignals(); err != nil {
		slog.Error("bot stopped", "error", err)
	}
}
```

## Available Statuses and Activity Types

**User statuses (`wumpkit.UserStatus`):**
- `wumpkit.UserStatusOnline` (Green dot)
- `wumpkit.UserStatusIdle` (Yellow moon)
- `wumpkit.UserStatusDoNotDisturb` (Red dot)
- `wumpkit.UserStatusInvisible` (Appears offline while still receiving events)

**Activity types (`wumpkit.ActivityType`):**
- `wumpkit.ActivityTypeGame` ("Playing ...")
- `wumpkit.ActivityTypeListening` ("Listening to ...")
- `wumpkit.ActivityTypeWatching` ("Watching ...")
- `wumpkit.ActivityTypeCompeting` ("Competing in ...")
- `wumpkit.ActivityTypeStreaming` ("Streaming ...", also set `URL` to a Twitch or YouTube stream URL)
- `wumpkit.ActivityTypeCustom` (Custom status line)

## Built-in Presence Rate Limiter

Discord disconnects any Gateway shard with close code `4008` ("Rate limited") if it sends more than **5 presence updates every 20 seconds**.

Each `Shard` in Wumpkit includes a dedicated presence rate limiter that enforces this 5-per-20s window automatically on `UpdatePresence` calls. If your code updates presence rapidly (for example, showing live player counts), avoid calling it in a tight loop so calls do not fail or back up.
