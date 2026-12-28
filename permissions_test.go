package wumpkit

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPermissions_Bitwise(t *testing.T) {
	var perms Permissions
	perms.Add(PermissionSendMessages, PermissionEmbedLinks)
	assert.True(t, perms.Has(PermissionSendMessages))
	assert.True(t, perms.Has(PermissionEmbedLinks))

	perms.Remove(PermissionEmbedLinks)
	assert.False(t, perms.Has(PermissionEmbedLinks))
	assert.True(t, perms.Has(PermissionSendMessages))
}

func TestPermissions_JSON(t *testing.T) {
	perms := PermissionSendMessages | PermissionEmbedLinks
	data, err := json.Marshal(perms)
	require.NoError(t, err)

	var unmarshaled Permissions
	err = json.Unmarshal(data, &unmarshaled)
	require.NoError(t, err)
	assert.Equal(t, perms, unmarshaled)

	// null resets existing value to 0
	require.NoError(t, json.Unmarshal([]byte("null"), &unmarshaled))
	assert.Equal(t, PermissionNone, unmarshaled)

	// reject non-double-quoted values including Go backtick raw strings
	assert.Error(t, json.Unmarshal([]byte("`8`"), &unmarshaled))
	assert.Error(t, json.Unmarshal([]byte("8"), &unmarshaled))
	assert.Error(t, unmarshaled.UnmarshalJSON(nil))
}

func TestPermissions_MissingAndBitFieldMissing(t *testing.T) {
	assert.Equal(t, uint8(0b0010), BitFieldMissing(uint8(0b0101), uint8(0b0011)))
	assert.Equal(t, uint8(0), BitFieldMissing(uint8(0b0111), uint8(0b0011)))
	assert.Equal(
		t,
		PermissionEmbedLinks,
		PermissionSendMessages.Missing(PermissionSendMessages|PermissionEmbedLinks),
	)
}

func TestPermissions_Names(t *testing.T) {
	perms := PermissionAddReactions | PermissionBanMembers
	names := perms.Names()

	assert.Len(t, names, 2)
	assert.Contains(t, names, PermissionNameAddReactions)
	assert.Contains(t, names, PermissionNameBanMembers)
}

func TestPermissions_Stringer(t *testing.T) {
	assert.Equal(t, "None", PermissionNone.String())
	assert.Equal(t, "Administrator", PermissionAdministrator.String())
	assert.Equal(t, "SendMessages", PermissionSendMessages.String())
	assert.Equal(
		t,
		"BanMembers, AddReactions",
		(PermissionBanMembers | PermissionAddReactions).String(),
	)
	assert.Equal(t, "ViewAuditLog", PermissionNameViewAuditLog.String())
	assert.Equal(t, "SetVoiceChannelStatus", PermissionNameSetVoiceChannelStatus.String())
	assert.True(t, PermissionAll.Has(PermissionSetVoiceChannelStatus))
	assert.Equal(
		t,
		PermissionNameSetVoiceChannelStatus,
		PermissionNames[PermissionSetVoiceChannelStatus],
	)
}
