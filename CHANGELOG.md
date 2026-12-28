# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.3.2](https://github.com/wumpkit/wumpkit/compare/v1.3.1...v1.3.2) (2026-12-28)


### Fixed

* **redis:** use ScanIterator.Vals instead of deprecated Next and Val ([64dd43d](https://github.com/wumpkit/wumpkit/commit/64dd43d20e9d1855cf03a6319f9114555511bf52))
* **rest:** use omitzero on slice fields so empty slices are sent as [] ([b8d4ea2](https://github.com/wumpkit/wumpkit/commit/b8d4ea29b51229bcfa0e8e4eefc8c46c4fa3fe79))

## [Unreleased]

## [1.2.0] - 2026-12-06

### Added
- Modal interactive components and builders: `FileUploadComponent` (`NewFileUploadBuilder`), `RadioGroupComponent` / `RadioGroupOption` (`NewRadioGroupBuilder`), `CheckboxGroupComponent` / `CheckboxGroupOption` (`NewCheckboxGroupBuilder`), `CheckboxComponent` (`NewCheckboxBuilder`), matching `ComponentTypeFileUpload` / `ComponentTypeRadioGroup` / `ComponentTypeCheckboxGroup` / `ComponentTypeCheckbox` constants, `ComponentType.IsMessageComponent()` / `IsModalComponent()`, and `SetRequired` on user, role, mentionable, and channel select menu builders.
- Typed interaction helpers across context menus (`TargetMessage`, `TargetAuthor`, `TargetMember`, `TargetUser`), components (`Value`, `Users`, `Members`, `Roles`, `Channels`), autocomplete (`Focused`), and modal submissions (`ComponentInteractionResponse`, `Response`, `ResponseByID`, `String`, `Values`, `Bool`, `Attachments`, `Users`, `Members`, `Roles`, `Channels`).
- Channel obfuscation detection: `ChannelFlagObfuscated`, `ChannelObfuscatedName`, `ChannelFlags.IsObfuscated()`, `IsObfuscated()` on guild/thread/partial channels (`GuildChannel`), and `IsChannelObfuscated`.
- Paginated channel pins API (`FetchChannelPins`, `FetchChannelPinsOptions`, `ChannelPinsPage`, `MessagePin`) and `Message.Actor` for bot-join system messages.

### Changed
- Updated `FetchPinnedMessages`, `PinMessage`, and `UnpinMessage` to use Discord's paginated `/channels/{id}/messages/pins` endpoints.
- Removed implicit `recover()` from Gateway event dispatch so handler panics propagate with full stack traces; documented the opt-in `withRecovery` handler wrapper pattern and updated component, slash-command, and OAuth2 examples.

## [1.1.1] - 2026-12-03

### Added
- `AuditLogChangeKey` enum constants and type documentation for audit log `OldValue` and `NewValue`.

### Changed
- Added the Interfaces & Dynamic Types guide, updated example snippets, and improved documentation navigation.

### Fixed
- Fixed gateway member IDs, ring buffer updates, and cascade eviction across in-memory and Redis cache managers.

## [1.1.0] - 2026-12-03

### Added
- Benchmarks for Gateway decompression (`zlib-stream`, `zstd-stream`), per-shard dispatcher queues, in-memory cache operations, channel/component serialization, and sharded maps.
- Regression and integration test suites covering live WebSocket handshake, Opcode 1/7/9 recovery, fatal closes, cluster routing, dispatcher FIFO ordering, permissions hierarchy, REST retries, and Redis backends.
- Dependency updates: `github.com/klauspost/compress` to `v1.20.5`, `github.com/testcontainers/testcontainers-go` and `modules/redis` to `v0.45.0`.

### Changed
- Reused per-shard decompression scratch buffer in `decompressZlib` (`33 KB/op` down to `324 B/op`) and single-pass channel slowmode marshaling (`2088 B/op` down to `368 B/op`).
- Enhanced release workflow changelog lookup across `origin/master` with multi-commit range fallback.

### Fixed
- Resolved `golangci-lint` formatting (`gci`, `golines`) and `staticcheck` `SA1012` checks.

## [1.0.4] - 2026-12-03

### Fixed
- Implemented persistent `zlib-stream` decompression (`compress/flate` with 32 KiB sliding dictionary window) and persistent synchronous `zstd-stream` decompression across WebSocket messages.
- Isolated per-connection Gateway state with `connGen` and `connMu`, stopped heartbeats cleanly on Opcode 7/9, handled first-heartbeat failures, preserved resume sessions on transient write errors, and added base `gatewayURL` fallback when `resumeURL` is unreachable.
- Replaced ticker goroutines in `DefaultShardsRateLimiter` with sliding-interval enforcement, guarded duplicate `ShardManager.Start`, fixed `RestartShard`/`RestartAll`, and cleaned up partially started shards on error.
- Ensured `RequestGuildMembersOptions` serializes `"query":""` when `user_ids` is omitted and routed client gateway commands per guild shard (`TotalShards()`).
- Preserved `ShardID` and populated `New*`/`Old*` fields across Gateway `Update` events, cached bot `User` on `READY`, cleaned up deleted guild emojis/stickers, and cached scheduled events.
- Replaced overflowing dispatcher channel goroutines with non-blocking FIFO per-shard slices, synchronized concurrent handler registration, and tracked/recovered concurrent handlers during shutdown.
- Made `Client.httpServer` atomic and fixed concurrent `publicKeyBytes` mutation and request body bounds in `WebhookEventsHandler`.

## [1.0.3] - 2026-11-27

### Fixed
- Fixed asset hash fields and `ImageFormatDefault` / animated format fallback across CDN URL helpers (`Guild.BannerURL`, `Guild.SplashURLWith`, `Guild.DiscoverySplashURL`, `PartialGuild.BannerURL`, `User.BannerURL`, `User.AvatarDecorationURL`, `Application.CoverImageURLWith`).
- Converted channel `RateLimitPerUser` JSON serialization to Discord integer seconds and added `DirectoryChannel`, `UnknownChannel`, and `UnknownComponent` fallbacks.
- Forwarded `NoAuth` for multipart webhook uploads, escaped multipart filenames, percent-encoded UTF-8 `X-Audit-Log-Reason` headers, clamped negative `MaxRetries`, handled `json.Marshal` errors across REST endpoints, returned errors instead of panicking in `BulkBanMembers`, added `omitempty` on `ModifyGuildOptions`, and honored `BaseURL` in `FetchGuildWidgetImage`.

## [1.0.2] - 2026-11-22

### Fixed
- Prevented unseen zero-value bucket allocation in `MemoryStore.Reserve`, added periodic bucket cleanup, removed unbounded/stale `pathCache`, synchronized `tokenBucket`, and clamped missing `Remaining` on shared 429s.
- Cleaned up guild scheduled events, auto-moderation rules, stage instances, and channel messages in `DelGuild` / `DelGuildChannels`.
- Added nil context fallback in `RedisCacheManager.GetChannel`, removed old voice channel memberships on channel moves in `AddVoiceState`, replaced blocking `Keys` with `Scan`, and made `RedisRateLimitStore.SetGlobalLock` monotonic.

## [1.0.1] - 2026-10-27

### Changed
- Updated module path and references from `wumpkit-go` to `github.com/wumpkit/wumpkit` and updated CI workflows to Go 1.27.x.

## [1.0.0] - 2026-10-26

### Added
- Structured `DiscordRestError` wrapping Discord REST API status codes, error codes, and field validation messages, supporting `errors.As`.
- Comprehensive mock HTTP test suite for Client REST methods across user, guild, channel, message, webhook, and command endpoints.
- JDA-style per-channel bounded message ring buffer in `InMemoryCacheManager` with configurable `MaxMessagesPerChannel` (default 100) preventing memory bloat.
- Dedicated Gateway presence rate limiter enforcing Discord's 5 updates per 20 seconds limit to avoid close code 4008.
- Thread-safe session synchronization on `Shard` for `SessionID()` and `ResumeURL()`.
- Discord API v10 permission `PermissionSetVoiceChannelStatus` (`1 << 48`).
- Shard pagination option in `FetchCurrentUserGuildsOptions` for bots in over 10,000 guilds.
- `FlagsNew` field in `Application` struct ensuring 64-bit flag safety.
- Complete `GroupDMChannel` fields including `Recipients`, `OwnerID`, and `ApplicationID`.
- Automated GitHub Actions workflows for changelog extraction, version bumping, and releases.

### Changed
- Replaced fixed stack buffer with pre-allocated dynamic `strings.Builder` in rate-limit route normalizer, preventing out-of-bounds panics on deep routes.
- Webhook interaction event handler now returns valid deferred callback payloads (`type: 5`, `type: 6`, `type: 8`) to satisfy Discord's 3-second acknowledgement window.
- `READY` event handler preserves populated guild cache data instead of overwriting with bare unavailable stubs.
- HTTP 429 handler parses JSON response body for `retry_after` and `global` when headers are absent.
- Redis rate limit store now uses atomic optimistic locking (`Watch` and `TxPipelined`) with automatic conflict retry.
- Updated default REST User-Agent to `DiscordBot (wumpkit, v1.0.0)`.

### Fixed
- Fixed dispatcher crash caused by `send on closed channel` during concurrent shutdown.
- Fixed infinite reconnect loops on Gateway Opcode 9 invalid session by immediately invalidating session state when non-resumable.
- Fixed unhandled handshake error on Gateway Opcode 10 Hello by triggering reconnect on failure.
- Fixed background ticker goroutine leak in `DefaultShardsRateLimiter` by adding idempotent `Close()`.
- Fixed memory bloat in multipart request `bufferPool` by capping pooled buffer capacity to 512KB.

## [0.18.1] - 2026-10-20

### Added
- Native Zstandard (`zstd-stream`) Gateway frame decompression using Klauspost zstd with streaming decoder reuse.
- Outbound Gateway command rate limiter enforcing Discord's 120 commands per 60 seconds limit while prioritizing heartbeats.
- Per-shard FIFO sequential worker event queues preventing race conditions during message bursts and gateway replay.

### Fixed
- Decoupled gateway socket disconnect handling and handshake routines from the reading loop to eliminate reader freezes.
- Fixed invalid session resume attempts over dropped sockets.

## [0.18.0] - 2026-10-20

### Added
- Interaction option value getters and subcommand inspection helpers.
- Partial member helpers and resolved channel models.
- Runnable example bots: `pingpong`, `slash_commands`, `components`, `jointocreate`, `sharded_bot`, and `redis_cache`.

### Changed
- Made REST request options optional via variadic arguments.

## [0.17.0] - 2026-08-22

### Added
- Autocomplete interaction support and `RespondAutocomplete` helper.
- Subcommand and subcommand group builders.
- `ParseAppIDFromToken` helper in snowflake package.

## [0.16.0] - 2026-08-22

### Added
- Rebranded library to Wumpkit.
- High-performance `shardedmap` concurrent map implementation.
- Distributed Redis cache manager, Redis rate limit store, and distributed identify rate limiter.
- Ed25519-verified HTTP webhook server for Discord Webhook Events.
- Modular client subsystem configuration architecture.
- Cache-aside query helpers on Client.

## [0.15.0] - 2025-12-31

### Added
- Gateway event models for all Discord dispatch events.
- Shard manager with multi-shard coordination and automatic sharding.
- Guild channel permission overwrite calculation helpers.
- Administrator permission override resolution.

## [0.14.5] - 2025-09-10

### Added
- Component message builders.
- Cache manager abstraction with `InMemoryCacheManager`.
- Gateway v10 default endpoint URL update.

## [0.14.0] - 2025-09-05

### Added
- Discord message component models: buttons, action rows, and select menus.
- Channel custom JSON serialization.
- Renamed project from `yada` to `dwaz`.

## [0.13.0] - 2025-08-28

### Added
- Channel thread support.
- Stage instance models and privacy level constants.
- Soundboard models and file helpers.
- Application command option types and models.
- Discord Poll models and options.
- Entitlement models for Discord monetization.

## [0.12.0] - 2025-08-12

### Added
- Guild models, guild discovery splash helpers, and guild tag badge URLs.
- Member banner and avatar decoration URL helpers.
- Voice state and voice region models.

## [0.11.0] - 2025-08-08

### Added
- Dynamic worker pool for asynchronous event execution.
- Base64 image file loader helper.

## [0.10.0] - 2025-08-03

### Added
- Role models, role colors, and role tags.
- Custom emoji models and mention formatters.
- Embed models and `EmbedBuilder`.
- Sticker and sticker pack models.

## [0.9.0] - 2025-07-25

### Added
- Channel type models and helpers.
- `X-Audit-Log-Reason` request header support.
- Color type and standard Discord color palette constants.

## [0.8.0] - 2025-07-23

### Added
- Permissions bitmask type with permission flags and bitwise operations.
- User display name, avatar, and mention formatting helpers.

## [0.7.0] - 2025-07-22

### Added
- Per-resource rate limiting with major parameter bucket hashing.
- Image URL builders for all Discord CDN resources.

## [0.6.0] - 2025-07-21

### Added
- Cluster manager for multi-shard bot coordination.
- Discord User models and REST endpoints.

## [0.5.0] - 2025-07-21

### Added
- WebSocket shard management with connection loop, heartbeats, and identify rate limiter.

## [0.4.0] - 2025-07-21

### Added
- Gateway intent constants, gateway opcodes, and close event codes.

## [0.3.0] - 2025-07-19

### Added
- `MESSAGE_CREATE` and `MESSAGE_DELETE` gateway event structures.
- Initial event dispatcher and handler manager.

## [0.2.0] - 2025-07-17

### Added
- Gateway bot structure and REST API call wrapper.

## [0.1.0] - 2025-07-17

### Added
- Initial library foundation: Snowflake type, logger interface, and HTTP requester.

[Unreleased]: https://github.com/wumpkit/wumpkit/compare/v1.0.0...HEAD
[1.0.0]: https://github.com/wumpkit/wumpkit/compare/v0.18.1...v1.0.0
[0.18.1]: https://github.com/wumpkit/wumpkit/compare/v0.18.0...v0.18.1
[0.18.0]: https://github.com/wumpkit/wumpkit/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/wumpkit/wumpkit/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/wumpkit/wumpkit/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/wumpkit/wumpkit/compare/v0.14.5...v0.15.0
[0.14.5]: https://github.com/wumpkit/wumpkit/compare/v0.14.4...v0.14.5
[0.14.4]: https://github.com/wumpkit/wumpkit/compare/v0.14.3...v0.14.4
[0.14.3]: https://github.com/wumpkit/wumpkit/compare/v0.14.2...v0.14.3
[0.14.2]: https://github.com/wumpkit/wumpkit/compare/v0.14.1...v0.14.2
[0.14.1]: https://github.com/wumpkit/wumpkit/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/wumpkit/wumpkit/compare/v0.13.2...v0.14.0
[0.13.2]: https://github.com/wumpkit/wumpkit/compare/v0.13.1...v0.13.2
[0.13.1]: https://github.com/wumpkit/wumpkit/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/wumpkit/wumpkit/compare/v0.12.1...v0.13.0
[0.12.1]: https://github.com/wumpkit/wumpkit/compare/v0.12.0...v0.12.1
[0.12.0]: https://github.com/wumpkit/wumpkit/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/wumpkit/wumpkit/compare/v0.10.1...v0.11.0
[0.10.1]: https://github.com/wumpkit/wumpkit/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/wumpkit/wumpkit/compare/v0.9.2...v0.10.0
[0.9.2]: https://github.com/wumpkit/wumpkit/compare/v0.9.1...v0.9.2
[0.9.1]: https://github.com/wumpkit/wumpkit/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/wumpkit/wumpkit/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/wumpkit/wumpkit/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/wumpkit/wumpkit/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/wumpkit/wumpkit/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/wumpkit/wumpkit/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/wumpkit/wumpkit/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/wumpkit/wumpkit/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/wumpkit/wumpkit/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/wumpkit/wumpkit/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/wumpkit/wumpkit/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/wumpkit/wumpkit/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/wumpkit/wumpkit/releases/tag/v0.1.0
