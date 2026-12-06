package wumpkit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModalSubmitInteraction_Unmarshal(t *testing.T) {
	// sample discord modal submit payload
	payload := []byte(`{
		"id": "1103049420930568322",
		"application_id": "88755900418551454",
		"type": 5,
		"token": "test_token",
		"version": 1,
		"data": {
			"custom_id": "feedback_modal",
			"components": [
				{
					"type": 1,
					"components": [
						{
							"type": 4,
							"custom_id": "feedback_input",
							"value": "wumpkit is fast!"
						}
					]
				}
			]
		}
	}`)

	interaction, err := UnmarshalInteraction(payload)
	require.NoError(t, err)
	require.NotNil(t, interaction)

	modal, ok := interaction.(*ModalSubmitInteraction)
	require.True(t, ok)
	assert.Equal(t, "feedback_modal", modal.Data.CustomID)
	require.Len(t, modal.Data.Components, 1)

	row := modal.Data.Components[0]
	assert.Equal(t, ComponentTypeActionRow, row.Type)
	require.Len(t, row.Components, 1)

	input := row.Components[0]
	assert.Equal(t, ComponentTypeTextInput, input.Type)
	assert.Equal(t, "feedback_input", input.CustomID)
	inputVal, ok := input.String()
	require.True(t, ok)
	assert.Equal(t, "wumpkit is fast!", inputVal)

	val, ok := modal.Data.String("feedback_input")
	require.True(t, ok)
	assert.Equal(t, "wumpkit is fast!", val)
}

func TestModalSubmitInteraction_LabelAndModalInputs(t *testing.T) {
	payload := []byte(`{
		"id": "1103049420930568323",
		"application_id": "88755900418551454",
		"type": 5,
		"token": "test_token",
		"version": 1,
		"data": {
			"custom_id": "report_modal",
			"resolved": {
				"users": {
					"42": {"id": "42", "username": "mod_user"}
				},
				"attachments": {
					"555": {"id": "555", "filename": "crash.log", "size": 128}
				}
			},
			"components": [
				{
					"type": 18,
					"id": 1,
					"component": {
						"type": 4,
						"id": 2,
						"custom_id": "summary",
						"value": "Null pointer on startup"
					}
				},
				{
					"type": 18,
					"id": 3,
					"component": {
						"type": 19,
						"id": 4,
						"custom_id": "logs",
						"values": ["555"]
					}
				},
				{
					"type": 18,
					"id": 5,
					"component": {
						"type": 21,
						"id": 6,
						"custom_id": "severity",
						"value": "high"
					}
				},
				{
					"type": 18,
					"id": 7,
					"component": {
						"type": 22,
						"id": 8,
						"custom_id": "areas",
						"values": ["gateway", "cache"]
					}
				},
				{
					"type": 18,
					"id": 9,
					"component": {
						"type": 23,
						"id": 10,
						"custom_id": "confirm",
						"value": true
					}
				},
				{
					"type": 18,
					"id": 11,
					"component": {
						"type": 5,
						"id": 12,
						"custom_id": "assignee",
						"values": ["42"]
					}
				}
			]
		}
	}`)

	interaction, err := UnmarshalInteraction(payload)
	require.NoError(t, err)

	modal, ok := interaction.(*ModalSubmitInteraction)
	require.True(t, ok)

	summary, ok := modal.Data.String("summary")
	require.True(t, ok)
	assert.Equal(t, "Null pointer on startup", summary)
	assert.Equal(t, ComponentTypeTextInput, modal.Data.Response("summary").Type)
	assert.Equal(t, modal.Data.Response("summary"), modal.Data.ResponseByID(2))

	severity, ok := modal.Data.String("severity")
	require.True(t, ok)
	assert.Equal(t, "high", severity)
	assert.Equal(t, ComponentTypeRadioGroup, modal.Data.Response("severity").Type)

	areas, ok := modal.Data.Values("areas")
	require.True(t, ok)
	assert.Equal(t, []string{"gateway", "cache"}, areas)
	assert.Equal(t, ComponentTypeCheckboxGroup, modal.Data.Response("areas").Type)

	confirmed, ok := modal.Data.Bool("confirm")
	require.True(t, ok)
	assert.True(t, confirmed)
	assert.Equal(t, ComponentTypeCheckbox, modal.Data.Response("confirm").Type)

	atts, ok := modal.Data.Attachments("logs")
	require.True(t, ok)
	require.Len(t, atts, 1)
	assert.Equal(t, Snowflake(555), atts[0].ID)
	assert.Equal(t, "crash.log", atts[0].Filename)
	assert.Equal(t, ComponentTypeFileUpload, modal.Data.Response("logs").Type)

	users, ok := modal.Data.Users("assignee")
	require.True(t, ok)
	require.Len(t, users, 1)
	assert.Equal(t, Snowflake(42), users[0].ID)
	assert.Equal(t, "mod_user", users[0].Username)
	assert.Equal(t, ComponentTypeUserSelect, modal.Data.Response("assignee").Type)

	// type-safety and missing/null edge cases
	assert.Nil(t, modal.Data.Response(""))
	assert.Nil(t, modal.Data.Response("nonexistent"))
	assert.Nil(t, modal.Data.ResponseByID(9999))

	_, ok = modal.Data.String("areas")
	assert.False(t, ok)
	_, ok = modal.Data.Bool("summary")
	assert.False(t, ok)
	_, ok = modal.Data.Attachments("areas")
	assert.False(t, ok)
	_, ok = modal.Data.Roles("assignee")
	assert.False(t, ok)
	_, ok = modal.Data.Channels("assignee")
	assert.False(t, ok)

	nullRadioPayload := []byte(`{
		"id": "1",
		"application_id": "2",
		"type": 5,
		"token": "t",
		"version": 1,
		"data": {
			"custom_id": "opt_modal",
			"components": [
				{
					"type": 18,
					"id": 1,
					"component": {"type": 21, "id": 2, "custom_id": "choice", "value": null}
				}
			]
		}
	}`)
	nullIn, err := UnmarshalInteraction(nullRadioPayload)
	require.NoError(t, err)
	nullModal, ok := nullIn.(*ModalSubmitInteraction)
	require.True(t, ok)
	_, ok = nullModal.Data.String("choice")
	assert.False(t, ok, "null radio selection should return ok=false")
}

func TestInteractions_ContextMenuComponentAndAutocompleteHelpers(t *testing.T) {
	t.Run("user context menu", func(t *testing.T) {
		payload := []byte(`{
			"id": "1",
			"application_id": "2",
			"type": 2,
			"guild_id": "100",
			"token": "tok",
			"version": 1,
			"data": {
				"id": "10",
				"name": "User Info",
				"type": 2,
				"target_id": "77",
				"resolved": {
					"users": {"77": {"id": "77", "username": "alice"}},
					"members": {"77": {"nick": "Ally"}}
				}
			}
		}`)

		in, err := UnmarshalInteraction(payload)
		require.NoError(t, err)
		uCmd, ok := in.(*UserContextMenuCommandInteraction)
		require.True(t, ok)

		user, ok := uCmd.Data.TargetUser()
		require.True(t, ok)
		assert.Equal(t, "alice", user.Username)

		member, ok := uCmd.Data.TargetMember()
		require.True(t, ok)
		assert.Equal(t, "Ally", member.Nickname)
		assert.Equal(t, Snowflake(77), member.ID)
		assert.Equal(t, Snowflake(100), member.GuildID)
	})

	t.Run("message context menu", func(t *testing.T) {
		payload := []byte(`{
			"id": "1",
			"application_id": "2",
			"type": 2,
			"guild_id": "100",
			"token": "tok",
			"version": 1,
			"data": {
				"id": "11",
				"name": "Bookmark",
				"type": 3,
				"target_id": "500",
				"resolved": {
					"messages": {
						"500": {
							"id": "500",
							"channel_id": "300",
							"content": "hello",
							"author": {"id": "88", "username": "bob"}
						}
					},
					"members": {"88": {"nick": "Bobby"}}
				}
			}
		}`)

		in, err := UnmarshalInteraction(payload)
		require.NoError(t, err)
		mCmd, ok := in.(*MessageContextMenuCommandInteraction)
		require.True(t, ok)

		msg, ok := mCmd.Data.TargetMessage()
		require.True(t, ok)
		assert.Equal(t, "hello", msg.Content)

		author, ok := mCmd.Data.TargetAuthor()
		require.True(t, ok)
		assert.Equal(t, "bob", author.Username)

		member, ok := mCmd.Data.TargetMember()
		require.True(t, ok)
		assert.Equal(t, "Bobby", member.Nickname)
	})

	t.Run("message component mentionable select", func(t *testing.T) {
		payload := []byte(`{
			"id": "1",
			"application_id": "2",
			"type": 3,
			"guild_id": "100",
			"token": "tok",
			"version": 1,
			"message": {"id": "999", "channel_id": "300"},
			"data": {
				"custom_id": "pick_targets",
				"component_type": 7,
				"values": ["42", "70"],
				"resolved": {
					"users": {"42": {"id": "42", "username": "alice"}},
					"members": {"42": {"nick": "Ally"}},
					"roles": {"70": {"id": "70", "name": "Moderators"}}
				}
			}
		}`)

		in, err := UnmarshalInteraction(payload)
		require.NoError(t, err)
		comp, ok := in.(*ComponentInteraction)
		require.True(t, ok)

		firstVal, ok := comp.Data.Value()
		require.True(t, ok)
		assert.Equal(t, "42", firstVal)

		users, ok := comp.Data.Users()
		require.True(t, ok)
		require.Len(t, users, 1)
		assert.Equal(t, "alice", users[0].Username)

		members, ok := comp.Data.Members()
		require.True(t, ok)
		require.Len(t, members, 1)
		assert.Equal(t, "Ally", members[0].Nickname)

		roles, ok := comp.Data.Roles()
		require.True(t, ok)
		require.Len(t, roles, 1)
		assert.Equal(t, "Moderators", roles[0].Name)

		_, ok = comp.Data.Channels()
		assert.False(t, ok)

		// verify ChannelSelect resolution and Button empty guards
		chPayload := []byte(`{
			"id": "1",
			"application_id": "2",
			"type": 3,
			"token": "tok",
			"version": 1,
			"message": {"id": "999", "channel_id": "300"},
			"data": {
				"custom_id": "pick_ch",
				"component_type": 8,
				"values": ["301"],
				"resolved": {
					"channels": {"301": {"id": "301", "type": 0, "name": "general"}}
				}
			}
		}`)
		chIn, err := UnmarshalInteraction(chPayload)
		require.NoError(t, err)
		chComp := chIn.(*ComponentInteraction)
		channels, ok := chComp.Data.Channels()
		require.True(t, ok)
		require.Len(t, channels, 1)
		assert.Equal(t, "general", channels[0].Name)

		btnIn, err := UnmarshalInteraction([]byte(`{
			"id": "1", "application_id": "2", "type": 3, "token": "tok", "version": 1,
			"message": {"id": "999", "channel_id": "300"},
			"data": {"custom_id": "btn_ok", "component_type": 2}
		}`))
		require.NoError(t, err)
		btnComp := btnIn.(*ComponentInteraction)
		_, ok = btnComp.Data.Value()
		assert.False(t, ok)
		_, ok = btnComp.Data.Users()
		assert.False(t, ok)
	})

	t.Run("autocomplete focused and sibling options", func(t *testing.T) {
		payload := []byte(`{
			"id": "1",
			"application_id": "2",
			"type": 4,
			"token": "tok",
			"version": 1,
			"data": {
				"id": "12",
				"name": "search",
				"type": 1,
				"options": [
					{
						"name": "docs",
						"type": 1,
						"options": [
							{"name": "category", "type": 3, "value": "gateway"},
							{"name": "query", "type": 3, "value": "resum", "focused": true}
						]
					}
				]
			}
		}`)

		in, err := UnmarshalInteraction(payload)
		require.NoError(t, err)
		ac, ok := in.(*AutoCompleteInteraction)
		require.True(t, ok)

		sub, ok := ac.Data.Subcommand()
		require.True(t, ok)
		assert.Equal(t, "docs", sub)

		cat, ok := ac.Data.String("category")
		require.True(t, ok)
		assert.Equal(t, "gateway", cat)

		focused := ac.Data.Focused()
		require.NotNil(t, focused)
		assert.Equal(t, "query", focused.Name)
		assert.Equal(t, "resum", focused.String())
	})
}
