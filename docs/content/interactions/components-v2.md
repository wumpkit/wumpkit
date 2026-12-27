---
title: "Components V2"
weight: 60
---

# Components V2

Beyond traditional embeds and button rows, Discord's Components V2 system lets you build full card layouts using containers, text displays, media galleries, separators, and inline section accessories.

To send Components V2 elements in a message, include the `wumpkit.MessageFlagIsComponentsV2` flag.

## Building a V2 Card Layout

```go
package main

import (
	"context"

	"github.com/wumpkit/wumpkit"
)

func sendStatusCard(ctx context.Context, client *wumpkit.Client, channelID wumpkit.Snowflake) error {
	header := wumpkit.NewTextDisplayBuilder().
		SetContent("## Service Status\nAll shards are connected and healthy.").
		Build()

	divider := wumpkit.NewSeparatorBuilder().
		SetDivider(true).
		Build()

	docsBtn := wumpkit.NewButtonBuilder().
		SetStyle(wumpkit.ButtonStyleLink).
		SetLabel("View Docs").
		SetURL("https://example.com/docs").
		Build()

	section, err := wumpkit.NewSectionBuilder().
		AddComponent(wumpkit.NewTextDisplayBuilder().SetContent("Need help? Open the docs.").Build()).
		SetAccessory(docsBtn).
		Build()
	if err != nil {
		return err
	}

	card := wumpkit.NewContainerBuilder().
		SetAccentColor(wumpkit.ColorBlurple).
		AddComponent(header).
		AddComponent(divider).
		AddComponent(section).
		Build()

	_, err := client.CreateMessage(ctx, channelID, wumpkit.CreateMessageOptions{
		Flags:      wumpkit.MessageFlagIsComponentsV2,
		Components: []wumpkit.LayoutComponent{card},
	})
	return err
}
```

## Notes When Using Components V2

- When `MessageFlagIsComponentsV2` is set on a message, Discord expects you to put text inside `TextDisplayComponent` instead of the top-level `Content` or `Embeds` fields.
- `CreateMessageOptions.Components` expects `[]wumpkit.LayoutComponent` (`*ActionRowComponent`, `*ContainerComponent`, `*SectionComponent`, `*TextDisplayComponent`, `*MediaGalleryComponent`, `*FileComponent`, `*SeparatorComponent`).
- When reading components back from an existing message (`msg.Components`), use a Go type switch. See [Interfaces & Dynamic Types](../../core-concepts/interfaces-and-types/#components) for all concrete component types including `*wumpkit.UnknownComponent`.
