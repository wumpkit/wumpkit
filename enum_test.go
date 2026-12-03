package wumpkit

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnum_IsMethods(t *testing.T) {
	cmdType := ApplicationCommandTypeChatInput
	assert.True(t, cmdType.Is(ApplicationCommandTypeChatInput))
	assert.False(t, cmdType.Is(ApplicationCommandTypeUser))

	locale := LocaleEnglishUS
	assert.True(t, locale.Is(LocaleEnglishUS))
	assert.False(t, locale.Is(LocaleFrench))

	status := UserStatusOnline
	assert.True(t, status.Is(UserStatusOnline))
	assert.False(t, status.Is(UserStatusDoNotDisturb))

	event := GatewayEventMessageCreate
	assert.True(t, event.Is(GatewayEventMessageCreate))
	assert.False(t, event.Is(GatewayEventMessageDelete))

	comp := GatewayCompressionZlibStream
	assert.True(t, comp.Is(GatewayCompressionZlibStream))
	assert.False(t, comp.Is(GatewayCompressionNone))

	field := ChannelInfoFieldStatus
	assert.True(t, field.Is(ChannelInfoFieldStatus))
	assert.False(t, field.Is(ChannelInfoFieldVoiceStartTime))

	changeKey := AuditLogChangeKeyName
	assert.True(t, changeKey.Is(AuditLogChangeKeyName))
	assert.False(t, changeKey.Is(AuditLogChangeKeyBitrate))
	assert.Equal(t, "name", changeKey.String())

	var change AuditLogChange
	err := json.Unmarshal([]byte(`{"key":"bitrate","old_value":64000,"new_value":96000}`), &change)
	require.NoError(t, err)
	assert.True(t, change.Key.Is(AuditLogChangeKeyBitrate))
	assert.Equal(t, float64(64000), change.OldValue)
	assert.Equal(t, float64(96000), change.NewValue)
}
