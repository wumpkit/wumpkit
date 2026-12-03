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
		AddComponent(subjectInput).
		Build()

	detailsField := wumpkit.NewLabelBuilder().
		SetLabel("Details").
		AddComponent(detailsInput).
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

## Handling Modal Submissions

When the user submits the form, Discord sends a `*wumpkit.ModalSubmitInteraction`. Walk `modal.Data.Components` using a type switch (handling both `*wumpkit.LabelComponent` and `*wumpkit.ActionRowComponent`) to extract each submitted value:

```go
client.OnInteractionCreate(func(ctx context.Context, event wumpkit.InteractionCreateEvent) {
	modal, ok := event.Interaction.(*wumpkit.ModalSubmitInteraction)
	if !ok || modal.Data.CustomID != "modal_feedback" {
		return
	}

	var subject, details string

	for _, top := range modal.Data.Components {
		var children []wumpkit.Component
		switch c := top.(type) {
		case *wumpkit.LabelComponent:
			for _, sub := range c.Components {
				children = append(children, sub)
			}
		case *wumpkit.ActionRowComponent:
			for _, sub := range c.Components {
				children = append(children, sub)
			}
		}

		for _, child := range children {
			if input, ok := child.(*wumpkit.TextInputComponent); ok {
				switch input.CustomID {
				case "feedback_subject":
					subject = input.Value
				case "feedback_details":
					details = input.Value
				}
			}
		}
	}

	_ = client.RespondMessage(ctx, modal, "Thank you! Your feedback has been received.", wumpkit.RespondMessageOptions{
		Ephemeral: true,
	})

	log.Printf("Received feedback: [%s] %s", subject, details)
})
```
