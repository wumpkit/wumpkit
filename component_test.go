package wumpkit

import (
	"encoding/json"
	"fmt"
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

	row, err := NewActionRowBuilder().
		SetComponent(btn).
		Build()
	require.NoError(t, err)

	require.Len(t, row.Components, 1)
	assert.Equal(t, ComponentTypeActionRow, row.Type)

	rg := NewRadioGroupBuilder().SetCustomID("r")
	for range RadioGroupMaxOptions + 1 {
		rg.AddOption(RadioGroupOption{Value: "v", Label: "L"})
	}
	_, err = rg.Build()
	require.Error(t, err)

	cg := NewCheckboxGroupBuilder().SetCustomID("c")
	for range CheckboxGroupMaxOptions + 1 {
		cg.AddOption(CheckboxGroupOption{Value: "v", Label: "L"})
	}
	_, err = cg.Build()
	require.Error(t, err)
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
	prioGroup, err := NewRadioGroupBuilder().
		SetCustomID("prio").
		AddOption(RadioGroupOption{Value: "low", Label: "Low"}).
		AddOption(RadioGroupOption{Value: "high", Label: "High", Default: true}).
		SetRequired(true).
		Build()
	require.NoError(t, err)

	topicsGroup, err := NewCheckboxGroupBuilder().
		SetCustomID("topics").
		AddOption(CheckboxGroupOption{Value: "bugs", Label: "Bugs"}).
		SetMinValues(0).
		SetMaxValues(2).
		SetRequired(false).
		Build()
	require.NoError(t, err)

	actionRow, err := NewActionRowBuilder().SetComponent(
		NewButtonBuilder().SetCustomID("b1").
			SetLabel("Go").
			SetStyle(ButtonStylePrimary).
			Build(),
	).Build()
	require.NoError(t, err)

	strSelect, err := NewStringSelectMenuBuilder().SetCustomID("s1").
		AddOption(SelectOptionStructure{Label: "A", Value: "a"}).
		Build()
	require.NoError(t, err)

	components := []Component{
		actionRow,
		strSelect,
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
			SetComponent(prioGroup).
			Build(),
		NewLabelBuilder().
			SetLabel("topics").
			SetComponent(topicsGroup).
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

	expectedTypes := []ComponentType{
		ComponentTypeActionRow,
		ComponentTypeStringSelect,
		ComponentTypeTextInput,
		ComponentTypeUserSelect,
		ComponentTypeRoleSelect,
		ComponentTypeMentionableSelect,
		ComponentTypeChannelSelect,
		ComponentTypeTextDisplay,
		ComponentTypeSeparator,
		ComponentTypeMediaGallery,
		ComponentTypeFile,
		ComponentTypeSection,
		ComponentTypeContainer,
		ComponentTypeLabel,
		ComponentTypeLabel,
		ComponentTypeLabel,
		ComponentTypeLabel,
		ComponentTypeLabel,
		ComponentTypeLabel,
	}
	require.Len(t, components, len(expectedTypes))

	for i, comp := range components {
		data, err := json.Marshal(comp)
		require.NoError(t, err)
		decoded, err := UnmarshalComponent(data)
		require.NoError(t, err)
		assert.Equal(t, expectedTypes[i], decoded.GetType())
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

func TestUnmarshalComponent_NilOnError(t *testing.T) {
	types := []ComponentType{
		ComponentTypeActionRow,
		ComponentTypeButton,
		ComponentTypeStringSelect,
		ComponentTypeTextInput,
		ComponentTypeUserSelect,
		ComponentTypeRoleSelect,
		ComponentTypeMentionableSelect,
		ComponentTypeChannelSelect,
		ComponentTypeSection,
		ComponentTypeTextDisplay,
		ComponentTypeThumbnail,
		ComponentTypeMediaGallery,
		ComponentTypeFile,
		ComponentTypeSeparator,
		ComponentTypeContainer,
		ComponentTypeLabel,
		ComponentTypeFileUpload,
		ComponentTypeRadioGroup,
		ComponentTypeCheckboxGroup,
		ComponentTypeCheckbox,
		ComponentType(999),
	}

	for _, typ := range types {
		payload := fmt.Appendf(nil, `{"type":%d,"id":"bad"}`, typ)
		comp, err := UnmarshalComponent(payload)
		assert.Error(t, err, "type=%d", typ)
		assert.Nil(t, comp, "type=%d", typ)
	}
}

func TestSectionComponent_AccessoryEdgeCasesAndNoMutation(t *testing.T) {
	// Omitted accessory should succeed with nil Accessory.
	var sec SectionComponent
	require.NoError(
		t,
		json.Unmarshal(
			[]byte(`{"type":9,"components":[{"type":10,"content":"hi"}]}`),
			&sec,
		),
	)
	assert.Len(t, sec.Components, 1)
	assert.Nil(t, sec.Accessory)

	// Null accessory clears stale Accessory and omitted components clears stale Components.
	sec.Accessory = &ButtonComponent{Style: ButtonStylePrimary}
	require.NoError(t, json.Unmarshal([]byte(`{"type":9,"accessory":null}`), &sec))
	assert.Nil(t, sec.Accessory)
	assert.Nil(t, sec.Components)

	// Non-SectionAccessoryComponent returns an error.
	err := json.Unmarshal(
		[]byte(
			`{"type":9,"components":[{"type":10,"content":"hi"}],"accessory":{"type":10,"content":"bad"}}`,
		),
		&sec,
	)
	require.Error(t, err)

	// MarshalJSON must not mutate c.Type on the receiver.
	btn := &ButtonComponent{Style: ButtonStylePrimary}
	btn.CustomID = "ok"
	data, err := json.Marshal(btn)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"type":2`)
	assert.Equal(t, ComponentType(0), btn.Type)

	// UnfurledMediaItem omits empty proxy_url.
	mediaBytes, err := json.Marshal(UnfurledMediaItem{URL: "https://example.com/a.png"})
	require.NoError(t, err)
	assert.NotContains(t, string(mediaBytes), "proxy_url")
}
