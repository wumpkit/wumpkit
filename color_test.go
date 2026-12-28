package wumpkit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestColor_Parsing(t *testing.T) {
	c, err := ParseColor("#1ABC9C")
	require.NoError(t, err)
	assert.Equal(t, "#1ABC9C", c.String())

	c2, err := ParseColor("FF0000")
	require.NoError(t, err)
	assert.Equal(t, "#FF0000", c2.String())

	assert.Equal(t, Color(0x5865F2), ColorBlurple)

	black, err := ParseColor("#000000")
	require.NoError(t, err)
	assert.Equal(t, Color(0x000000), black)

	white, err := ParseColor("ffffff")
	require.NoError(t, err)
	assert.Equal(t, Color(0xFFFFFF), white)

	invalid := []string{
		"",
		"#",
		"123",
		"#123",
		"1234567",
		"-12345",
		"+12345",
		"#GGGGGG",
		"##123456",
		"0x1234",
	}
	for _, input := range invalid {
		_, err := ParseColor(input)
		assert.Error(t, err, "expected error for %q", input)
	}
}
