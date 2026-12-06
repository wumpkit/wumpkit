package wumpkit

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComponent_BuildersAndBounds(t *testing.T) {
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

	assert.Panics(t, func() {
		rg := NewRadioGroupBuilder().SetCustomID("r")
		for range RadioGroupMaxOptions + 1 {
			rg.AddOption(RadioGroupOption{Value: "v", Label: "L"})
		}
	})

	assert.Panics(t, func() {
		cg := NewCheckboxGroupBuilder().SetCustomID("c")
		for range CheckboxGroupMaxOptions + 1 {
			cg.AddOption(CheckboxGroupOption{Value: "v", Label: "L"})
		}
	})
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
	unk, ok := msg.Components[0].(*UnknownComponent)
	require.True(t, ok)
	assert.Equal(t, ComponentType(999), unk.Type)
	assert.Equal(t, 7, unk.ID)
	assert.JSONEq(t, `{"type":999,"id":7,"custom":"x"}`, string(unk.Raw))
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
		NewUserSelectMenuBuilder().SetCustomID("u1").SetRequired(true).Build(),
		NewRoleSelectMenuBuilder().SetCustomID("r1").SetRequired(false).Build(),
		NewMentionableSelectMenuBuilder().SetCustomID("m1").SetRequired(true).Build(),
		NewChannelSelectMenuBuilder().
			SetCustomID("c1").
			AddChannelType(ChannelTypeGuildText).
			SetRequired(false).
			Build(),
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
		NewLabelBuilder().
			SetLabel("lbl").
			SetComponent(NewTextInputBuilder().SetCustomID("t2").SetStyle(TextInputStyleLong).Build()).
			Build(),
		NewLabelBuilder().
			SetLabel("upload").
			SetComponent(NewFileUploadBuilder().
				SetCustomID("files").
				SetMinValues(1).
				SetMaxValues(3).
				SetRequired(false).
				Build()).
			Build(),
		NewLabelBuilder().
			SetLabel("priority").
			SetComponent(NewRadioGroupBuilder().
				SetCustomID("prio").
				AddOption(RadioGroupOption{Value: "low", Label: "Low"}).
				AddOption(RadioGroupOption{Value: "high", Label: "High", Default: true}).
				SetRequired(true).
				Build()).
			Build(),
		NewLabelBuilder().
			SetLabel("topics").
			SetComponent(NewCheckboxGroupBuilder().
				SetCustomID("topics").
				AddOption(CheckboxGroupOption{Value: "bugs", Label: "Bugs"}).
				SetMinValues(0).
				SetMaxValues(2).
				SetRequired(false).
				Build()).
			Build(),
		NewLabelBuilder().
			SetLabel("agree").
			SetComponent(NewCheckboxBuilder().SetCustomID("agree").SetDefault(true).Build()).
			Build(),
		NewLabelBuilder().
			SetLabel("reviewer").
			SetComponent(NewUserSelectMenuBuilder().
				SetCustomID("reviewer").
				SetRequired(true).
				Build()).
			Build(),
	}

	for _, comp := range components {
		data, err := json.Marshal(comp)
		require.NoError(t, err)
		decoded, err := UnmarshalComponent(data)
		require.NoError(t, err)
		assert.Equal(t, comp.GetType(), decoded.GetType())
		if lbl, ok := decoded.(*LabelComponent); ok {
			assert.NotNil(t, lbl.Component)
			assert.Contains(t, string(data), `"component":`)
			assert.NotContains(t, string(data), `"components":`)
		}
	}
}

func TestComponentType_ContextHelpers(t *testing.T) {
	tests := []struct {
		typ     ComponentType
		message bool
		modal   bool
	}{
		{ComponentTypeActionRow, true, true},
		{ComponentTypeButton, true, false},
		{ComponentTypeStringSelect, true, true},
		{ComponentTypeTextInput, false, true},
		{ComponentTypeUserSelect, true, true},
		{ComponentTypeRoleSelect, true, true},
		{ComponentTypeMentionableSelect, true, true},
		{ComponentTypeChannelSelect, true, true},
		{ComponentTypeSection, true, false},
		{ComponentTypeTextDisplay, true, true},
		{ComponentTypeThumbnail, true, false},
		{ComponentTypeMediaGallery, true, false},
		{ComponentTypeFile, true, false},
		{ComponentTypeSeparator, true, false},
		{ComponentTypeContainer, true, false},
		{ComponentTypeLabel, false, true},
		{ComponentTypeFileUpload, false, true},
		{ComponentTypeRadioGroup, false, true},
		{ComponentTypeCheckboxGroup, false, true},
		{ComponentTypeCheckbox, false, true},
		{ComponentType(999), false, false},
	}

	for _, tc := range tests {
		assert.Equal(t, tc.message, tc.typ.IsMessageComponent(), "type=%d", tc.typ)
		assert.Equal(t, tc.modal, tc.typ.IsModalComponent(), "type=%d", tc.typ)
	}
}
