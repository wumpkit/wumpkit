---
title: "Slash Commands"
weight: 10
---

# Slash Commands

Slash commands let users run commands by typing `/` in Discord. wumpkit provides a fluent command builder and handles interaction responses with simple helper methods.

## Defining Commands

Use `wumpkit.NewSlashCommandBuilder` to construct slash commands:

```go
package main

import (
	"github.com/wumpkit/wumpkit"
)

func buildCommands() []wumpkit.ApplicationCommand {
	// basic ping command
	pingCmd := wumpkit.NewSlashCommandBuilder("ping", "Check bot latency").Build()

	// command with options and choices
	infoCmd := wumpkit.NewSlashCommandBuilder("info", "Look up server or user information").
		AddUserOption("target", "Target user to inspect", false).
		AddStringOption("detail", "Detail level", false,
			wumpkit.NewStringChoice("Standard", "standard"),
			wumpkit.NewStringChoice("Extended", "extended"),
		).
		Build()

	return []wumpkit.ApplicationCommand{pingCmd, infoCmd}
}
```

You can add options for strings, integers, numbers, booleans, users, channels, roles, mentionables, and attachments.

## Registering Commands

Discord requires you to register application commands over REST before they appear in the client. The cleanest pattern is using bulk overwrite in your `OnReady` event:

```go
bot.OnReady(func(ctx context.Context, event wumpkit.ReadyEvent) {
	commands := []wumpkit.ApplicationCommand{pingCmd, infoCmd}

	// register global commands across all servers
	appID := wumpkit.Snowflake(123456789012345678)
	synced, err := bot.BulkOverwriteGlobalApplicationCommands(ctx, appID, commands)
	if err != nil {
		log.Printf("failed syncing commands: %v", err)
		return
	}

	log.Printf("synced %d commands successfully", len(synced))
})
```

Tip: During development, you can register commands to a single server using `bot.BulkOverwriteGuildApplicationCommands()`. Guild commands update instantly, whereas global commands can take a few minutes to roll out across all Discord regions.

## Handling Command Invocations

When a user runs a slash command, Discord fires an `EventInteractionCreate` event. You handle this with `bot.OnInteractionCreate`:

```go
bot.OnInteractionCreate(func(ctx context.Context, event wumpkit.InteractionCreateEvent) {
	// check if this interaction is a slash command
	in, ok := event.Interaction.(*wumpkit.ChatInputCommandInteraction)
	if !ok {
		return
	}

	switch in.Data.Name {
	case "ping":
		latency := bot.ShardManager().AverageLatency()
		_ = bot.RespondMessage(ctx, in, fmt.Sprintf("Pong! Latency is %v", latency))

	case "info":
		target, hasTarget := in.Data.User("target")
		detail, _ := in.Data.String("detail")
		reply := "Server info"
		if hasTarget {
			reply = fmt.Sprintf("User: %s (detail: %s)", target.Username, detail)
		}
		_ = bot.RespondMessage(ctx, in, reply)
	}
})
```

All option helpers available on `in.Data` (searching both top-level options and nested subcommands automatically):
- Values: `in.Data.String(name)`, `in.Data.Int(name)`, `in.Data.Float(name)`, `in.Data.Bool(name)`
- Resolved entities: `in.Data.User(name)`, `in.Data.Member(name)`, `in.Data.Role(name)`, `in.Data.Channel(name)`, `in.Data.Attachment(name)`
- Subcommands & raw options: `in.Data.SubcommandGroup()`, `in.Data.Subcommand()`, `in.Data.Option(name)`

For raw option decoders (`opt.Int()`, `opt.String()`, etc.) and `*TypeMismatchError`, see [Interfaces & Dynamic Types](../../core-concepts/interfaces-and-types/#slash-command-options).

## Immediate and Ephemeral Responses

Discord gives bots 3 seconds to respond to an interaction. If your response is ready right away, use `bot.RespondMessage`:

```go
// public response visible to everyone in the channel
_ = bot.RespondMessage(ctx, in, "Operation completed successfully.")

// ephemeral response visible only to the person who ran the command
_ = bot.RespondMessage(ctx, in, "This message is private to you.", wumpkit.RespondMessageOptions{
	Ephemeral: true,
})
```

## Deferring Long-Running Tasks

If your command needs to perform work that takes longer than 3 seconds (such as querying a database or an external API), defer the response first. This shows a "Bot is thinking..." loading state in Discord:

```go
case "info":
	// 1. acknowledge immediately and show the loading indicator
	if err := bot.DeferResponse(ctx, in, false); err != nil {
		log.Printf("failed deferring response: %v", err)
		return
	}

	// 2. perform background work
	time.Sleep(1 * time.Second)

	// 3. update the original response with your final content
	result := "Here are your query results!"
	_, err := bot.EditOriginalInteractionResponse(ctx, appID, in.GetToken(), wumpkit.EditFollowupMessageOptions{
		Content: &result,
	})
	if err != nil {
		log.Printf("failed updating response: %v", err)
	}
```

## Handling Autocomplete

If an option has autocomplete enabled, Discord sends an `*wumpkit.AutoCompleteInteraction` when the user types in the option input. Use `auto.Data.Focused()` to inspect the option being typed (alongside `auto.Data.Subcommand()` and typed sibling lookups like `auto.Data.String(name)`), and respond using `bot.RespondAutocomplete`:

```go
if auto, ok := event.Interaction.(*wumpkit.AutoCompleteInteraction); ok {
	if focused := auto.Data.Focused(); focused != nil && focused.Name == "query" {
		partial := focused.String()
		log.Printf("Autocompleting query=%q", partial)
	}
	choices := []wumpkit.ApplicationCommandOptionChoice{
		{Name: "First Suggestion", Value: "choice_1"},
		{Name: "Second Suggestion", Value: "choice_2"},
	}
	_ = bot.RespondAutocomplete(ctx, auto, choices)
}
```
