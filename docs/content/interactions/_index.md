---
title: "Interactions & UI"
weight: 60
---

# Interactions & UI

Discord interactions let users interact directly with your application through slash commands, clickable buttons, dropdown select menus, and popup modal forms.

wumpkit provides fluent builders to build UI layouts easily and high-level methods to acknowledge and reply to interactions in a single call.

* [Slash Commands](slash-commands/): Defining commands, options, choices, autocomplete, and deferred responses.
* [Buttons](buttons/): Creating interactive buttons, button styles, custom IDs, URLs, and click handlers.
* [Select Menus](select-menus/): String, user, role, channel, and mentionable dropdown select menus.
* [Modals & Text Inputs](modals/): Displaying pop-up forms, collecting user input, and handling modal submissions.
* [Context Menus](context-menus/): Adding right-click menu items to users and messages.
* [Components V2](components-v2/): Layout containers, sections, text displays, and separators.

## Handling `OnInteractionCreate`

All slash commands, context menus, button/select clicks, autocomplete requests, and modal submissions arrive through `bot.OnInteractionCreate`. Use a Go type switch to narrow `event.Interaction` to the concrete interaction type you need:

```go
bot.OnInteractionCreate(func(ctx context.Context, event wumpkit.InteractionCreateEvent) {
	switch in := event.Interaction.(type) {
	case *wumpkit.ChatInputCommandInteraction:
		// slash commands: in.Data.String("name"), in.Data.User("target"), etc.
	case *wumpkit.UserContextMenuCommandInteraction:
		// user right-click commands: in.Data.TargetUser(), in.Data.TargetMember()
	case *wumpkit.MessageContextMenuCommandInteraction:
		// message right-click commands: in.Data.TargetMessage(), in.Data.TargetAuthor()
	case *wumpkit.ComponentInteraction:
		// message buttons and selects: in.Data.CustomID, in.Data.Value(), in.Data.Users(), etc.
	case *wumpkit.AutoCompleteInteraction:
		// autocomplete typing: in.Data.Focused()
	case *wumpkit.ModalSubmitInteraction:
		// modal forms: in.Data.String(id), in.Data.Values(id), in.Data.Bool(id), in.Data.Attachments(id)
	}
})
```

## Components: Messages vs Modals

Discord splits components by where they appear and whether users can interact with them:

- **Message components** sit on messages (`CreateMessageOptions.Components`):
  - **Interactive**: Buttons and Select Menus (`String`, `User`, `Role`, `Mentionable`, `Channel`). Place them inside an `ActionRow` (or a button as a `Section` accessory). Clicking or picking an option triggers `*wumpkit.ComponentInteraction`.
  - **Non-interactive (display and layout)**: `ActionRow`, `Container`, `Section`, `TextDisplay`, `Thumbnail`, `MediaGallery`, `File`, and `Separator`.
- **Modal components** sit inside pop-up modals (`InteractionCallbackDataModal.Components`):
  - **Interactive inputs**: `TextInput`, `RadioGroup`, `CheckboxGroup`, `Checkbox`, `FileUpload`, and any of the 5 Select Menus, each wrapped inside a `LabelComponent` (`NewLabelBuilder().SetComponent(...)`). Submitting the modal triggers `*wumpkit.ModalSubmitInteraction`.
  - **Non-interactive**: `Label`, `TextDisplay`, and legacy `ActionRow`.

See [Interfaces & Dynamic Types](../core-concepts/interfaces-and-types/#components) for all concrete types and `IsMessageComponent()` / `IsModalComponent()` helpers.
