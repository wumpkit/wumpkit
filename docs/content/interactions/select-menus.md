---
title: "Select Menus"
weight: 30
---

# Select Menus

Select menus let users choose one or more options from a dropdown list.

Each select menu must be placed in its own Action Row. You can place up to 5 select menus per message across 5 action rows.

## Types of Select Menus

wumpkit supports all five Discord select menu types:

1. **String Select Menu**: Static list of text options you provide.
2. **User Select Menu**: Dropdown populated with guild users and bots.
3. **Role Select Menu**: Dropdown populated with server roles.
4. **Channel Select Menu**: Dropdown populated with channels (filterable by channel type).
5. **Mentionable Select Menu**: Dropdown containing both users and roles.

## String Select Menu

Use `wumpkit.NewStringSelectMenuBuilder` to build custom option lists:

```go
package main

import (
	"context"

	"github.com/wumpkit/wumpkit"
)

func sendColorPicker(ctx context.Context, client *wumpkit.Client, channelID wumpkit.Snowflake) {
	minVals := 1
	menu, err := wumpkit.NewStringSelectMenuBuilder().
		SetCustomID("color_select").
		SetPlaceholder("Choose your favorite color...").
		SetMinValues(&minVals).
		SetMaxValues(1).
		SetOptions([]wumpkit.SelectOptionStructure{
			{
				Label:       "Red",
				Value:       "color_red",
				Description: "Bright crimson hue",
				Emoji:       &wumpkit.PartialEmoji{Name: "🔴"},
			},
			{
				Label:       "Blue",
				Value:       "color_blue",
				Description: "Deep ocean blue",
				Emoji:       &wumpkit.PartialEmoji{Name: "🔵"},
			},
			{
				Label:       "Green",
				Value:       "color_green",
				Description: "Vibrant emerald green",
				Emoji:       &wumpkit.PartialEmoji{Name: "🟢"},
			},
		}).
		Build()
	if err != nil {
		return
	}

	row, err := wumpkit.NewActionRowBuilder().
		AddComponent(menu).
		Build()
	if err != nil {
		return
	}

	_, _ = client.CreateMessage(ctx, channelID, wumpkit.CreateMessageOptions{
		Content:    "Select your preferred profile color:",
		Components: []wumpkit.LayoutComponent{row},
	})
}
```

## User and Role Select Menus

When you want users to pick a user or a role without typing names or IDs manually:

```go
minAssignees := 1
// user picker
userMenu := wumpkit.NewUserSelectMenuBuilder().
	SetCustomID("assignee_select").
	SetPlaceholder("Select a team member...").
	SetMinValues(&minAssignees).
	SetMaxValues(3).
	Build()

// role picker
roleMenu := wumpkit.NewRoleSelectMenuBuilder().
	SetCustomID("role_select").
	SetPlaceholder("Pick server roles...").
	Build()
```

## Channel Select Menu

You can filter channel menus to specific types (such as only text channels or voice channels):

```go
channelMenu := wumpkit.NewChannelSelectMenuBuilder().
	SetCustomID("target_channel").
	SetPlaceholder("Select an announcement channel...").
	SetChannelTypes([]wumpkit.ChannelType{
		wumpkit.ChannelTypeGuildText,
		wumpkit.ChannelTypeGuildAnnouncement,
	}).
	Build()
```

## Handling Selected Values

When a user makes a selection, handle `*wumpkit.ComponentInteraction` using the typed helpers on `in.Data`:

```go
client.OnInteractionCreate(func(ctx context.Context, event wumpkit.InteractionCreateEvent) {
	in, ok := event.Interaction.(*wumpkit.ComponentInteraction)
	if !ok {
		return
	}

	switch in.Data.CustomID {
	case "color_select":
		if picked, ok := in.Data.Value(); ok {
			_ = client.RespondMessage(ctx, in, "You selected: "+picked, wumpkit.RespondMessageOptions{
				Ephemeral: true,
			})
		}
	case "assignee_select":
		if users, ok := in.Data.Users(); ok {
			log.Printf("Selected %d users", len(users))
		}
	case "role_select":
		if roles, ok := in.Data.Roles(); ok {
			log.Printf("Selected %d roles", len(roles))
		}
	case "target_channel":
		if channels, ok := in.Data.Channels(); ok {
			log.Printf("Selected %d channels", len(channels))
		}
	}
})
```

For `ComponentTypeMentionableSelect`, both `in.Data.Users()` (or `in.Data.Members()`) and `in.Data.Roles()` resolve the selected entities from `in.Data.Resolved`.
