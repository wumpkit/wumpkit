package wumpkit

import (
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
}
