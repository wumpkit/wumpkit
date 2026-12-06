module redis_cache

go 1.27

require (
	github.com/redis/go-redis/v9 v9.23.0
	github.com/wumpkit/wumpkit v0.0.0
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/coder/websocket v1.8.15 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
)

replace github.com/wumpkit/wumpkit => ../../
