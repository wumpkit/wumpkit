package wumpkit

import (
	"bytes"
	"compress/zlib"
	"log/slog"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func BenchmarkShard_DecompressZlibStream(b *testing.B) {
	s := newShard(
		0, 1, "bench_token", GatewayIntentGuilds,
		slog.New(slog.DiscardHandler), nil, nil,
		GatewayCompressionZlibStream, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)
	defer func() { _ = s.Shutdown() }()

	payload := []byte(
		`{"op":0,"s":42,"t":"MESSAGE_CREATE","d":{"id":"123456789012345678","channel_id":"223456789012345678","guild_id":"323456789012345678","content":"benchmarking persistent discord zlib-stream gateway payload throughput","author":{"id":"423456789012345678","username":"benchbot","discriminator":"0"}}}`,
	)

	var wire bytes.Buffer
	zw := zlib.NewWriter(&wire)
	frames := make([][]byte, b.N)
	for i := range b.N {
		wire.Reset()
		_, _ = zw.Write(payload)
		_ = zw.Flush()
		frames[i] = append([]byte(nil), wire.Bytes()...)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		out, err := s.decompressZlib(frames[i])
		if err != nil || len(out) == 0 {
			b.Fatalf("decompressZlib failed: len=%d err=%v", len(out), err)
		}
	}
}

func BenchmarkShard_DecompressZstdStream(b *testing.B) {
	s := newShard(
		0, 1, "bench_token", GatewayIntentGuilds,
		slog.New(slog.DiscardHandler), nil, nil,
		GatewayCompressionZstdStream, IdentifyProperties{},
		"wss://gateway.discord.gg", nil,
	)
	defer func() { _ = s.Shutdown() }()

	payload := []byte(
		`{"op":0,"s":42,"t":"MESSAGE_CREATE","d":{"id":"123456789012345678","channel_id":"223456789012345678","guild_id":"323456789012345678","content":"benchmarking persistent discord zstd-stream gateway payload throughput","author":{"id":"423456789012345678","username":"benchbot","discriminator":"0"}}}`,
	)

	var wire bytes.Buffer
	enc, err := zstd.NewWriter(&wire)
	if err != nil {
		b.Fatal(err)
	}
	frames := make([][]byte, b.N)
	for i := range b.N {
		wire.Reset()
		_, _ = enc.Write(payload)
		_ = enc.Flush()
		frames[i] = append([]byte(nil), wire.Bytes()...)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		out, err := s.decompressZstd(frames[i])
		if err != nil || len(out) == 0 {
			b.Fatalf("decompressZstd failed: len=%d err=%v", len(out), err)
		}
	}
}

func BenchmarkShard_BuildGatewayURL(b *testing.B) {
	s := &Shard{compression: GatewayCompressionZlibStream}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = s.buildGatewayURL("wss://gateway.discord.gg")
	}
}
