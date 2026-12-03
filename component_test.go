package wumpkit

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComponent_Builders(t *testing.T) {
	btn := NewButtonBuilder().
		SetCustomID("test_btn").
		SetLabel("Click me").
		SetStyle(ButtonStylePrimary).
		Build()

	row := NewActionRowBuilder().
		SetComponent(btn).
		Build()

	require.Len(t, row.Components, 1)
	assert.Equal(t, ComponentTypeActionRow, row.Type)
}

func TestComponent_UnknownFallback(t *testing.T) {
	var msg Message
	require.NoError(
		t,
		json.Unmarshal(
			[]byte(`{"id":"1","channel_id":"2","components":[{"type":999,"id":7,"custom":"x"}]}`),
			&msg,
		),
	)
	require.Len(t, msg.Components, 1)
	assert.IsType(t, &UnknownComponent{}, msg.Components[0])
}

func TestComponent_AllTypesRoundtrip(t *testing.T) {
	components := []Component{
		NewActionRowBuilder().SetComponent(
			NewButtonBuilder().SetCustomID("b1").
				SetLabel("Go").
				SetStyle(ButtonStylePrimary).
				Build(),
		).
			Build(),
		NewStringSelectMenuBuilder().SetCustomID("s1").
			AddOption(SelectOptionStructure{Label: "A", Value: "a"}).
			Build(),
		NewTextInputBuilder().SetCustomID("t1").SetStyle(TextInputStyleShort).Build(),
		&TextDisplayComponent{Content: "hello"},
		&SeparatorComponent{Divider: true},
		&MediaGalleryComponent{
			Items: []MediaGalleryItem{{Media: UnfurledMediaItem{URL: "https://example.com/a.png"}}},
		},
		&FileComponent{File: UnfurledMediaItem{URL: "attachment://a.txt"}},
		&SectionComponent{
			Components: []SectionSubComponent{&TextDisplayComponent{Content: "sec"}},
			Accessory: &ThumbnailComponent{
				Media: UnfurledMediaItem{URL: "https://example.com/t.png"},
			},
		},
		&ContainerComponent{
			Components: []ContainerSubComponent{&TextDisplayComponent{Content: "inside"}},
		},
		&LabelComponent{
			Label: "lbl",
			Components: []LabelSubComponent{
				NewTextInputBuilder().SetCustomID("t2").SetStyle(TextInputStyleLong).Build(),
			},
		},
	}

	for _, comp := range components {
		data, err := json.Marshal(comp)
		require.NoError(t, err)
		decoded, err := UnmarshalComponent(data)
		require.NoError(t, err)
		assert.Equal(t, comp.GetType(), decoded.GetType())
	}
}
