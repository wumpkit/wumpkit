---
title: "Modals & Text Inputs"
weight: 40
---

# Modals & Text Inputs

Modals are popup forms that prompt users to fill out fields. You can open a modal in response to a slash command, button click, or select menu interaction.

A modal supports up to 5 top-level inputs wrapped in `LabelComponent` rows.

## Text Input Styles

Discord supports two styles of text inputs:

* `wumpkit.TextInputStyleShort`: Single-line text input (names, emails, titles).
* `wumpkit.TextInputStyleLong`: Multi-line text area (feedback, descriptions, bug reports).

## Opening a Modal

Wrap each `TextInputComponent` inside a `LabelComponent` (`NewLabelBuilder`) to give it its label and optional help description, then send `InteractionCallbackTypeModal`:

```go
package main

import (
	"context"

	"github.com/wumpkit/wumpkit"
)

func showFeedbackModal(ctx context.Context, client *wumpkit.Client, in wumpkit.Interaction) error {
	minSubject := 5
	minDetails := 10

	subjectInput := wumpkit.NewTextInputBuilder().
		SetCustomID("feedback_subject").
		SetStyle(wumpkit.TextInputStyleShort).
		SetPlaceholder("Brief summary of your feedback").
		SetMinLength(&minSubject).
		SetMaxLength(100).
		SetRequired(true).
		Build()

	detailsInput := wumpkit.NewTextInputBuilder().
		SetCustomID("feedback_details").
		SetStyle(wumpkit.TextInputStyleLong).
		SetPlaceholder("Explain what happened in detail...").
		SetMinLength(&minDetails).
		SetMaxLength(1000).
		SetRequired(true).
		Build()

	subjectField := wumpkit.NewLabelBuilder().
		SetLabel("Subject").
		SetComponent(subjectInput).
		Build()

	detailsField := wumpkit.NewLabelBuilder().
		SetLabel("Details").
		SetComponent(detailsInput).
		Build()

	_, err := client.CreateInteractionResponse(ctx, in.GetID(), in.GetToken(), wumpkit.CreateInteractionResponseOptions{
		Response: wumpkit.InteractionResponse{
			Type: wumpkit.InteractionCallbackTypeModal,
			Data: wumpkit.InteractionCallbackDataModal{
				CustomID:   "modal_feedback",
				Title:      "Submit Server Feedback",
				Components: []wumpkit.Component{subjectField, detailsField},
			},
		},
	})
	return err
}
```

## Available Modal Input Components

Every modal input can be wrapped inside a `LabelComponent` (`SetComponent`):

- **Text Input** (`NewTextInputBuilder`): single-line or multi-line free-form text.
- **Select Menus** (`NewStringSelectMenuBuilder`, `NewUserSelectMenuBuilder`, `NewRoleSelectMenuBuilder`, `NewMentionableSelectMenuBuilder`, `NewChannelSelectMenuBuilder`): dropdown selections.
- **File Upload** (`NewFileUploadBuilder`): upload up to 10 attachments (`SetMinValues`, `SetMaxValues`, `SetRequired`).
- **Radio Group** (`NewRadioGroupBuilder`): single-choice radio list (`AddOption`, `SetRequired`).
- **Checkbox Group** (`NewCheckboxGroupBuilder`): multi-select checkbox list (`AddOption`, `SetMinValues`, `SetMaxValues`, `SetRequired`).
- **Checkbox** (`NewCheckboxBuilder`): standalone boolean toggle (`SetDefault`).

Builders with option limits (`NewStringSelectMenuBuilder`, `NewRadioGroupBuilder`, `NewCheckboxGroupBuilder`) return `(component, error)` from `Build()` instead of panicking.

## Handling Modal Submissions

When the user submits the form, Discord sends a `*wumpkit.ModalSubmitInteraction`. Use the typed helpers on `modal.Data` to read fields by `custom_id` across both `LabelComponent` and legacy `ActionRowComponent` wrappers:

```go
client.OnInteractionCreate(func(ctx context.Context, event wumpkit.InteractionCreateEvent) {
	modal, ok := event.Interaction.(*wumpkit.ModalSubmitInteraction)
	if !ok || modal.Data.CustomID != "modal_feedback" {
		return
	}

	subject, _ := modal.Data.String("feedback_subject")
	details, _ := modal.Data.String("feedback_details")

	// Other input helpers:
	// choice, _ := modal.Data.String("priority_radio")
	// checks, _ := modal.Data.Values("topics_checkboxes")
	// agreed, _ := modal.Data.Bool("agree_checkbox")
	// files, _ := modal.Data.Attachments("crash_logs")

	_ = client.RespondMessage(ctx, modal, "Thank you! Your feedback has been received.", wumpkit.RespondMessageOptions{
		Ephemeral: true,
	})

	log.Printf("Received feedback: [%s] %s", subject, details)
})
```

You can also inspect a raw [`ComponentInteractionResponse`](../../core-concepts/interfaces-and-types/#components) directly using `modal.Data.Response(customID)` or `modal.Data.ResponseByID(id)`.
