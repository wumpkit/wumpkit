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
	if token == "" {
		log.Fatal("DISCORD_TOKEN environment variable is required")
	}

	bot := wumpkit.New(
		context.Background(),
		wumpkit.WithToken(token),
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

		switch event.Message.Content {
		case "!menu":
			sendInteractiveMenu(ctx, bot, event.Message.ChannelID)
		case "!v2":
			sendComponentsV2Message(ctx, bot, event.Message.ChannelID)
		}
	})

	bot.OnInteractionCreate(func(ctx context.Context, event wumpkit.InteractionCreateEvent) {
		switch in := event.Interaction.(type) {
		case *wumpkit.ComponentInteraction:
			handleComponent(ctx, bot, in)
		case *wumpkit.ModalSubmitInteraction:
			handleModalSubmit(ctx, bot, in)
		}
	})

	log.Println("Starting Components Bot (send !menu or !v2)...")
	if err := bot.StartGatewayWithSignals(); err != nil {
		log.Fatalf("Bot error: %v", err)
	}
}

func sendInteractiveMenu(ctx context.Context, bot *wumpkit.Client, channelID wumpkit.Snowflake) {
	buttonRow, err := wumpkit.NewActionRowBuilder().SetComponent(
		wumpkit.NewButtonBuilder().
			SetCustomID("btn_open_modal").
			SetLabel("Open Survey Modal").
			SetStyle(wumpkit.ButtonStylePrimary).
			Build(),
		wumpkit.NewButtonBuilder().
			SetCustomID("btn_accept").
			SetLabel("Accept").
			SetStyle(wumpkit.ButtonStyleSuccess).
			Build(),
		wumpkit.NewButtonBuilder().
			SetCustomID("btn_decline").
			SetLabel("Decline").
			SetStyle(wumpkit.ButtonStyleDanger).
			Build(),
		wumpkit.NewButtonBuilder().
			SetURL("https://github.com/wumpkit/wumpkit").
			SetLabel("GitHub Docs").
			SetStyle(wumpkit.ButtonStyleLink).
			Build(),
	).Build()
	if err != nil {
		log.Printf("Failed to build button row: %v", err)
		return
	}

	themeMenu, err := wumpkit.NewStringSelectMenuBuilder().
		SetCustomID("select_theme").
		SetPlaceholder("Choose a theme...").
		SetOptions([]wumpkit.SelectOptionStructure{
			{Label: "Summer Sky", Value: "sky", Description: "Light blue theme"},
			{Label: "Emerald", Value: "emerald", Description: "Fresh green theme"},
			{Label: "Ruby", Value: "ruby", Description: "Bold crimson theme"},
		}).
		Build()
	if err != nil {
		log.Printf("Failed to build theme menu: %v", err)
		return
	}
	colorRow, err := wumpkit.NewActionRowBuilder().SetComponent(themeMenu).Build()
	if err != nil {
		log.Printf("Failed to build color row: %v", err)
		return
	}

	mentionableRow, err := wumpkit.NewActionRowBuilder().SetComponent(
		wumpkit.NewMentionableSelectMenuBuilder().
			SetCustomID("select_targets").
			SetPlaceholder("Pick users or roles...").
			SetMaxValues(3).
			Build(),
	).Build()
	if err != nil {
		log.Printf("Failed to build mentionable row: %v", err)
		return
	}

	channelRow, err := wumpkit.NewActionRowBuilder().SetComponent(
		wumpkit.NewChannelSelectMenuBuilder().
			SetCustomID("select_channels").
			SetPlaceholder("Pick text channels...").
			AddChannelType(wumpkit.ChannelTypeGuildText).
			Build(),
	).Build()
	if err != nil {
		log.Printf("Failed to build channel row: %v", err)
		return
	}

	embed, err := wumpkit.NewEmbedBuilder().
		SetTitle("Interactive Component Showcase").
		SetDescription("Try the buttons, select menus, or open the modal form.").
		SetColor(wumpkit.ColorSummerSky).
		SetTimestamp(time.Now()).
		Build()
	if err != nil {
		log.Printf("Failed to build embed: %v", err)
		return
	}

	_, err = bot.CreateMessage(ctx, channelID, wumpkit.CreateMessageOptions{
		Embeds:     []wumpkit.Embed{embed},
		Components: []wumpkit.LayoutComponent{buttonRow, colorRow, mentionableRow, channelRow},
	})
	if err != nil {
		log.Printf("Failed to send menu: %v", err)
	}
}

func sendComponentsV2Message(
	ctx context.Context,
	bot *wumpkit.Client,
	channelID wumpkit.Snowflake,
) {
	section, err := wumpkit.NewSectionBuilder().
		AddComponent(
			wumpkit.NewTextDisplayBuilder().
				SetContent("## Components V2\nClick the button to open the modal form.").
				Build(),
		).
		SetAccessory(
			wumpkit.NewButtonBuilder().
				SetCustomID("btn_open_modal").
				SetLabel("Open Modal").
				SetStyle(wumpkit.ButtonStylePrimary).
				Build(),
		).
		Build()
	if err != nil {
		log.Printf("Failed to build section: %v", err)
		return
	}

	container := wumpkit.NewContainerBuilder().
		SetAccentColor(wumpkit.ColorMediumSeaGreen).
		AddComponent(section).
		AddComponent(wumpkit.NewSeparatorBuilder().SetDivider(true).Build()).
		AddComponent(
			wumpkit.NewTextDisplayBuilder().
				SetContent("Built with `ContainerBuilder` and `MessageFlagIsComponentsV2`.").
				Build(),
		).
		Build()

	_, err = bot.CreateMessage(ctx, channelID, wumpkit.CreateMessageOptions{
		Flags:      wumpkit.MessageFlagIsComponentsV2,
		Components: []wumpkit.LayoutComponent{container},
	})
	if err != nil {
		log.Printf("Failed to send V2 message: %v", err)
	}
}

func openSurveyModal(ctx context.Context, bot *wumpkit.Client, in wumpkit.Interaction) {
	summary := wumpkit.NewLabelBuilder().
		SetLabel("Summary").
		SetDescription("Brief summary of your report").
		SetComponent(
			wumpkit.NewTextInputBuilder().
				SetCustomID("modal_summary").
				SetStyle(wumpkit.TextInputStyleShort).
				SetPlaceholder("Type here...").
				SetRequired(true).
				Build(),
		).
		Build()

	severityGroup, err := wumpkit.NewRadioGroupBuilder().
		SetCustomID("modal_severity").
		AddOption(wumpkit.RadioGroupOption{Value: "low", Label: "Low"}).
		AddOption(wumpkit.RadioGroupOption{Value: "high", Label: "High", Default: true}).
		SetRequired(true).
		Build()
	if err != nil {
		log.Printf("Failed to build severity radio group: %v", err)
		return
	}
	severity := wumpkit.NewLabelBuilder().
		SetLabel("Severity").
		SetComponent(severityGroup).
		Build()

	areasGroup, err := wumpkit.NewCheckboxGroupBuilder().
		SetCustomID("modal_areas").
		AddOption(wumpkit.CheckboxGroupOption{Value: "gateway", Label: "Gateway"}).
		AddOption(wumpkit.CheckboxGroupOption{Value: "rest", Label: "REST API"}).
		SetMinValues(1).
		SetMaxValues(2).
		SetRequired(true).
		Build()
	if err != nil {
		log.Printf("Failed to build areas checkbox group: %v", err)
		return
	}
	areas := wumpkit.NewLabelBuilder().
		SetLabel("Affected Areas").
		SetComponent(areasGroup).
		Build()

	uploads := wumpkit.NewLabelBuilder().
		SetLabel("Attachments").
		SetComponent(
			wumpkit.NewFileUploadBuilder().
				SetCustomID("modal_files").
				SetMinValues(0).
				SetMaxValues(3).
				SetRequired(false).
				Build(),
		).
		Build()

	confirm := wumpkit.NewLabelBuilder().
		SetLabel("Confirm").
		SetComponent(
			wumpkit.NewCheckboxBuilder().
				SetCustomID("modal_confirm").
				SetDefault(true).
				Build(),
		).
		Build()

	_, err = bot.CreateInteractionResponse(
		ctx,
		in.GetID(),
		in.GetToken(),
		wumpkit.CreateInteractionResponseOptions{
			Response: wumpkit.InteractionResponse{
				Type: wumpkit.InteractionCallbackTypeModal,
				Data: wumpkit.InteractionCallbackDataModal{
					CustomID: "survey_modal",
					Title:    "Survey & Bug Report",
					Components: []wumpkit.Component{
						summary,
						severity,
						areas,
						uploads,
						confirm,
					},
				},
			},
		},
	)
	if err != nil {
		log.Printf("Failed to open modal: %v", err)
	}
}

func handleComponent(ctx context.Context, bot *wumpkit.Client, in *wumpkit.ComponentInteraction) {
	user := in.Author()

	switch in.Data.CustomID {
	case "btn_open_modal":
		openSurveyModal(ctx, bot, in)

	case "btn_accept":
		_ = bot.RespondMessage(
			ctx,
			in,
			fmt.Sprintf("%s accepted the terms.", user.DisplayName()),
			wumpkit.RespondMessageOptions{Ephemeral: true},
		)

	case "btn_decline":
		_ = bot.RespondMessage(
			ctx,
			in,
			fmt.Sprintf("%s declined the terms.", user.DisplayName()),
			wumpkit.RespondMessageOptions{Ephemeral: true},
		)

	case "select_theme":
		if theme, ok := in.Data.Value(); ok {
			_ = bot.RespondMessage(
				ctx,
				in,
				fmt.Sprintf("Selected theme: %s", theme),
				wumpkit.RespondMessageOptions{Ephemeral: true},
			)
		}

	case "select_targets":
		users, _ := in.Data.Users()
		roles, _ := in.Data.Roles()
		_ = bot.RespondMessage(
			ctx,
			in,
			fmt.Sprintf("Selected %d users and %d roles.", len(users), len(roles)),
			wumpkit.RespondMessageOptions{Ephemeral: true},
		)

	case "select_channels":
		if channels, ok := in.Data.Channels(); ok {
			names := make([]string, 0, len(channels))
			for _, ch := range channels {
				names = append(names, "#"+ch.Name)
			}
			_ = bot.RespondMessage(
				ctx,
				in,
				"Selected channels: "+strings.Join(names, ", "),
				wumpkit.RespondMessageOptions{Ephemeral: true},
			)
		}
	}
}

func handleModalSubmit(
	ctx context.Context,
	bot *wumpkit.Client,
	in *wumpkit.ModalSubmitInteraction,
) {
	if in.Data.CustomID != "survey_modal" {
		return
	}

	summary, _ := in.Data.String("modal_summary")
	severity, _ := in.Data.String("modal_severity")
	areas, _ := in.Data.Values("modal_areas")
	files, _ := in.Data.Attachments("modal_files")
	confirmed, _ := in.Data.Bool("modal_confirm")

	reply := fmt.Sprintf(
		"Submitted!\nSummary: %s\nSeverity: %s\nAreas: %s\nFiles: %d\nConfirmed: %v",
		summary,
		severity,
		strings.Join(areas, ", "),
		len(files),
		confirmed,
	)
	_ = bot.RespondMessage(ctx, in, reply, wumpkit.RespondMessageOptions{Ephemeral: true})
}
