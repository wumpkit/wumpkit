package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/wumpkit/wumpkit"
)

func main() {
	token := os.Getenv("DISCORD_TOKEN")
	appIDStr := os.Getenv("DISCORD_APP_ID")
	if token == "" || appIDStr == "" {
		log.Fatal("Both DISCORD_TOKEN and DISCORD_APP_ID environment variables are required")
	}

	appID, err := wumpkit.ParseSnowflake(appIDStr)
	if err != nil {
		log.Fatalf("Invalid DISCORD_APP_ID: %v", err)
	}

	bot := wumpkit.New(
		context.Background(),
		wumpkit.WithToken(token),
		wumpkit.WithGatewayConfig(wumpkit.ShardManagerConfig{
			Intents: wumpkit.GatewayIntentGuilds,
		}),
	)

	// register global slash commands and context menus on READY
	bot.OnReady(func(ctx context.Context, event wumpkit.ReadyEvent) {
		log.Printf("Logged in as %s (ID: %s)", event.User.Username, event.User.ID)

		pingCmd := wumpkit.NewSlashCommandBuilder("ping", "Check bot gateway latency").Build()

		infoCmd := wumpkit.NewSlashCommandBuilder("info", "Get user information").
			AddUserOption("target", "Target user to inspect", false).
			AddStringOption(
				"detail",
				"Detail level",
				false,
				wumpkit.NewStringChoice("Standard", "standard"),
				wumpkit.NewStringChoice("Extended", "extended"),
			).
			AddOption(&wumpkit.ApplicationCommandOptionString{
				OptionBase: wumpkit.OptionBase{
					Type:        wumpkit.ApplicationCommandOptionTypeString,
					Name:        "topic",
					Description: "Optional topic filter (supports autocomplete)",
				},
				ChoiceBase: wumpkit.ChoiceBase{
					Autocomplete: true,
				},
			}).
			Build()

		userProfileCmd := wumpkit.NewUserCommandBuilder("User Profile").Build()
		inspectMsgCmd := wumpkit.NewMessageCommandBuilder("Inspect Message").Build()

		commands := []wumpkit.ApplicationCommand{pingCmd, infoCmd, userProfileCmd, inspectMsgCmd}
		synced, err := bot.BulkOverwriteGlobalApplicationCommands(ctx, appID, commands)
		if err != nil {
			log.Fatalf("Failed synchronizing application commands: %v", err)
		}
		log.Printf("Successfully synchronized %d application commands", len(synced))
	})

	bot.OnInteractionCreate(func(ctx context.Context, event wumpkit.InteractionCreateEvent) {
		switch in := event.Interaction.(type) {
		case *wumpkit.ChatInputCommandInteraction:
			handleSlashCommand(ctx, bot, appID, in)
		case *wumpkit.AutoCompleteInteraction:
			handleAutocomplete(ctx, bot, in)
		case *wumpkit.UserContextMenuCommandInteraction:
			handleUserCommand(ctx, bot, in)
		case *wumpkit.MessageContextMenuCommandInteraction:
			handleMessageCommand(ctx, bot, in)
		}
	})

	log.Println("Starting Slash Commands Bot...")
	if err := bot.StartGatewayWithSignals(); err != nil {
		log.Fatalf("Bot error: %v", err)
	}
}

func handleSlashCommand(
	ctx context.Context,
	bot *wumpkit.Client,
	appID wumpkit.Snowflake,
	in *wumpkit.ChatInputCommandInteraction,
) {
	switch in.Data.Name {
	case "ping":
		latency := bot.ShardManager().AverageLatency()
		_ = bot.RespondMessage(ctx, in, fmt.Sprintf("Pong! Gateway Latency: %v", latency))

	case "info":
		_ = bot.DeferResponse(ctx, in, false)

		target := *in.Author()
		if u, ok := in.Data.User("target"); ok {
			target = u
		}
		detail, ok := in.Data.String("detail")
		if !ok {
			detail = "standard"
		}
		topic, _ := in.Data.String("topic")

		desc := fmt.Sprintf(
			"%s: %s\n%s: %s\n%s: %s",
			wumpkit.InlineCode("Username"), target.Username,
			wumpkit.InlineCode("User ID"), target.ID,
			wumpkit.InlineCode("Detail"), detail,
		)
		if topic != "" {
			desc += fmt.Sprintf("\n%s: %s", wumpkit.InlineCode("Topic"), topic)
		}

		embed, err := wumpkit.NewEmbedBuilder().
			SetTitle("User Information").
			SetDescription(desc).
			SetThumbnail(target.AvatarURL()).
			SetColor(wumpkit.ColorSummerSky).
			SetTimestamp(time.Now()).
			Build()
		if err != nil {
			log.Printf("Failed to build embed: %v", err)
			return
		}

		_, _ = bot.EditOriginalInteractionResponse(
			ctx,
			appID,
			in.GetToken(),
			wumpkit.EditFollowupMessageOptions{Embeds: &[]wumpkit.Embed{embed}},
		)
	}
}

func handleAutocomplete(
	ctx context.Context,
	bot *wumpkit.Client,
	in *wumpkit.AutoCompleteInteraction,
) {
	focused := in.Data.Focused()
	if focused == nil || focused.Name != "topic" {
		return
	}

	prefix := strings.ToLower(focused.String())
	allTopics := []string{"gateway", "rest", "caching", "components", "modals"}
	var choices []wumpkit.ApplicationCommandOptionChoice
	for _, t := range allTopics {
		if strings.HasPrefix(t, prefix) {
			choices = append(choices, wumpkit.ApplicationCommandOptionChoice{Name: t, Value: t})
		}
	}
	_ = bot.RespondAutocomplete(ctx, in, choices)
}

func handleUserCommand(
	ctx context.Context,
	bot *wumpkit.Client,
	in *wumpkit.UserContextMenuCommandInteraction,
) {
	if in.Data.Name != "User Profile" {
		return
	}

	targetUser, ok := in.Data.TargetUser()
	if !ok {
		return
	}
	msg := fmt.Sprintf("User: %s (ID: %s)", targetUser.Username, targetUser.ID)
	if member, ok := in.Data.TargetMember(); ok && member.Nickname != "" {
		msg += fmt.Sprintf(" | Nickname: %s", member.Nickname)
	}
	_ = bot.RespondMessage(ctx, in, msg, wumpkit.RespondMessageOptions{Ephemeral: true})
}

func handleMessageCommand(
	ctx context.Context,
	bot *wumpkit.Client,
	in *wumpkit.MessageContextMenuCommandInteraction,
) {
	if in.Data.Name != "Inspect Message" {
		return
	}

	msg, ok := in.Data.TargetMessage()
	if !ok {
		return
	}
	authorName := msg.Author.Username
	if author, ok := in.Data.TargetAuthor(); ok {
		authorName = author.Username
	}
	reply := fmt.Sprintf("Message %s by %s (%d chars)", msg.ID, authorName, len(msg.Content))
	_ = bot.RespondMessage(ctx, in, reply, wumpkit.RespondMessageOptions{Ephemeral: true})
}
