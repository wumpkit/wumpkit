/************************************************************************************
 *
 * wumpkit, A Lightweight Go library for Discord API
 *
 * SPDX-License-Identifier: BSD-3-Clause
 *
 * Copyright 2025 Marouane Souiri
 *
 * Licensed under the BSD-3-Clause License.
 * See the LICENSE file for details.
 *
 ************************************************************************************/

package wumpkit

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSlashCommandBuilder(t *testing.T) {
	cmd := NewSlashCommandBuilder("ban", "Ban a user from the guild").
		SetDefaultMemberPermissions(PermissionBanMembers).
		SetNSFW(false).
		AddUserOption("target", "User to ban", true).
		AddStringOption(
			"reason", "Reason for the ban", false,
			NewStringChoice("Spam", "spam"),
			NewStringChoice("Harassment", "harassment"),
		).
		AddIntegerOption(
			"delete_messages_days", "Days of messages to delete", false,
			NewIntegerChoice("None", 0),
			NewIntegerChoice("1 Day", 1),
			NewIntegerChoice("7 Days", 7),
		).
		AddChannelOption("log_channel", "Channel to log the ban", false, ChannelTypeGuildText).
		AddRoleOption("role_filter", "Filter by role", false).
		AddMentionableOption("notify", "Entity to notify", false).
		AddBooleanOption("silent", "Whether to ban silently", false).
		AddAttachmentOption("proof", "Evidence screenshot or file", false).
		AddFloatOption(
			"score", "Confidence score", false,
			NewFloatChoice("High", 1.0),
			NewFloatChoice("Low", 0.5),
		).
		Build()

	require.NotNil(t, cmd)
	assert.Equal(t, "ban", cmd.Name)
	assert.Equal(t, "Ban a user from the guild", cmd.Description)
	assert.Equal(t, ApplicationCommandTypeChatInput, cmd.Type)
	assert.Equal(t, PermissionBanMembers, cmd.DefaultMemberPermissions)
	assert.Len(t, cmd.Options, 9)

	// verify JSON marshaling roundtrip
	data, err := json.Marshal(cmd)
	require.NoError(t, err)

	unmarshaled, err := UnmarshalApplicationCommand(data)
	require.NoError(t, err)
	chatCmd, ok := unmarshaled.(*ChatInputCommand)
	require.True(t, ok)
	assert.Equal(t, "ban", chatCmd.Name)
	assert.Len(t, chatCmd.Options, 9)
}

func TestContextMenuCommandBuilders(t *testing.T) {
	userCmd := NewUserCommandBuilder("User Info").
		SetDefaultMemberPermissions(PermissionModerateMembers).
		Build()

	require.NotNil(t, userCmd)
	assert.Equal(t, "User Info", userCmd.Name)
	assert.Equal(t, ApplicationCommandTypeUser, userCmd.Type)

	msgCmd := NewMessageCommandBuilder("Report Message").
		SetDefaultMemberPermissions(PermissionSendMessages).
		Build()

	require.NotNil(t, msgCmd)
	assert.Equal(t, "Report Message", msgCmd.Name)
	assert.Equal(t, ApplicationCommandTypeMessage, msgCmd.Type)
}

func TestUnmarshalApplicationCommandAndOption_NilOnError(t *testing.T) {
	cmdTypes := []ApplicationCommandType{
		ApplicationCommandTypeChatInput,
		ApplicationCommandTypeUser,
		ApplicationCommandTypeMessage,
		ApplicationCommandTypePrimaryEntryPoint,
		ApplicationCommandType(999),
	}
	for _, typ := range cmdTypes {
		payload := fmt.Appendf(nil, `{"type":%d,"id":123}`, typ)
		cmd, err := UnmarshalApplicationCommand(payload)
		assert.Error(t, err, "cmd type=%d", typ)
		assert.Nil(t, cmd, "cmd type=%d", typ)
	}

	optTypes := []ApplicationCommandOptionType{
		ApplicationCommandOptionTypeSubCommand,
		ApplicationCommandOptionTypeSubCommandGroup,
		ApplicationCommandOptionTypeString,
		ApplicationCommandOptionTypeInteger,
		ApplicationCommandOptionTypeBool,
		ApplicationCommandOptionTypeUser,
		ApplicationCommandOptionTypeChannel,
		ApplicationCommandOptionTypeRole,
		ApplicationCommandOptionTypeMentionable,
		ApplicationCommandOptionTypeFloat,
		ApplicationCommandOptionTypeAttachment,
		ApplicationCommandOptionType(999),
	}
	for _, typ := range optTypes {
		payload := fmt.Appendf(nil, `{"type":%d,"name":123}`, typ)
		opt, err := UnmarshalApplicationCommandOption(payload)
		assert.Error(t, err, "opt type=%d", typ)
		assert.Nil(t, opt, "opt type=%d", typ)
	}
}

func TestApplicationCommand_SubCommandGroupAndOmitEmpty(t *testing.T) {
	raw := `{
		"type": 1,
		"name": "admin",
		"description": "Admin commands",
		"options": [
			{
				"type": 2,
				"name": "users",
				"description": "User management",
				"options": [
					{
						"type": 1,
						"name": "ban",
						"description": "Ban a user",
						"options": [
							{"type": 6, "name": "target", "description": "User to ban", "required": true}
						]
					}
				]
			}
		]
	}`

	cmd, err := UnmarshalApplicationCommand([]byte(raw))
	require.NoError(t, err)
	chatCmd, ok := cmd.(*ChatInputCommand)
	require.True(t, ok)
	require.Len(t, chatCmd.Options, 1)

	grp, ok := chatCmd.Options[0].(*ApplicationCommandOptionSubCommandGroup)
	require.True(
		t,
		ok,
		"SubCommandGroup must unmarshal into *ApplicationCommandOptionSubCommandGroup",
	)
	assert.Equal(t, "users", grp.Name)
	require.Len(t, grp.Options, 1)
	assert.Equal(t, "ban", grp.Options[0].Name)
	require.Len(t, grp.Options[0].Options, 1)
	targetOpt, ok := grp.Options[0].Options[0].(*ApplicationCommandOptionUser)
	require.True(t, ok)
	assert.Equal(t, "target", targetOpt.Name)

	// Reusing ChatInputCommand clears stale Options when omitted.
	require.NoError(
		t,
		json.Unmarshal([]byte(`{"type":1,"name":"ping","description":"Ping"}`), chatCmd),
	)
	assert.Nil(t, chatCmd.Options)

	// Zero DefaultMemberPermissions and zero IDs must be omitted from JSON.
	data, err := json.Marshal(chatCmd)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "default_member_permissions")
	assert.NotContains(t, string(data), `"id":`)
	assert.NotContains(t, string(data), `"application_id":`)
	assert.NotContains(t, string(data), `"guild_id":`)
	assert.NotContains(t, string(data), `"version":`)
}
