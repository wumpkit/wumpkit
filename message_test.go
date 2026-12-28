package wumpkit

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMessage_EmbedBuilder(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	builder := NewEmbedBuilder().
		SetTitle("Test Embed").
		SetDescription("This is a test description").
		SetColor(ColorBlurple).
		SetTimestamp(now)

	embed, err := builder.Build()
	require.NoError(t, err)
	assert.Equal(t, "Test Embed", embed.Title)
	assert.Equal(t, "This is a test description", embed.Description)
	assert.Equal(t, ColorBlurple, embed.Color)
	assert.Equal(t, &now, embed.Timestamp)

	// 256 multi-byte runes (1024 bytes) should fit within the 256-char title limit.
	multiByteTitle := strings.Repeat("🔥", EmbedTitleMaxLength)
	_, err = builder.SetTitle(multiByteTitle).Build()
	assert.NoError(t, err)

	// Exceeding the limit returns an error on Build(); Reset clears it.
	_, err = builder.SetTitle(strings.Repeat("a", EmbedTitleMaxLength+1)).Build()
	require.Error(t, err)
	builder.Reset()
	_, err = builder.SetTitle("ok").Build()
	assert.NoError(t, err)

	// RemoveField(-1) and out-of-range indices must not panic.
	builder.Reset()
	builder.AddField("a", "b", false)
	assert.NotPanics(t, func() {
		builder.RemoveField(-1).RemoveField(5)
	})
	e, err := builder.Build()
	require.NoError(t, err)
	assert.Len(t, e.Fields, 1)

	// Combined character count exceeding EmbedTotalCharacterLimit (6000) must fail Build().
	builder.Reset()
	builder.SetDescription(strings.Repeat("d", 4000)).
		SetFooter(strings.Repeat("f", 2000), "").
		SetTitle("x")
	_, err = builder.Build()
	require.Error(t, err)
}

func TestMessage_MentionRolesAndNonceNull(t *testing.T) {
	var msg Message
	raw := `{"id":"1","channel_id":"2","mention_roles":["100","200"],"nonce":"abc"}`
	require.NoError(t, json.Unmarshal([]byte(raw), &msg))
	assert.Equal(t, []Snowflake{100, 200}, msg.MentionRoles)
	assert.Equal(t, Nonce("abc"), msg.Nonce)

	// Reusing Message clears Nonce when JSON value is null.
	require.NoError(t, json.Unmarshal([]byte(`{"id":"1","channel_id":"2","nonce":null}`), &msg))
	assert.Equal(t, Nonce(""), msg.Nonce)
}
