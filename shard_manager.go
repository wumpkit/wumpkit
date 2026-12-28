/************************************************************************************
 *
 * wumpkit, A Lightweight Go library for Discord API
 *
 * SPDX-License-Identifier: BSD-3-Clause
 *
 * Copyright 2025 Marouane Souiri
 *
 * Licensed under the BSD 3-Clause License.
 * See the LICENSE file for details.
 *
 ************************************************************************************/

package wumpkit

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/klauspost/compress/zstd"
	"github.com/wumpkit/wumpkit/internal/ratelimit"
)

/*******************************
 * Shards Identify Rate Limiter
 *******************************/

// ShardsIdentifyRateLimiter defines the interface for a rate limiter
// that controls the frequency of Identify payloads sent per shard.
type ShardsIdentifyRateLimiter interface {
	// Wait blocks until the shard is allowed to send an Identify payload or the context is cancelled.
	Wait(ctx context.Context) error
}

// DefaultShardsRateLimiter implements a concurrent sliding-interval rate limiter for Gateway Identify.
type DefaultShardsRateLimiter struct {
	maxConcurrency int
	interval       time.Duration
	mu             sync.Mutex
	nextAllowed    []time.Time
	stopChan       chan struct{}
	closed         sync.Once
}

var _ ShardsIdentifyRateLimiter = (*DefaultShardsRateLimiter)(nil)

// NewDefaultShardsRateLimiter creates a new concurrent rate limiter.
func NewDefaultShardsRateLimiter(r int, interval time.Duration) *DefaultShardsRateLimiter {
	r = max(1, r)
	if interval < 0 {
		interval = 0
	}
	return &DefaultShardsRateLimiter{
		maxConcurrency: r,
		interval:       interval,
		nextAllowed:    make([]time.Time, r),
		stopChan:       make(chan struct{}),
	}
}

// Close stops all pending waiters cleanly.
func (rl *DefaultShardsRateLimiter) Close() {
	rl.closed.Do(func() {
		close(rl.stopChan)
	})
}

// Wait blocks until a token in bucket 0 is available for sending Identify or the context is cancelled.
func (rl *DefaultShardsRateLimiter) Wait(ctx context.Context) error {
	return rl.WaitShard(ctx, 0)
}

// WaitShard blocks until a token in the shard's bucket (shardID % maxConcurrency) is available.
func (rl *DefaultShardsRateLimiter) WaitShard(ctx context.Context, shardID int) error {
	if ctx == nil {
		ctx = context.Background()
	}

	bucket := 0
	if rl.maxConcurrency > 1 {
		bucket = shardID % rl.maxConcurrency
		if bucket < 0 {
			bucket = -bucket
		}
	}

	for {
		select {
		case <-rl.stopChan:
			return errors.New("shards identify rate limiter closed")
		default:
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		rl.mu.Lock()
		select {
		case <-rl.stopChan:
			rl.mu.Unlock()
			return errors.New("shards identify rate limiter closed")
		default:
		}
		now := time.Now()
		target := rl.nextAllowed[bucket]
		if !now.Before(target) {
			rl.nextAllowed[bucket] = now.Add(rl.interval)
			rl.mu.Unlock()
			return nil
		}
		wait := target.Sub(now)
		rl.mu.Unlock()

		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
			timer.Stop()
		case <-rl.stopChan:
			timer.Stop()
			return errors.New("shards identify rate limiter closed")
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		}
	}
}

/*************************************
 * ShardManager: manages multiple shards
 *************************************/

// IdentifyProperties configures the "properties" field in the Identify payload.
type IdentifyProperties struct {
	OS      string `json:"os"`
	Browser string `json:"browser"`
	Device  string `json:"device"`
}

// ShardManagerConfig holds configuration parameters for ShardManager and Gateway WebSocket connections.
type ShardManagerConfig struct {
	// TotalShards specifies the total number of shards. If 0, uses Discord's recommended shard count.
	TotalShards int
	// ShardIDs specifies the specific shard IDs managed by this instance (useful for clustering).
	ShardIDs []int
	// Intents specifies Gateway intents for all shards.
	Intents GatewayIntent
	// Compression specifies the Gateway compression mode (default: GatewayCompressionZlibStream).
	Compression GatewayCompression
	// GatewayURL specifies a custom Gateway base URL (useful for testing or reverse proxies).
	GatewayURL string
	// IdentifyProps specifies custom client identity properties sent during Gateway Identify.
	IdentifyProps IdentifyProperties
	// IdentifyLimiter specifies the rate limiter controlling Identify payloads across shards.
	IdentifyLimiter ShardsIdentifyRateLimiter
	// Options specifies additional functional options passed to ShardManager.
	Options []ShardManagerOption
}

// DefaultShardManagerConfig returns standard ShardManager configuration defaults.
func DefaultShardManagerConfig() ShardManagerConfig {
	return ShardManagerConfig{
		Intents: GatewayIntentGuilds |
			GatewayIntentGuildMessages |
			GatewayIntentGuildMembers,
		Compression: GatewayCompressionZlibStream,
	}
}

// ShardManagerOption configures a ShardManager instance.
type ShardManagerOption func(*ShardManager)

// applyShardManagerConfig applies a ShardManagerConfig to the ShardManager.
func applyShardManagerConfig(cfg ShardManagerConfig) ShardManagerOption {
	return func(sm *ShardManager) {
		sm.mu.Lock()
		if cfg.TotalShards > 0 {
			sm.totalShards = cfg.TotalShards
		}
		if len(cfg.ShardIDs) > 0 {
			sm.shardIDs = slices.Clone(cfg.ShardIDs)
		}
		if cfg.Intents != 0 {
			sm.intents = cfg.Intents
		}
		if cfg.Compression != "" {
			sm.compression = cfg.Compression
		}
		if cfg.GatewayURL != "" {
			sm.gatewayURL = cfg.GatewayURL
		}
		if cfg.IdentifyProps.OS != "" || cfg.IdentifyProps.Browser != "" ||
			cfg.IdentifyProps.Device != "" {
			sm.identify = cfg.IdentifyProps
		}
		if cfg.IdentifyLimiter != nil {
			sm.identifyLimiter = cfg.IdentifyLimiter
		}
		sm.mu.Unlock()
		for _, opt := range cfg.Options {
			if opt != nil {
				opt(sm)
			}
		}
	}
}

// WithShardManagerTotalShards sets the total number of shards.
func WithShardManagerTotalShards(totalShards int) ShardManagerOption {
	return func(sm *ShardManager) {
		sm.mu.Lock()
		sm.totalShards = totalShards
		sm.mu.Unlock()
	}
}

// WithShardManagerShardIDs sets the specific shard IDs managed by this instance.
func WithShardManagerShardIDs(shardIDs ...int) ShardManagerOption {
	return func(sm *ShardManager) {
		sm.mu.Lock()
		sm.shardIDs = slices.Clone(shardIDs)
		sm.mu.Unlock()
	}
}

// WithShardManagerIdentify sets the Identify properties.
func WithShardManagerIdentify(identify IdentifyProperties) ShardManagerOption {
	return func(sm *ShardManager) {
		sm.mu.Lock()
		sm.identify = identify
		sm.mu.Unlock()
	}
}

// WithShardManagerCompression sets the Gateway compression mode.
func WithShardManagerCompression(compression GatewayCompression) ShardManagerOption {
	return func(sm *ShardManager) {
		sm.mu.Lock()
		sm.compression = compression
		sm.mu.Unlock()
	}
}

// WithShardManagerIntents sets the Gateway intents for all shards.
func WithShardManagerIntents(intents GatewayIntent) ShardManagerOption {
	return func(sm *ShardManager) {
		sm.mu.Lock()
		sm.intents = intents
		sm.mu.Unlock()
	}
}

// WithShardManagerIdentifyRateLimiter sets the rate limiter controlling Identify payloads.
func WithShardManagerIdentifyRateLimiter(limiter ShardsIdentifyRateLimiter) ShardManagerOption {
	return func(sm *ShardManager) {
		sm.mu.Lock()
		sm.identifyLimiter = limiter
		sm.mu.Unlock()
	}
}

// WithShardManagerGatewayURL sets a custom Gateway base URL (useful for testing, reverse proxies, or mocks).
func WithShardManagerGatewayURL(gatewayURL string) ShardManagerOption {
	return func(sm *ShardManager) {
		sm.mu.Lock()
		sm.gatewayURL = gatewayURL
		sm.mu.Unlock()
	}
}

// WithShardManagerHTTPClient sets a custom HTTP client for WebSocket dialing.
func WithShardManagerHTTPClient(httpClient *http.Client) ShardManagerOption {
	return func(sm *ShardManager) {
		sm.mu.Lock()
		sm.httpClient = httpClient
		sm.mu.Unlock()
	}
}

// WithShardManagerDialOptions sets custom WebSocket DialOptions.
func WithShardManagerDialOptions(opts *websocket.DialOptions) ShardManagerOption {
	return func(sm *ShardManager) {
		sm.mu.Lock()
		sm.dialOptions = opts
		sm.mu.Unlock()
	}
}

// ShardManager manages the lifecycle of multiple Gateway shards.
type ShardManager struct {
	token           string
	totalShards     int
	shardIDs        []int
	identify        IdentifyProperties
	compression     GatewayCompression
	intents         GatewayIntent
	logger          Logger
	dispatcher      *dispatcher
	identifyLimiter ShardsIdentifyRateLimiter
	gatewayURL      string
	httpClient      *http.Client
	dialOptions     *websocket.DialOptions
	shards          []*Shard
	mu              sync.RWMutex
	shutdownOnce    sync.Once
}

// cleanGatewayToken strips leading "Bot " or "Bearer " prefixes (case-insensitive) from a Discord token.
func cleanGatewayToken(token string) string {
	token = strings.TrimSpace(token)
	lower := strings.ToLower(token)
	if strings.HasPrefix(lower, "bot ") {
		token = strings.TrimSpace(token[4:])
	} else if strings.HasPrefix(lower, "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	return token
}

// NewShardManager creates a new ShardManager with the given token, logger, dispatcher, and options.
func NewShardManager(
	token string,
	logger Logger,
	dispatcher *dispatcher,
	options ...ShardManagerOption,
) *ShardManager {
	if logger == nil {
		logger = slog.Default()
	}
	sm := &ShardManager{
		token:       cleanGatewayToken(token),
		logger:      logger,
		dispatcher:  dispatcher,
		compression: GatewayCompressionZlibStream,
		identify: IdentifyProperties{
			OS:      "linux",
			Browser: "wumpkit",
			Device:  "wumpkit",
		},
	}

	for _, opt := range options {
		if opt != nil {
			opt(sm)
		}
	}

	return sm
}

func (sm *ShardManager) effectiveDialOptionsLocked() *websocket.DialOptions {
	if sm.dialOptions == nil && sm.httpClient != nil {
		return &websocket.DialOptions{
			HTTPClient: sm.httpClient,
		}
	}
	return sm.dialOptions
}

func validateShardIDs(shardIDs []int, totalShards int) error {
	if totalShards <= 0 {
		return errors.New("shard manager: totalShards must be greater than 0")
	}
	seen := make(map[int]struct{}, len(shardIDs))
	for _, id := range shardIDs {
		if id < 0 || id >= totalShards {
			return errors.New("shard manager: shardID must be in range [0, totalShards)")
		}
		if _, dup := seen[id]; dup {
			return errors.New("shard manager: duplicate shardID")
		}
		seen[id] = struct{}{}
	}
	return nil
}

// Start connects all configured shards to Discord Gateway.
func (sm *ShardManager) Start(ctx context.Context, totalShards int) error {
	sm.mu.Lock()
	if len(sm.shards) > 0 {
		sm.mu.Unlock()
		return errors.New("shard manager already started")
	}
	if totalShards <= 0 {
		totalShards = sm.totalShards
	}
	if totalShards <= 0 {
		totalShards = 1
	}

	var shardIDs []int
	if len(sm.shardIDs) > 0 {
		shardIDs = slices.Clone(sm.shardIDs)
	} else {
		shardIDs = make([]int, totalShards)
		for i := range totalShards {
			shardIDs[i] = i
		}
	}
	if err := validateShardIDs(shardIDs, totalShards); err != nil {
		sm.mu.Unlock()
		return err
	}

	sm.totalShards = totalShards
	token := sm.token
	intents := sm.intents
	logger := sm.logger
	disp := sm.dispatcher
	limiter := sm.identifyLimiter
	compression := sm.compression
	identify := sm.identify
	gatewayURL := sm.gatewayURL
	dialOpts := sm.effectiveDialOptionsLocked()
	sm.mu.Unlock()

	logger.Info(
		"starting shard manager",
		"total_shards", totalShards,
		"managed_shards", shardIDs,
		"compression", compression,
	)

	started := make([]*Shard, 0, len(shardIDs))
	for _, shardID := range shardIDs {
		shard := newShard(
			shardID, totalShards, token, intents,
			logger, disp, limiter,
			compression, identify, gatewayURL, dialOpts,
		)
		if err := shard.connect(ctx); err != nil {
			_ = shard.Shutdown()
			for _, s := range started {
				_ = s.Shutdown()
			}
			return err
		}
		started = append(started, shard)
	}

	sm.mu.Lock()
	if len(sm.shards) > 0 {
		sm.mu.Unlock()
		for _, s := range started {
			_ = s.Shutdown()
		}
		return errors.New("shard manager already started")
	}
	sm.shards = started
	sm.mu.Unlock()

	return nil
}

// AddShard connects and adds a new shard at runtime.
func (sm *ShardManager) AddShard(ctx context.Context, shardID, totalShards int) (*Shard, error) {
	if totalShards <= 0 {
		return nil, errors.New("shard manager: totalShards must be greater than 0")
	}
	if shardID < 0 || shardID >= totalShards {
		return nil, errors.New("shard manager: shardID must be in range [0, totalShards)")
	}

	sm.mu.RLock()
	for _, s := range sm.shards {
		if s.shardID == shardID {
			sm.mu.RUnlock()
			return nil, errors.New("shard manager: duplicate shardID")
		}
	}
	token := sm.token
	intents := sm.intents
	logger := sm.logger
	disp := sm.dispatcher
	limiter := sm.identifyLimiter
	compression := sm.compression
	identify := sm.identify
	gatewayURL := sm.gatewayURL
	dialOpts := sm.effectiveDialOptionsLocked()
	sm.mu.RUnlock()

	shard := newShard(
		shardID, totalShards, token, intents,
		logger, disp, limiter,
		compression, identify, gatewayURL, dialOpts,
	)
	if err := shard.connect(ctx); err != nil {
		_ = shard.Shutdown()
		return nil, err
	}

	sm.mu.Lock()
	for _, s := range sm.shards {
		if s.shardID == shardID {
			sm.mu.Unlock()
			_ = shard.Shutdown()
			return nil, errors.New("shard manager: duplicate shardID")
		}
	}
	sm.shards = append(sm.shards, shard)
	sm.mu.Unlock()
	return shard, nil
}

// RemoveShard disconnects and removes a shard at runtime.
func (sm *ShardManager) RemoveShard(shardID int) error {
	sm.mu.Lock()
	for i, s := range sm.shards {
		if s.shardID == shardID {
			sm.shards = append(sm.shards[:i], sm.shards[i+1:]...)
			sm.mu.Unlock()
			_ = s.Shutdown()
			return nil
		}
	}
	sm.mu.Unlock()
	return errors.New("shard not found")
}

// RestartShard connects a replacement shard before closing the old shard.
func (sm *ShardManager) RestartShard(ctx context.Context, shardID int) error {
	sm.mu.RLock()
	var old *Shard
	for _, s := range sm.shards {
		if s.shardID == shardID {
			old = s
			break
		}
	}
	if old == nil {
		sm.mu.RUnlock()
		return errors.New("shard not found")
	}
	token := sm.token
	intents := sm.intents
	logger := sm.logger
	disp := sm.dispatcher
	limiter := sm.identifyLimiter
	compression := sm.compression
	identify := sm.identify
	gatewayURL := sm.gatewayURL
	dialOpts := sm.effectiveDialOptionsLocked()
	sm.mu.RUnlock()

	replacement := newShard(
		old.shardID, old.totalShards, token, intents,
		logger, disp, limiter,
		compression, identify, gatewayURL, dialOpts,
	)
	if err := replacement.connect(ctx); err != nil {
		_ = replacement.Shutdown()
		return err
	}

	sm.mu.Lock()
	replaced := false
	for i, s := range sm.shards {
		if s == old {
			sm.shards[i] = replacement
			replaced = true
			break
		}
	}
	sm.mu.Unlock()
	if !replaced {
		_ = replacement.Shutdown()
		return errors.New("shard not found")
	}

	_ = old.Shutdown()
	return nil
}

// RestartAll connects replacement shards before closing the existing managed shards.
func (sm *ShardManager) RestartAll(ctx context.Context) error {
	sm.mu.RLock()
	oldShards := slices.Clone(sm.shards)
	token := sm.token
	intents := sm.intents
	logger := sm.logger
	disp := sm.dispatcher
	limiter := sm.identifyLimiter
	compression := sm.compression
	identify := sm.identify
	gatewayURL := sm.gatewayURL
	dialOpts := sm.effectiveDialOptionsLocked()
	sm.mu.RUnlock()

	for _, old := range oldShards {
		replacement := newShard(
			old.shardID, old.totalShards, token, intents,
			logger, disp, limiter,
			compression, identify, gatewayURL, dialOpts,
		)
		if err := replacement.connect(ctx); err != nil {
			_ = replacement.Shutdown()
			return err
		}

		sm.mu.Lock()
		replaced := false
		for i, s := range sm.shards {
			if s == old {
				sm.shards[i] = replacement
				replaced = true
				break
			}
		}
		sm.mu.Unlock()
		if replaced {
			_ = old.Shutdown()
		} else {
			_ = replacement.Shutdown()
		}
	}
	return nil
}

// Shutdown gracefully closes all managed shards.
func (sm *ShardManager) Shutdown() {
	sm.shutdownOnce.Do(func() {
		sm.logger.Info("shard manager shutting down")
		sm.mu.Lock()
		shards := sm.shards
		sm.shards = nil
		sm.mu.Unlock()

		var wg sync.WaitGroup
		for _, shard := range shards {
			wg.Add(1)
			go func(s *Shard) {
				defer wg.Done()
				_ = s.Shutdown()
			}(shard)
		}
		wg.Wait()
		if closer, ok := sm.identifyLimiter.(interface{ Close() }); ok {
			closer.Close()
		}
	})
}

// Shards returns a copy of the list of managed shards.
func (sm *ShardManager) Shards() []*Shard {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	out := make([]*Shard, len(sm.shards))
	copy(out, sm.shards)
	return out
}

// ShardIDs returns the list of shard IDs managed by this instance.
func (sm *ShardManager) ShardIDs() []int {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	if len(sm.shards) > 0 {
		ids := make([]int, len(sm.shards))
		for i, s := range sm.shards {
			ids[i] = s.shardID
		}
		return ids
	}
	ids := make([]int, len(sm.shardIDs))
	copy(ids, sm.shardIDs)
	return ids
}

// ShardCount returns the number of shards currently managed.
func (sm *ShardManager) ShardCount() int {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return len(sm.shards)
}

// ShardByID returns the Shard with the given ID, or nil if not managed.
func (sm *ShardManager) ShardByID(shardID int) *Shard {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	for _, s := range sm.shards {
		if s.shardID == shardID {
			return s
		}
	}
	return nil
}

// TotalShards returns the total shard count.
func (sm *ShardManager) TotalShards() int {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.totalShards
}

// Token returns the bot token configured on this shard manager.
func (sm *ShardManager) Token() string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.token
}

// Intents returns the Gateway intents configured on this shard manager.
func (sm *ShardManager) Intents() GatewayIntent {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.intents
}

// Compression returns the Gateway compression configured on this shard manager.
func (sm *ShardManager) Compression() GatewayCompression {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.compression
}

// Identify returns the Identify properties configured on this shard manager.
func (sm *ShardManager) Identify() IdentifyProperties {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.identify
}

// Dispatcher returns the event dispatcher configured on this shard manager.
func (sm *ShardManager) Dispatcher() *dispatcher {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.dispatcher
}

// IdentifyRateLimiter returns the rate limiter controlling Identify payloads.
func (sm *ShardManager) IdentifyRateLimiter() ShardsIdentifyRateLimiter {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.identifyLimiter
}

// AverageLatency returns the average heartbeat latency across all active shards.
func (sm *ShardManager) AverageLatency() time.Duration {
	shards := sm.Shards()
	if len(shards) == 0 {
		return 0
	}
	var total time.Duration
	for _, s := range shards {
		total += s.Latency()
	}
	return total / time.Duration(len(shards))
}

// UpdatePresence sends an Opcode 3 Presence Update across all active shards.
func (sm *ShardManager) UpdatePresence(presence GatewayPresenceUpdate) error {
	for _, s := range sm.Shards() {
		if err := s.UpdatePresence(presence); err != nil {
			return err
		}
	}
	return nil
}

// Send broadcasts a raw Gateway opcode and data across all active shards.
func (sm *ShardManager) Send(op int, data any) error {
	payload, err := json.Marshal(map[string]any{
		"op": op,
		"d":  data,
	})
	if err != nil {
		return err
	}
	for _, s := range sm.Shards() {
		if err := s.writeCommand(gatewayOpcode(op), payload); err != nil {
			return err
		}
	}
	return nil
}

/*************************************
 * Shard: a single Gateway connection
 *************************************/

const (
	gatewayVersion  = "10"
	gatewayBaseURL  = "wss://gateway.discord.gg"
	zlibFlushSuffix = "\x00\x00\xff\xff"
)

// Shard manages a single WebSocket connection to Discord Gateway,
// including session state, event handling, heartbeats, and reconnects.
type Shard struct {
	shardID     int           // shard number (zero-based)
	totalShards int           // total number of shards in the bot
	token       string        // Discord bot token
	intents     GatewayIntent // Gateway intents bitmask

	logger          Logger                    // logger interface for informational and error messages
	dispatcher      *dispatcher               // event dispatcher for received Gateway events
	identifyLimiter ShardsIdentifyRateLimiter // rate limiter controlling Identify payloads

	writeMu sync.Mutex      // protects concurrent writes on conn
	conn    *websocket.Conn // websocket connection

	seq       atomic.Int64 // last received sequence number from Gateway
	sessionMu sync.RWMutex
	sessionID string // current session id for resuming
	resumeURL string // Gateway URL to resume session on

	ctx    context.Context
	cancel context.CancelFunc

	latency           atomic.Int64  // heartbeat latency in milliseconds
	lastHeartbeatSent atomic.Int64  // timestamp (unix nano) of last heartbeat sent
	lastHeartbeatACK  atomic.Bool   // true if last heartbeat was acknowledged
	connMu            sync.Mutex    // guards heartbeatStop across reconnects
	heartbeatStop     chan struct{} // signal to stop heartbeat goroutine
	connGen           atomic.Uint64 // increments on each connection attempt
	stopChan          chan struct{} // signal to stop all shard background workers immediately
	shutdownOnce      sync.Once     // ensures shutdown logic runs only once

	reconnecting     atomic.Bool  // prevents overlapping reconnection loops
	closed           atomic.Bool  // indicates graceful shutdown or fatal close
	reconnectBackoff atomic.Int64 // persistent backoff duration (nanoseconds), reset on READY/RESUMED

	// Compression support
	compression GatewayCompression
	properties  IdentifyProperties
	gatewayURL  string
	dialOptions *websocket.DialOptions

	// zlib decompression state
	zlibBuf          bytes.Buffer
	flateReader      io.ReadCloser
	zlibHeaderParsed bool
	zlibDict         []byte
	zlibScratch      []byte
	zlibMu           sync.Mutex

	// zstd decompression state
	zstdStream  *chunkStreamReader
	zstdDecoder *zstd.Decoder
	zstdScratch []byte
	zstdMu      sync.Mutex

	// command rate limiter for outbound gateway commands
	commandLimiter ratelimit.Bucket
	// presence rate limiter (5 updates per 20s per shard)
	presenceLimiter ratelimit.Bucket
}

func (s *Shard) resetHeartbeatStopLocked(createNew bool) chan struct{} {
	if s.heartbeatStop != nil {
		select {
		case <-s.heartbeatStop:
		default:
			close(s.heartbeatStop)
		}
	}
	if createNew {
		s.heartbeatStop = make(chan struct{})
		return s.heartbeatStop
	}
	return nil
}

func (s *Shard) currentHeartbeatStop() chan struct{} {
	s.connMu.Lock()
	defer s.connMu.Unlock()
	return s.heartbeatStop
}

func (s *Shard) waitRateLimitDelay(wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-s.stopChan:
		return errors.New("shard: connection stopped")
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

func (s *Shard) resetZlibLocked() {
	if s.flateReader != nil {
		_ = s.flateReader.Close()
		s.flateReader = nil
	}
	s.zlibBuf.Reset()
	s.zlibHeaderParsed = false
	s.zlibDict = s.zlibDict[:0]
}

func (s *Shard) resetZstdLocked() {
	if s.zstdDecoder != nil {
		s.zstdDecoder.Close()
		s.zstdDecoder = nil
	}
	if s.zstdStream != nil {
		s.zstdStream.Set(nil)
	}
}

func (s *Shard) getSession() (sessionID, resumeURL string) {
	s.sessionMu.RLock()
	defer s.sessionMu.RUnlock()
	return s.sessionID, s.resumeURL
}

func (s *Shard) setSession(sessionID, resumeURL string) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	s.sessionID = sessionID
	s.resumeURL = resumeURL
}

func (s *Shard) clearSession() {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	s.sessionID = ""
	s.resumeURL = ""
}

// newShard constructs a new Shard instance with the specified parameters
func newShard(
	shardID, totalShards int, token string, intents GatewayIntent,
	logger Logger, dispatcher *dispatcher, limiter ShardsIdentifyRateLimiter,
	compression GatewayCompression, properties IdentifyProperties,
	gatewayURL string, dialOptions *websocket.DialOptions,
) *Shard {
	if logger == nil {
		logger = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Shard{
		ctx:             ctx,
		cancel:          cancel,
		shardID:         shardID,
		totalShards:     totalShards,
		token:           cleanGatewayToken(token),
		intents:         intents,
		logger:          logger,
		dispatcher:      dispatcher,
		identifyLimiter: limiter,
		compression:     compression,
		properties:      properties,
		gatewayURL:      gatewayURL,
		dialOptions:     dialOptions,
		commandLimiter:  ratelimit.NewTokenBucket(110, 60*time.Second),
		presenceLimiter: ratelimit.NewTokenBucket(5, 20*time.Second),
		heartbeatStop:   make(chan struct{}),
		stopChan:        make(chan struct{}),
	}
}

// writeMessage safely writes a text message to the WebSocket connection
func (s *Shard) writeMessage(payload []byte) error {
	if s.closed.Load() {
		return errors.New("shard: connection is nil or closed")
	}

	baseCtx := s.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 10*time.Second)
	defer cancel()

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.conn == nil {
		return errors.New("shard: connection is nil or closed")
	}
	return s.conn.Write(ctx, websocket.MessageText, payload)
}

const maxGatewayPayloadSize = 4096

// writeCommand writes an outbound gateway command with size validation and rate limiting
func (s *Shard) writeCommand(op gatewayOpcode, payload []byte) error {
	if op != gatewayOpcodeHeartbeat && len(payload) > maxGatewayPayloadSize {
		return errors.New("shard: gateway payload exceeds 4096 bytes")
	}
	if op != gatewayOpcodeHeartbeat && s.commandLimiter != nil {
		for {
			if err := s.commandLimiter.Add(1); err == nil {
				break
			}
			wait := time.Until(s.commandLimiter.Reset())
			if wait <= 0 {
				continue
			}
			if err := s.waitRateLimitDelay(wait); err != nil {
				return err
			}
		}
	}
	return s.writeMessage(payload)
}

// connect establishes or resumes a WebSocket connection to Discord Gateway.
func (s *Shard) connect(ctx context.Context) error {
	if s.closed.Load() {
		return errors.New("shard: closed")
	}

	gen := s.connGen.Add(1)
	s.connMu.Lock()
	_ = s.resetHeartbeatStopLocked(true)
	s.connMu.Unlock()

	s.writeMu.Lock()
	if s.conn != nil {
		_ = s.conn.CloseNow()
		s.conn = nil
	}
	s.writeMu.Unlock()

	s.zlibMu.Lock()
	s.resetZlibLocked()
	s.zlibMu.Unlock()

	s.zstdMu.Lock()
	s.resetZstdLocked()
	s.zstdMu.Unlock()

	connURL := s.ResumeURL()
	if connURL == "" {
		if s.gatewayURL != "" {
			connURL = s.gatewayURL
		} else {
			connURL = gatewayBaseURL
		}
	}
	connURL = s.buildGatewayURL(connURL)

	opts := s.dialOptions
	if opts == nil {
		opts = &websocket.DialOptions{
			HTTPClient: &http.Client{
				Timeout: 20 * time.Second,
			},
		}
	}

	conn, _, err := websocket.Dial(ctx, connURL, opts)
	if err != nil {
		return err
	}

	// disable read limit to allow large ready / guild payloads (up to 64MB)
	conn.SetReadLimit(64 * 1024 * 1024)

	s.writeMu.Lock()
	if s.closed.Load() {
		s.writeMu.Unlock()
		_ = conn.CloseNow()
		return errors.New("shard: closed during connect")
	}
	s.conn = conn
	s.writeMu.Unlock()

	s.logger.Info("connected to gateway", "url", connURL)

	s.lastHeartbeatACK.Store(true)
	s.latency.Store(0)

	go s.readLoop(conn, gen)
	return nil
}

// buildGatewayURL appends the required query params to the gateway endpoint.
func (s *Shard) buildGatewayURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}

	q := parsed.Query()
	if q.Get("v") == "" {
		q.Set("v", gatewayVersion)
	}
	if q.Get("encoding") == "" {
		q.Set("encoding", "json")
	}
	if s.compression != GatewayCompressionNone && s.compression != "" && q.Get("compress") == "" {
		q.Set("compress", string(s.compression))
	}
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

// readLoop continuously reads messages from the Gateway WebSocket.
func (s *Shard) readLoop(conn *websocket.Conn, gen uint64) {
	defer func() {
		s.writeMu.Lock()
		if s.conn == conn {
			_ = conn.CloseNow()
			s.conn = nil
		}
		s.writeMu.Unlock()
	}()

	for {
		if s.closed.Load() || s.connGen.Load() != gen {
			return
		}

		typ, msg, err := conn.Read(s.ctx)
		if err != nil {
			if s.closed.Load() || s.connGen.Load() != gen {
				return
			}
			go s.handleDisconnectError(err, gen)
			return
		}

		var payload gatewayPayload

		if typ == websocket.MessageBinary {
			var data []byte
			var err error
			switch s.compression {
			case GatewayCompressionZstdStream:
				data, err = s.decompressZstd(msg)
			case GatewayCompressionZlibStream:
				data, err = s.decompressZlib(msg)
			default:
				s.logger.Error(
					"unexpected binary gateway frame with compression disabled",
					"compression",
					s.compression,
				)
				continue
			}
			if err != nil {
				s.logger.Error(
					"payload decompression failed",
					"compression",
					s.compression,
					"error",
					err,
				)
				go s.reconnect(true, gen)
				return
			}
			if data == nil {
				// chunk was buffered, waiting for complete flush
				continue
			}
			if err := json.Unmarshal(data, &payload); err != nil {
				s.logger.Error("unmarshal compressed json error", "error", err)
				continue
			}
		} else if typ == websocket.MessageText {
			if err := json.Unmarshal(msg, &payload); err != nil {
				s.logger.Error("unmarshal text json error", "error", err)
				continue
			}
		} else {
			continue
		}

		if s.handleGatewayPayload(payload, gen) {
			return
		}
	}
}

// decompressZlib buffers binary chunks and decompresses across persistent Z_SYNC_FLUSH messages
func (s *Shard) decompressZlib(chunk []byte) ([]byte, error) {
	s.zlibMu.Lock()
	defer s.zlibMu.Unlock()

	s.zlibBuf.Write(chunk)

	// check accumulated buffer so flush suffix split across frames still matches
	bufBytes := s.zlibBuf.Bytes()
	if len(bufBytes) < 4 || string(bufBytes[len(bufBytes)-4:]) != zlibFlushSuffix {
		return nil, nil
	}

	if !s.zlibHeaderParsed {
		if len(bufBytes) < 2 {
			s.resetZlibLocked()
			return nil, errors.New("zlib stream: truncated header")
		}
		cmf, flg := bufBytes[0], bufBytes[1]
		if cmf&0x0F != 8 || (uint16(cmf)<<8|uint16(flg))%31 != 0 {
			s.resetZlibLocked()
			return nil, errors.New("zlib stream: invalid header")
		}
		hdrLen := 2
		if flg&0x20 != 0 {
			hdrLen = 6
		}
		if len(bufBytes) < hdrLen {
			s.resetZlibLocked()
			return nil, errors.New("zlib stream: truncated dict header")
		}
		_ = s.zlibBuf.Next(hdrLen)
		s.zlibHeaderParsed = true
	}

	if s.flateReader == nil {
		s.flateReader = flate.NewReader(&s.zlibBuf)
	} else if err := s.flateReader.(flate.Resetter).Reset(&s.zlibBuf, s.zlibDict); err != nil {
		s.resetZlibLocked()
		return nil, err
	}

	if len(s.zlibScratch) < 32*1024 {
		s.zlibScratch = make([]byte, 32*1024)
	}
	var out bytes.Buffer
	for {
		n, err := s.flateReader.Read(s.zlibScratch)
		if n > 0 {
			out.Write(s.zlibScratch[:n])
		}
		if err == nil {
			continue
		}
		// io.EOF marks a finalized deflate stream; ErrUnexpectedEOF with empty input marks Z_SYNC_FLUSH boundary
		if err == io.EOF || (err == io.ErrUnexpectedEOF && s.zlibBuf.Len() == 0) {
			break
		}
		s.resetZlibLocked()
		return nil, err
	}

	s.zlibBuf.Reset()
	decompressed := out.Bytes()
	const maxWindow = 32 * 1024
	if len(decompressed) >= maxWindow {
		s.zlibDict = append(s.zlibDict[:0], decompressed[len(decompressed)-maxWindow:]...)
	} else {
		keep := min(len(s.zlibDict), maxWindow-len(decompressed))
		start := len(s.zlibDict) - keep
		copy(s.zlibDict, s.zlibDict[start:])
		s.zlibDict = append(s.zlibDict[:keep], decompressed...)
	}

	return decompressed, nil
}

// chunkStreamReader feeds per-frame zstd chunks to a persistent sync zstd decoder without advertising Bytes()
type chunkStreamReader struct {
	buf []byte
	off int
}

func (r *chunkStreamReader) Set(chunk []byte) {
	r.buf = chunk
	r.off = 0
}

func (r *chunkStreamReader) Remaining() int {
	return len(r.buf) - r.off
}

func (r *chunkStreamReader) Read(p []byte) (int, error) {
	if r.off >= len(r.buf) {
		return 0, io.EOF
	}
	n := copy(p, r.buf[r.off:])
	r.off += n
	return n, nil
}

// decompressZstd decompresses a zstd-stream chunk across the persistent connection stream
func (s *Shard) decompressZstd(chunk []byte) ([]byte, error) {
	if len(chunk) == 0 {
		return nil, nil
	}

	s.zstdMu.Lock()
	defer s.zstdMu.Unlock()

	if s.zstdStream == nil {
		s.zstdStream = &chunkStreamReader{}
	}
	s.zstdStream.Set(chunk)

	if s.zstdDecoder == nil {
		dec, err := zstd.NewReader(
			s.zstdStream,
			zstd.WithDecoderLowmem(true),
			zstd.WithDecoderConcurrency(1),
		)
		if err != nil {
			return nil, err
		}
		s.zstdDecoder = dec
	}

	// 256 KiB exceeds the 128 KiB zstd max block size so each block finishes in one Read
	if cap(s.zstdScratch) < 256*1024 {
		s.zstdScratch = make([]byte, 256*1024)
	} else {
		s.zstdScratch = s.zstdScratch[:cap(s.zstdScratch)]
	}

	var out bytes.Buffer
	for {
		n, err := s.zstdDecoder.Read(s.zstdScratch)
		if n > 0 {
			out.Write(s.zstdScratch[:n])
		}
		if err != nil {
			if err == io.EOF {
				// Normal frame/stream end: keep the decoder alive for subsequent frames.
				if resetErr := s.zstdDecoder.Reset(s.zstdStream); resetErr != nil {
					s.resetZstdLocked()
					return nil, resetErr
				}
				break
			}
			s.resetZstdLocked()
			return nil, err
		}
		// In sync mode, Read decodes at most one block per call. Only stop once scratch
		// was not filled (no buffered decoded bytes remain) and input is exhausted.
		if n < len(s.zstdScratch) && s.zstdStream.Remaining() == 0 {
			break
		}
	}

	return out.Bytes(), nil
}

// isFatalCloseCode returns true if the close code is unrecoverable without configuration change.
func isFatalCloseCode(code int) bool {
	switch GatewayCloseEventCode(code) {
	case GatewayCloseEventCodeAuthenticationFailed,
		GatewayCloseEventCodeInvalidShard,
		GatewayCloseEventCodeShardingRequired,
		GatewayCloseEventCodeInvalidAPIVersion,
		GatewayCloseEventCodeInvalidIntents,
		GatewayCloseEventCodeDisallowedIntents:
		return true
	default:
		return false
	}
}

// isReidentifyCloseCode returns true if the session must be re-identified rather than resumed.
func isReidentifyCloseCode(code int) bool {
	switch GatewayCloseEventCode(code) {
	case GatewayCloseEventCodeInvalidSeq,
		GatewayCloseEventCodeSessionTimedOut:
		return true
	default:
		return false
	}
}

func (s *Shard) handleDisconnectError(err error, gen uint64) {
	if s.connGen.Load() != gen {
		return
	}

	code := int(websocket.CloseStatus(err))
	reason := ""
	if closeErr, ok := errors.AsType[websocket.CloseError](err); ok {
		reason = closeErr.Reason
	}

	s.logger.Warn(
		"gateway connection closed",
		"code", code,
		"reason", reason,
		"error", err.Error(),
	)

	if isFatalCloseCode(code) {
		s.logger.Error("fatal gateway close code received, stopping reconnects", "code", code)
		s.closed.Store(true)
		s.connGen.Add(1)
		s.connMu.Lock()
		_ = s.resetHeartbeatStopLocked(false)
		s.connMu.Unlock()
		if s.cancel != nil {
			s.cancel()
		}
		s.writeMu.Lock()
		conn := s.conn
		s.conn = nil
		s.writeMu.Unlock()
		if conn != nil {
			_ = conn.CloseNow()
		}
		return
	}

	if isReidentifyCloseCode(code) {
		s.logger.Info(
			"session invalidated by gateway, resetting session and re-identifying",
			"code",
			code,
		)
		s.reconnect(false, gen)
		return
	}

	// reconnect and attempt resume
	s.reconnect(true, gen)
}

func (s *Shard) handleGatewayPayload(payload gatewayPayload, gen uint64) (stopRead bool) {
	switch payload.Op {
	case gatewayOpcodeDispatch:
		if payload.S > 0 {
			s.seq.Store(payload.S)
		}

		switch payload.T {
		case string(GatewayEventReady):
			var ready struct {
				SessionID        string `json:"session_id"`
				ResumeGatewayURL string `json:"resume_gateway_url"`
			}
			if err := json.Unmarshal(payload.D, &ready); err != nil {
				s.logger.Error("failed to unmarshal READY payload", "error", err)
				return false
			}
			s.reconnectBackoff.Store(0)
			s.setSession(ready.SessionID, ready.ResumeGatewayURL)
			s.logger.Info("READY received from gateway")
		case string(GatewayEventResumed):
			s.reconnectBackoff.Store(0)
			s.logger.Info("RESUMED received, session replayed with 0 lost events")
		}

		// dispatch after updating session state so handlers observe current session metadata
		s.dispatcher.Dispatch(ShardID(s.shardID), payload.T, payload.D)

	case gatewayOpcodeReconnect:
		s.logger.Info("RECONNECT opcode 7 received, reconnecting immediately to resume")
		s.connMu.Lock()
		_ = s.resetHeartbeatStopLocked(false)
		s.connMu.Unlock()
		go s.reconnect(true, gen)
		return true

	case gatewayOpcodeInvalidSession:
		var resumable bool
		_ = json.Unmarshal(payload.D, &resumable)
		jitter := time.Duration(1000+rand.IntN(4000)) * time.Millisecond
		s.logger.Info("invalid session received", "resumable", resumable, "jitter", jitter.String())

		if !resumable {
			s.clearSession()
			s.seq.Store(0)
		}

		// stop heartbeating now so the heartbeat ticker cannot fire a premature reconnect during jitter
		s.connMu.Lock()
		_ = s.resetHeartbeatStopLocked(false)
		s.connMu.Unlock()

		// wait jitter then reconnect without racing readLoop disconnect recovery
		go func() {
			timer := time.NewTimer(jitter)
			defer timer.Stop()
			select {
			case <-timer.C:
				if s.connGen.Load() == gen {
					s.reconnect(resumable, gen)
				}
			case <-s.stopChan:
			case <-s.ctx.Done():
			}
		}()
		return true

	case gatewayOpcodeHello:
		var hello struct {
			HeartbeatInterval float64 `json:"heartbeat_interval"`
		}
		if err := json.Unmarshal(payload.D, &hello); err != nil {
			s.logger.Error("failed to unmarshal HELLO payload", "error", err)
			return false
		}
		interval := time.Duration(hello.HeartbeatInterval) * time.Millisecond
		if interval <= 0 {
			interval = 41250 * time.Millisecond
		}
		s.logger.Debug("HELLO received", "heartbeat_interval", interval.String())
		s.connMu.Lock()
		hbStop := s.resetHeartbeatStopLocked(true)
		s.connMu.Unlock()
		go s.startHeartbeat(interval, gen, hbStop)

		// send handshake asynchronously so rate limit wait does not block read loop
		go func() {
			if s.closed.Load() || s.connGen.Load() != gen {
				return
			}
			sessionID, _ := s.getSession()
			if sessionID != "" && s.seq.Load() > 0 {
				s.logger.Info("resuming previous session")
				if err := s.sendResume(gen); err != nil {
					if s.closed.Load() || s.connGen.Load() != gen {
						return
					}
					s.logger.Error("failed to send resume handshake", "error", err)
					s.reconnect(true, gen)
				}
			} else {
				s.logger.Debug("identifying new session")
				if err := s.sendIdentify(gen); err != nil {
					if s.closed.Load() || s.connGen.Load() != gen {
						return
					}
					s.logger.Error("failed to send identify handshake", "error", err)
					s.reconnect(false, gen)
				}
			}
		}()

	case gatewayOpcodeHeartbeatACK:
		s.lastHeartbeatACK.Store(true)
		sent := s.lastHeartbeatSent.Load()
		if sent > 0 {
			rtt := time.Since(time.Unix(0, sent)).Milliseconds()
			s.latency.Store(rtt)
			s.logger.Debug("heartbeat ACK received", "rtt_ms", rtt)
		}

	case gatewayOpcodeHeartbeat:
		// respond asynchronously so write backpressure does not stall readLoop
		go func() {
			if s.closed.Load() || s.connGen.Load() != gen {
				return
			}
			if err := s.sendHeartbeat(gen); err != nil {
				if s.closed.Load() || s.connGen.Load() != gen {
					return
				}
				s.logger.Error("immediate heartbeat send failed", "error", err)
				s.reconnect(true, gen)
			}
		}()
	}
	return false
}

// sendIdentify sends an Identify payload to Discord Gateway.
func (s *Shard) sendIdentify(gen uint64) error {
	if s.closed.Load() || s.connGen.Load() != gen {
		return nil
	}
	payload, _ := json.Marshal(map[string]any{
		"op": gatewayOpcodeIdentify,
		"d": map[string]any{
			"token": s.token,
			"properties": map[string]string{
				"os":      s.properties.OS,
				"browser": s.properties.Browser,
				"device":  s.properties.Device,
			},
			"shard":   [2]int{s.shardID, s.totalShards},
			"intents": s.intents,
		},
	})
	if s.identifyLimiter != nil {
		if bl, ok := s.identifyLimiter.(interface {
			WaitShard(ctx context.Context, shardID int) error
		}); ok {
			if err := bl.WaitShard(s.ctx, s.shardID); err != nil {
				return err
			}
		} else if err := s.identifyLimiter.Wait(s.ctx); err != nil {
			return err
		}
	}
	if s.closed.Load() || s.connGen.Load() != gen {
		return nil
	}
	return s.writeCommand(gatewayOpcodeIdentify, payload)
}

// sendResume sends a Resume payload to Discord Gateway
func (s *Shard) sendResume(gen uint64) error {
	if s.closed.Load() || s.connGen.Load() != gen {
		return nil
	}
	sessionID, _ := s.getSession()
	payload, _ := json.Marshal(map[string]any{
		"op": gatewayOpcodeResume,
		"d": map[string]any{
			"token":      s.token,
			"session_id": sessionID,
			"seq":        s.seq.Load(),
		},
	})
	if s.closed.Load() || s.connGen.Load() != gen {
		return nil
	}
	return s.writeCommand(gatewayOpcodeResume, payload)
}

// sendHeartbeat sends a Heartbeat payload to Discord Gateway.
func (s *Shard) sendHeartbeat(gen uint64) error {
	if s.closed.Load() || s.connGen.Load() != gen {
		return nil
	}
	seq := s.seq.Load()
	var d any
	if seq > 0 {
		d = seq
	}
	payload, _ := json.Marshal(map[string]any{
		"op": gatewayOpcodeHeartbeat,
		"d":  d,
	})
	if s.closed.Load() || s.connGen.Load() != gen {
		return nil
	}
	return s.writeMessage(payload)
}

// startHeartbeat begins sending heartbeats at the given interval.
func (s *Shard) startHeartbeat(interval time.Duration, gen uint64, stopCh chan struct{}) {
	jitter := time.Duration(rand.Float64() * float64(interval))
	timer := time.NewTimer(jitter)
	select {
	case <-timer.C:
	case <-stopCh:
		timer.Stop()
		return
	case <-s.stopChan:
		timer.Stop()
		return
	case <-s.ctx.Done():
		timer.Stop()
		return
	}

	if s.closed.Load() || s.connGen.Load() != gen {
		return
	}
	s.lastHeartbeatACK.Store(false)
	s.lastHeartbeatSent.Store(time.Now().UnixNano())
	if err := s.sendHeartbeat(gen); err != nil {
		if s.closed.Load() || s.connGen.Load() != gen {
			return
		}
		s.logger.Error("first heartbeat send failed, reconnecting", "error", err)
		go s.reconnect(true, gen)
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-s.stopChan:
			return
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			if s.closed.Load() || s.connGen.Load() != gen {
				return
			}

			if !s.lastHeartbeatACK.Load() {
				s.logger.Warn(
					"heartbeat ACK not received before next interval (zombie connection), reconnecting to resume",
				)
				go s.reconnect(true, gen)
				return
			}

			s.lastHeartbeatACK.Store(false)
			s.lastHeartbeatSent.Store(time.Now().UnixNano())

			if err := s.sendHeartbeat(gen); err != nil {
				if s.closed.Load() || s.connGen.Load() != gen {
					return
				}
				s.logger.Error("heartbeat send failed, reconnecting", "error", err)
				go s.reconnect(true, gen)
				return
			}
		}
	}
}

// reconnect closes the current connection and attempts to reconnect with fast retry & exponential backoff.
func (s *Shard) reconnect(canResume bool, expectedGen uint64) {
	if s.closed.Load() || s.connGen.Load() != expectedGen {
		return
	}
	if !s.reconnecting.CompareAndSwap(false, true) {
		return
	}
	defer s.reconnecting.Store(false)

	if s.closed.Load() || s.connGen.Load() != expectedGen {
		return
	}

	if !canResume {
		s.clearSession()
		s.seq.Store(0)
	}

	s.connMu.Lock()
	_ = s.resetHeartbeatStopLocked(false)
	s.connMu.Unlock()

	s.writeMu.Lock()
	if s.conn != nil {
		_ = s.conn.CloseNow()
		s.conn = nil
	}
	s.writeMu.Unlock()

	const minBackoff = 250 * time.Millisecond
	const maxBackoff = 60 * time.Second
	backoff := time.Duration(s.reconnectBackoff.Load())
	if backoff <= 0 {
		backoff = minBackoff
	}
	resumeDialFailures := 0

	for {
		if s.closed.Load() {
			return
		}
		jitterRange := max(int64(backoff/4), 1)
		sleepDelay := backoff*3/4 + time.Duration(rand.Int64N(jitterRange))
		s.logger.Info("attempting to reconnect", "backoff", sleepDelay.String())
		timer := time.NewTimer(sleepDelay)
		select {
		case <-timer.C:
		case <-s.stopChan:
			timer.Stop()
			return
		case <-s.ctx.Done():
			timer.Stop()
			return
		}

		hadResumeURL := s.ResumeURL() != ""
		ctx, cancel := context.WithTimeout(s.ctx, 20*time.Second)
		err := s.connect(ctx)
		cancel()

		if err == nil {
			// Advance backoff until READY/RESUMED confirms a healthy session.
			s.reconnectBackoff.Store(int64(min(backoff*2, maxBackoff)))
			s.logger.Info("reconnected to gateway successfully")
			return
		}

		if hadResumeURL {
			resumeDialFailures++
			// fall back to base gateway url if the resume endpoint stays unreachable
			if resumeDialFailures >= 2 {
				s.logger.Warn(
					"resume gateway url unreachable, clearing session for base gateway fallback",
				)
				s.clearSession()
				s.seq.Store(0)
			}
		}

		s.logger.Error("reconnect attempt failed", "error", err)
		backoff = min(backoff*2, maxBackoff)
		s.reconnectBackoff.Store(int64(backoff))
	}
}

// UpdatePresence sends an Opcode 3 Presence Update to Discord Gateway.
func (s *Shard) UpdatePresence(presence GatewayPresenceUpdate) error {
	if !s.IsConnected() {
		return errors.New("shard: connection is nil or closed")
	}
	payload, err := json.Marshal(map[string]any{
		"op": gatewayOpcodePresenceUpdate,
		"d":  presence,
	})
	if err != nil {
		return err
	}
	if s.presenceLimiter != nil {
		for {
			if err := s.presenceLimiter.Add(1); err == nil {
				break
			}
			wait := time.Until(s.presenceLimiter.Reset())
			if wait <= 0 {
				continue
			}
			if err := s.waitRateLimitDelay(wait); err != nil {
				return err
			}
		}
	}
	return s.writeCommand(gatewayOpcodePresenceUpdate, payload)
}

// UpdateVoiceState sends an Opcode 4 Voice State Update to Discord Gateway.
func (s *Shard) UpdateVoiceState(
	guildID Snowflake,
	channelID *Snowflake,
	selfMute, selfDeaf bool,
) error {
	payload, err := json.Marshal(map[string]any{
		"op": gatewayOpcodeVoiceStateUpdate,
		"d": GatewayVoiceStateUpdate{
			GuildID:   guildID,
			ChannelID: channelID,
			SelfMute:  selfMute,
			SelfDeaf:  selfDeaf,
		},
	})
	if err != nil {
		return err
	}
	return s.writeCommand(gatewayOpcodeVoiceStateUpdate, payload)
}

// RequestGuildMembers sends an Opcode 8 Request Guild Members payload to Discord Gateway.
func (s *Shard) RequestGuildMembers(opts RequestGuildMembersOptions) error {
	payload, err := json.Marshal(map[string]any{
		"op": gatewayOpcodeRequestGuildMembers,
		"d":  opts,
	})
	if err != nil {
		return err
	}
	return s.writeCommand(gatewayOpcodeRequestGuildMembers, payload)
}

// RequestSoundboardSounds sends an Opcode 31 Request Soundboard Sounds payload to Discord Gateway.
func (s *Shard) RequestSoundboardSounds(guildIDs []Snowflake) error {
	payload, err := json.Marshal(map[string]any{
		"op": gatewayOpcodeRequestSoundboardSounds,
		"d": RequestSoundboardSoundsOptions{
			GuildIDs: guildIDs,
		},
	})
	if err != nil {
		return err
	}
	return s.writeCommand(gatewayOpcodeRequestSoundboardSounds, payload)
}

// RequestChannelInfo sends an Opcode 43 Request Channel Info payload to Discord Gateway.
func (s *Shard) RequestChannelInfo(opts RequestChannelInfoOptions) error {
	payload, err := json.Marshal(map[string]any{
		"op": gatewayOpcodeRequestChannelInfo,
		"d":  opts,
	})
	if err != nil {
		return err
	}
	return s.writeCommand(gatewayOpcodeRequestChannelInfo, payload)
}

// ShardID returns the zero-based shard ID.
func (s *Shard) ShardID() int {
	return s.shardID
}

// ID returns the zero-based shard ID (alias for ShardID).
func (s *Shard) ID() int {
	return s.shardID
}

// TotalShards returns the total number of shards configured for this shard.
func (s *Shard) TotalShards() int {
	return s.totalShards
}

// SessionID returns the current Gateway session ID.
func (s *Shard) SessionID() string {
	s.sessionMu.RLock()
	defer s.sessionMu.RUnlock()
	return s.sessionID
}

// ResumeURL returns the gateway resume URL provided by Discord in the READY event.
func (s *Shard) ResumeURL() string {
	s.sessionMu.RLock()
	defer s.sessionMu.RUnlock()
	return s.resumeURL
}

// Sequence returns the last sequence number received from Discord Gateway.
func (s *Shard) Sequence() int64 {
	return s.seq.Load()
}

// IsConnected returns true if the WebSocket connection is active and open.
func (s *Shard) IsConnected() bool {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.conn != nil && !s.closed.Load()
}

// Latency returns the current heartbeat round-trip latency as a time.Duration.
func (s *Shard) Latency() time.Duration {
	return time.Duration(s.latency.Load()) * time.Millisecond
}

// LatencyMillis returns the current heartbeat latency in milliseconds.
func (s *Shard) LatencyMillis() int64 {
	return s.latency.Load()
}

// Send sends a custom Gateway payload with opcode and data on this shard.
func (s *Shard) Send(op int, data any) error {
	payload, err := json.Marshal(map[string]any{
		"op": op,
		"d":  data,
	})
	if err != nil {
		return err
	}
	return s.writeCommand(gatewayOpcode(op), payload)
}

// Context returns the shard's internal lifecycle context.
func (s *Shard) Context() context.Context {
	return s.ctx
}

// Shutdown cleanly closes the shard's websocket connection.
func (s *Shard) Shutdown() error {
	s.shutdownOnce.Do(func() {
		s.closed.Store(true)
		if s.cancel != nil {
			s.cancel()
		}
		if s.stopChan != nil {
			close(s.stopChan)
		}
		s.connMu.Lock()
		_ = s.resetHeartbeatStopLocked(false)
		s.connMu.Unlock()

		s.zlibMu.Lock()
		s.resetZlibLocked()
		s.zlibMu.Unlock()

		s.zstdMu.Lock()
		s.resetZstdLocked()
		s.zstdMu.Unlock()

		s.writeMu.Lock()
		conn := s.conn
		s.conn = nil
		if conn != nil {
			s.logger.Info("shutting down shard connection")
			_ = conn.Close(websocket.StatusNormalClosure, "shutting down")
			_ = conn.CloseNow()
		}
		s.writeMu.Unlock()
	})
	return nil
}
