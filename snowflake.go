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
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

/***********************
 * Constants & Types   *
 ***********************/

// Discord epoch start time: January 1, 2015 UTC
const discordEpoch = 1420070400000

/***********************
 *     Snowflake       *
 ***********************/

// Snowflake is a Discord unique identifier.
type Snowflake uint64

var (
	_ json.Marshaler   = (*Snowflake)(nil)
	_ json.Unmarshaler = (*Snowflake)(nil)
)

func (s *Snowflake) UnmarshalJSON(buf []byte) error {
	if bytes.Equal(buf, []byte("null")) {
		*s = 0
		return nil
	}

	if len(buf) < 2 || buf[0] != '"' || buf[len(buf)-1] != '"' {
		return fmt.Errorf("invalid snowflake: expected quoted string, got %q", string(buf))
	}

	str, err := strconv.Unquote(string(buf))
	if err != nil {
		return err
	}

	id, err := strconv.ParseUint(str, 10, 64)
	if err != nil {
		return err
	}

	*s = Snowflake(id)
	return nil
}

func (s Snowflake) MarshalJSON() ([]byte, error) {
	return []byte(`"` + strconv.FormatUint(uint64(s), 10) + `"`), nil
}

// UnSet returns true if the Snowflake is zero (unset).
func (s Snowflake) UnSet() bool {
	return s == 0
}

// String returns the Snowflake as string.
func (s Snowflake) String() string {
	return strconv.FormatUint(uint64(s), 10)
}

// Timestamp returns the creation time of the snowflake as time.Time.
// Returns the zero time if the snowflake is unset (0).
func (s Snowflake) Timestamp() time.Time {
	if s == 0 {
		return time.Time{}
	}
	ms := (uint64(s) >> 22) + discordEpoch
	return time.UnixMilli(int64(ms))
}

// WorkerID extracts the internal Discord worker ID from the snowflake.
func (s Snowflake) WorkerID() uint64 {
	return (uint64(s) & 0x3E0000) >> 17
}

// ProcessID extracts the internal Discord process ID from the snowflake.
func (s Snowflake) ProcessID() uint64 {
	return (uint64(s) & 0x1F000) >> 12
}

// Sequence extracts the sequence number (increment part) of the snowflake.
func (s Snowflake) Sequence() uint64 {
	return uint64(s) & 0xFFF
}

// GuildShardID calculates the shard ID for a guild snowflake given the total number of shards.
//
// Formula: (guild_id >> 22) % num_shards
// Reference: https://discord.com/developers/docs/events/gateway#sharding-sharding-formula
func GuildShardID(guildID Snowflake, totalShards int) int {
	if totalShards <= 1 {
		return 0
	}
	return int((uint64(guildID) >> 22) % uint64(totalShards))
}

// GuildShardID returns the shard ID for this guild Snowflake given the total number of shards.
func (s Snowflake) GuildShardID(totalShards int) int {
	return GuildShardID(s, totalShards)
}

/***********************
 * Utilities           *
 ***********************/

// ParseSnowflake parses a string into a Snowflake.
func ParseSnowflake(id string) (Snowflake, error) {
	v, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid snowflake: %w", err)
	}
	return Snowflake(v), nil
}

// ParseAppIDFromToken extracts and decodes the application ID snowflake from a Discord token.
func ParseAppIDFromToken(token string) (Snowflake, error) {
	token = strings.TrimSpace(token)
	if len(token) >= 4 && strings.EqualFold(token[:4], "Bot ") {
		token = strings.TrimSpace(token[4:])
	} else if len(token) >= 7 && strings.EqualFold(token[:7], "Bearer ") {
		token = strings.TrimSpace(token[7:])
	}

	parts := strings.Split(token, ".")
	if len(parts) < 2 || parts[0] == "" {
		return 0, fmt.Errorf("invalid token format")
	}

	part := parts[0]
	decoded, err := base64.RawStdEncoding.DecodeString(part)
	if err != nil {
		decoded, err = base64.StdEncoding.DecodeString(part)
	}
	if err != nil {
		decoded, err = base64.RawURLEncoding.DecodeString(part)
	}
	if err != nil {
		decoded, err = base64.URLEncoding.DecodeString(part)
	}
	if err != nil {
		return 0, fmt.Errorf("failed to decode token ID component: %w", err)
	}

	return ParseSnowflake(string(decoded))
}

// TokenAppID is an alias for ParseAppIDFromToken.
func TokenAppID(token string) (Snowflake, error) {
	return ParseAppIDFromToken(token)
}
