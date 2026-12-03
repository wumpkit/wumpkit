package wumpkit

import (
	"encoding/json"
	"testing"
)

func BenchmarkComponent_UnmarshalMessageComponents(b *testing.B) {
	payload := []byte(`{
		"id": "100",
		"channel_id": "200",
		"content": "hello",
		"components": [
			{
				"type": 1,
				"components": [
					{"type": 2, "style": 1, "label": "Confirm", "custom_id": "confirm"},
					{"type": 2, "style": 4, "label": "Cancel", "custom_id": "cancel"}
				]
			},
			{
				"type": 17,
				"components": [
					{"type": 10, "content": "Section text"}
				]
			}
		]
	}`)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		var msg Message
		if err := json.Unmarshal(payload, &msg); err != nil {
			b.Fatal(err)
		}
	}
}
