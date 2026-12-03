package wumpkit

import (
	"encoding/json"
	"testing"
)

func BenchmarkChannel_UnmarshalChannel(b *testing.B) {
	payload := []byte(
		`{"id":"123456789","type":0,"guild_id":"987654321","name":"general","position":1,"topic":"welcome","nsfw":false,"rate_limit_per_user":15,"permission_overwrites":[{"id":"987654321","type":0,"allow":"0","deny":"2048"}]}`,
	)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		ch, err := UnmarshalChannel(payload)
		if err != nil || ch == nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkChannel_MarshalTextChannel(b *testing.B) {
	var tc TextChannel
	if err := json.Unmarshal(
		[]byte(`{"id":"123","type":0,"guild_id":"456","name":"general","rate_limit_per_user":30}`),
		&tc,
	); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := json.Marshal(&tc); err != nil {
			b.Fatal(err)
		}
	}
}
