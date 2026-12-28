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
	"encoding/json"
)

// AuditLogEvent represents the type of action that triggered an audit log entry.
//
// Reference: https://discord.com/developers/docs/resources/audit-log#audit-log-entry-object-audit-log-events
type AuditLogEvent int

const (
	AuditLogEventGuildUpdate                        AuditLogEvent = 1
	AuditLogEventChannelCreate                      AuditLogEvent = 10
	AuditLogEventChannelUpdate                      AuditLogEvent = 11
	AuditLogEventChannelDelete                      AuditLogEvent = 12
	AuditLogEventChannelOverwriteCreate             AuditLogEvent = 13
	AuditLogEventChannelOverwriteUpdate             AuditLogEvent = 14
	AuditLogEventChannelOverwriteDelete             AuditLogEvent = 15
	AuditLogEventMemberKick                         AuditLogEvent = 20
	AuditLogEventMemberPrune                        AuditLogEvent = 21
	AuditLogEventMemberBanAdd                       AuditLogEvent = 22
	AuditLogEventMemberBanRemove                    AuditLogEvent = 23
	AuditLogEventMemberUpdate                       AuditLogEvent = 24
	AuditLogEventMemberRoleUpdate                   AuditLogEvent = 25
	AuditLogEventMemberMove                         AuditLogEvent = 26
	AuditLogEventMemberDisconnect                   AuditLogEvent = 27
	AuditLogEventBotAdd                             AuditLogEvent = 28
	AuditLogEventRoleCreate                         AuditLogEvent = 30
	AuditLogEventRoleUpdate                         AuditLogEvent = 31
	AuditLogEventRoleDelete                         AuditLogEvent = 32
	AuditLogEventInviteCreate                       AuditLogEvent = 40
	AuditLogEventInviteUpdate                       AuditLogEvent = 41
	AuditLogEventInviteDelete                       AuditLogEvent = 42
	AuditLogEventWebhookCreate                      AuditLogEvent = 50
	AuditLogEventWebhookUpdate                      AuditLogEvent = 51
	AuditLogEventWebhookDelete                      AuditLogEvent = 52
	AuditLogEventEmojiCreate                        AuditLogEvent = 60
	AuditLogEventEmojiUpdate                        AuditLogEvent = 61
	AuditLogEventEmojiDelete                        AuditLogEvent = 62
	AuditLogEventMessageDelete                      AuditLogEvent = 72
	AuditLogEventMessageBulkDelete                  AuditLogEvent = 73
	AuditLogEventMessagePin                         AuditLogEvent = 74
	AuditLogEventMessageUnpin                       AuditLogEvent = 75
	AuditLogEventIntegrationCreate                  AuditLogEvent = 80
	AuditLogEventIntegrationUpdate                  AuditLogEvent = 81
	AuditLogEventIntegrationDelete                  AuditLogEvent = 82
	AuditLogEventStageInstanceCreate                AuditLogEvent = 83
	AuditLogEventStageInstanceUpdate                AuditLogEvent = 84
	AuditLogEventStageInstanceDelete                AuditLogEvent = 85
	AuditLogEventStickerCreate                      AuditLogEvent = 90
	AuditLogEventStickerUpdate                      AuditLogEvent = 91
	AuditLogEventStickerDelete                      AuditLogEvent = 92
	AuditLogEventGuildScheduledEventCreate          AuditLogEvent = 100
	AuditLogEventGuildScheduledEventUpdate          AuditLogEvent = 101
	AuditLogEventGuildScheduledEventDelete          AuditLogEvent = 102
	AuditLogEventThreadCreate                       AuditLogEvent = 110
	AuditLogEventThreadUpdate                       AuditLogEvent = 111
	AuditLogEventThreadDelete                       AuditLogEvent = 112
	AuditLogEventApplicationCommandPermissionUpdate AuditLogEvent = 121
	AuditLogEventSoundboardSoundCreate              AuditLogEvent = 130
	AuditLogEventSoundboardSoundUpdate              AuditLogEvent = 131
	AuditLogEventSoundboardSoundDelete              AuditLogEvent = 132
	AuditLogEventAutoModerationRuleCreate           AuditLogEvent = 140
	AuditLogEventAutoModerationRuleUpdate           AuditLogEvent = 141
	AuditLogEventAutoModerationRuleDelete           AuditLogEvent = 142
	AuditLogEventAutoModerationBlockMessage         AuditLogEvent = 143
	AuditLogEventAutoModerationFlagToChannel        AuditLogEvent = 144
	AuditLogEventAutoModerationUserCommunicationDis AuditLogEvent = 145
	AuditLogEventCreatorMonetizationRequestCreated  AuditLogEvent = 150
	AuditLogEventCreatorMonetizationTermsAccepted   AuditLogEvent = 151
	AuditLogEventOnboardingPromptCreate             AuditLogEvent = 163
	AuditLogEventOnboardingPromptUpdate             AuditLogEvent = 164
	AuditLogEventOnboardingPromptDelete             AuditLogEvent = 165
	AuditLogEventOnboardingCreate                   AuditLogEvent = 166
	AuditLogEventOnboardingUpdate                   AuditLogEvent = 167
	AuditLogEventHomeSettingsCreate                 AuditLogEvent = 190
	AuditLogEventHomeSettingsUpdate                 AuditLogEvent = 191
	AuditLogEventVoiceChannelStatusCreate           AuditLogEvent = 192
	AuditLogEventVoiceChannelStatusDelete           AuditLogEvent = 193
)

// Is returns true if this AuditLogEvent matches the provided one.
func (v AuditLogEvent) Is(other AuditLogEvent) bool {
	return v == other
}

// AuditLogChangeKey identifies the changed field name in an AuditLogChange.
//
// Because OldValue and NewValue have Go type any and are decoded directly by
// encoding/json, numbers decode as float64 (not int), strings and Snowflakes
// decode as string, booleans decode as bool, JSON arrays decode as []any,
// JSON objects decode as map[string]any, and added or cleared sides are nil.
//
// Reference: https://discord.com/developers/docs/resources/audit-log#audit-log-change-object-audit-log-change-key
type AuditLogChangeKey string

const (
	// AuditLogChangeKeyName is sent when an entity name changes (guild, channel, role, webhook, emoji, sticker, scheduled event, soundboard, or automod rule).
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyName AuditLogChangeKey = "name"

	// AuditLogChangeKeyDescription is sent when a description changes (guild, sticker, or scheduled event).
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyDescription AuditLogChangeKey = "description"

	// AuditLogChangeKeyIconHash is sent when a guild or role icon hash changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyIconHash AuditLogChangeKey = "icon_hash"

	// AuditLogChangeKeySplashHash is sent when a guild invite splash artwork hash changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeySplashHash AuditLogChangeKey = "splash_hash"

	// AuditLogChangeKeyDiscoverySplashHash is sent when a guild discovery splash artwork hash changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyDiscoverySplashHash AuditLogChangeKey = "discovery_splash_hash"

	// AuditLogChangeKeyBannerHash is sent when a guild banner hash changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyBannerHash AuditLogChangeKey = "banner_hash"

	// AuditLogChangeKeyOwnerID is sent when guild ownership transfers to another user.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyOwnerID AuditLogChangeKey = "owner_id"

	// AuditLogChangeKeyRegion is sent when a guild or channel voice region changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyRegion AuditLogChangeKey = "region"

	// AuditLogChangeKeyPreferredLocale is sent when a community guild's preferred locale changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyPreferredLocale AuditLogChangeKey = "preferred_locale"

	// AuditLogChangeKeyAFKChannelID is sent when a guild's AFK voice channel changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyAFKChannelID AuditLogChangeKey = "afk_channel_id"

	// AuditLogChangeKeyAFKTimeout is sent when a guild's AFK timeout duration (in seconds) changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyAFKTimeout AuditLogChangeKey = "afk_timeout"

	// AuditLogChangeKeyRulesChannelID is sent when a community guild's rules channel changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyRulesChannelID AuditLogChangeKey = "rules_channel_id"

	// AuditLogChangeKeyPublicUpdatesChannelID is sent when a community guild's updates channel changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyPublicUpdatesChannelID AuditLogChangeKey = "public_updates_channel_id"

	// AuditLogChangeKeySafetyAlertsChannelID is sent when a guild's safety alerts channel changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeySafetyAlertsChannelID AuditLogChangeKey = "safety_alerts_channel_id"

	// AuditLogChangeKeyMFALevel is sent when a guild's two-factor authentication moderation level changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyMFALevel AuditLogChangeKey = "mfa_level"

	// AuditLogChangeKeyVerificationLevel is sent when a guild's verification level changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyVerificationLevel AuditLogChangeKey = "verification_level"

	// AuditLogChangeKeyExplicitContentFilter is sent when a guild's explicit content filter level changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyExplicitContentFilter AuditLogChangeKey = "explicit_content_filter"

	// AuditLogChangeKeyDefaultMessageNotifications is sent when default notification settings change.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyDefaultMessageNotifications AuditLogChangeKey = "default_message_notifications"

	// AuditLogChangeKeyVanityURLCode is sent when a guild's vanity invite slug changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyVanityURLCode AuditLogChangeKey = "vanity_url_code"

	// AuditLogChangeKeyPruneDeleteDays is sent when member prune inactivity days change.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyPruneDeleteDays AuditLogChangeKey = "prune_delete_days"

	// AuditLogChangeKeyWidgetEnabled is sent when the guild server widget is enabled or disabled.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyWidgetEnabled AuditLogChangeKey = "widget_enabled"

	// AuditLogChangeKeyWidgetChannelID is sent when the guild server widget invite channel changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyWidgetChannelID AuditLogChangeKey = "widget_channel_id"

	// AuditLogChangeKeySystemChannelID is sent when the guild system messages channel changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeySystemChannelID AuditLogChangeKey = "system_channel_id"

	// AuditLogChangeKeySystemChannelFlags is sent when guild system channel suppression flags change.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeySystemChannelFlags AuditLogChangeKey = "system_channel_flags"

	// AuditLogChangeKeyPremiumProgressBarEnabled is sent when the guild boost progress bar setting changes.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyPremiumProgressBarEnabled AuditLogChangeKey = "premium_progress_bar_enabled"

	// AuditLogChangeKeyPosition is sent when a channel or role sorting position changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyPosition AuditLogChangeKey = "position"

	// AuditLogChangeKeyTopic is sent when a channel or stage instance topic changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyTopic AuditLogChangeKey = "topic"

	// AuditLogChangeKeyBitrate is sent when a voice or stage channel bitrate changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyBitrate AuditLogChangeKey = "bitrate"

	// AuditLogChangeKeyPermissionOverwrites is sent when channel permission overwrites change.
	//
	// OldValue / NewValue types:
	//   - Go: []any (elements are map[string]any representing PermissionOverwrite objects)
	//   - Discord: array of PermissionOverwrite objects
	AuditLogChangeKeyPermissionOverwrites AuditLogChangeKey = "permission_overwrites"

	// AuditLogChangeKeyNSFW is sent when a channel's age-restriction toggle changes.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyNSFW AuditLogChangeKey = "nsfw"

	// AuditLogChangeKeyApplicationID is sent when an associated application ID changes on a channel, webhook, or integration.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyApplicationID AuditLogChangeKey = "application_id"

	// AuditLogChangeKeyRateLimitPerUser is sent when channel slowmode delay (in seconds) changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyRateLimitPerUser AuditLogChangeKey = "rate_limit_per_user"

	// AuditLogChangeKeyPermissions is sent when a role's serialized permission bitfield changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (bitfield formatted as JSON string)
	//   - Discord: string
	AuditLogChangeKeyPermissions AuditLogChangeKey = "permissions"

	// AuditLogChangeKeyColor is sent when a role color changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyColor AuditLogChangeKey = "color"

	// AuditLogChangeKeyHoist is sent when a role's sidebar hoist setting changes.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyHoist AuditLogChangeKey = "hoist"

	// AuditLogChangeKeyMentionable is sent when a role's mentionable setting changes.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyMentionable AuditLogChangeKey = "mentionable"

	// AuditLogChangeKeyAllow is sent when allowed permissions in a channel permission overwrite change.
	//
	// OldValue / NewValue types:
	//   - Go: string (bitfield formatted as JSON string)
	//   - Discord: string
	AuditLogChangeKeyAllow AuditLogChangeKey = "allow"

	// AuditLogChangeKeyDeny is sent when denied permissions in a channel permission overwrite change.
	//
	// OldValue / NewValue types:
	//   - Go: string (bitfield formatted as JSON string)
	//   - Discord: string
	AuditLogChangeKeyDeny AuditLogChangeKey = "deny"

	// AuditLogChangeKeyUserLimit is sent when a voice or stage channel user limit changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyUserLimit AuditLogChangeKey = "user_limit"

	// AuditLogChangeKeyRTCRegion is sent when a voice or stage channel RTC region override changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyRTCRegion AuditLogChangeKey = "rtc_region"

	// AuditLogChangeKeyVideoQualityMode is sent when a voice channel video quality mode changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyVideoQualityMode AuditLogChangeKey = "video_quality_mode"

	// AuditLogChangeKeyAutoArchiveDuration is sent when a thread's auto-archive duration (in minutes) changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyAutoArchiveDuration AuditLogChangeKey = "auto_archive_duration"

	// AuditLogChangeKeyDefaultAutoArchiveDuration is sent when a channel's default thread auto-archive duration changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyDefaultAutoArchiveDuration AuditLogChangeKey = "default_auto_archive_duration"

	// AuditLogChangeKeyDefaultThreadRateLimitPerUser is sent when default slowmode for new threads changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyDefaultThreadRateLimitPerUser AuditLogChangeKey = "default_thread_rate_limit_per_user"

	// AuditLogChangeKeyArchived is sent when a thread's archived state changes.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyArchived AuditLogChangeKey = "archived"

	// AuditLogChangeKeyLocked is sent when a thread's locked state changes.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyLocked AuditLogChangeKey = "locked"

	// AuditLogChangeKeyInvitable is sent when whether non-moderators can invite users to a private thread changes.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyInvitable AuditLogChangeKey = "invitable"

	// AuditLogChangeKeyParentID is sent when a channel's category or a thread's parent channel changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyParentID AuditLogChangeKey = "parent_id"

	// AuditLogChangeKeyFlags is sent when entity flags change (channel, member, etc.).
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyFlags AuditLogChangeKey = "flags"

	// AuditLogChangeKeyAvailableTags is sent when available tags on a forum or media channel change.
	//
	// OldValue / NewValue types:
	//   - Go: []any (elements are map[string]any representing ForumTag objects)
	//   - Discord: array of ForumTag objects
	AuditLogChangeKeyAvailableTags AuditLogChangeKey = "available_tags"

	// AuditLogChangeKeyAppliedTags is sent when applied tag IDs on a forum thread change.
	//
	// OldValue / NewValue types:
	//   - Go: []any (elements are string snowflakes)
	//   - Discord: array of snowflakes
	AuditLogChangeKeyAppliedTags AuditLogChangeKey = "applied_tags"

	// AuditLogChangeKeyDefaultReactionEmoji is sent when a forum or media channel's default reaction emoji changes.
	//
	// OldValue / NewValue types:
	//   - Go: map[string]any (emoji_id and/or emoji_name fields)
	//   - Discord: DefaultReaction object
	AuditLogChangeKeyDefaultReactionEmoji AuditLogChangeKey = "default_reaction_emoji"

	// AuditLogChangeKeyDefaultSortOrder is sent when a forum or media channel's default sort order changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyDefaultSortOrder AuditLogChangeKey = "default_sort_order"

	// AuditLogChangeKeyDefaultForumLayout is sent when a forum channel's default layout view changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyDefaultForumLayout AuditLogChangeKey = "default_forum_layout"

	// AuditLogChangeKeyAdd is sent when roles are added to a guild member.
	//
	// OldValue / NewValue types:
	//   - Go: []any (elements are map[string]any with "id" and "name" string fields; typically only NewValue is set)
	//   - Discord: array of partial Role objects
	AuditLogChangeKeyAdd AuditLogChangeKey = "$add"

	// AuditLogChangeKeyRemove is sent when roles are removed from a guild member.
	//
	// OldValue / NewValue types:
	//   - Go: []any (elements are map[string]any with "id" and "name" string fields; typically only NewValue is set)
	//   - Discord: array of partial Role objects
	AuditLogChangeKeyRemove AuditLogChangeKey = "$remove"

	// AuditLogChangeKeyNick is sent when a member's guild nickname changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyNick AuditLogChangeKey = "nick"

	// AuditLogChangeKeyDeaf is sent when a member is server-deafened or undeafened.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyDeaf AuditLogChangeKey = "deaf"

	// AuditLogChangeKeyMute is sent when a member is server-muted or unmuted.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyMute AuditLogChangeKey = "mute"

	// AuditLogChangeKeyAvatarHash is sent when a webhook or user avatar hash changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyAvatarHash AuditLogChangeKey = "avatar_hash"

	// AuditLogChangeKeyCommunicationDisabledUntil is sent when a member timeout is set, updated, or cleared.
	//
	// OldValue / NewValue types:
	//   - Go: string (ISO8601 timestamp)
	//   - Discord: ISO8601 timestamp
	AuditLogChangeKeyCommunicationDisabledUntil AuditLogChangeKey = "communication_disabled_until"

	// AuditLogChangeKeyUnicodeEmoji is sent when a role's unicode emoji icon changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyUnicodeEmoji AuditLogChangeKey = "unicode_emoji"

	// AuditLogChangeKeyTags is sent when a sticker's related emoji tags change.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyTags AuditLogChangeKey = "tags"

	// AuditLogChangeKeyCode is sent when an invite code changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyCode AuditLogChangeKey = "code"

	// AuditLogChangeKeyChannelID is sent when a channel reference changes (invite, webhook, stage instance, scheduled event, etc.).
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyChannelID AuditLogChangeKey = "channel_id"

	// AuditLogChangeKeyInviterID is sent for an invite creator user ID.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyInviterID AuditLogChangeKey = "inviter_id"

	// AuditLogChangeKeyMaxUses is sent when an invite's maximum uses limit changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyMaxUses AuditLogChangeKey = "max_uses"

	// AuditLogChangeKeyUses is sent when an invite's usage count is recorded.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyUses AuditLogChangeKey = "uses"

	// AuditLogChangeKeyMaxAge is sent when an invite's expiration duration (in seconds) changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyMaxAge AuditLogChangeKey = "max_age"

	// AuditLogChangeKeyTemporary is sent when an invite's temporary membership setting changes.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyTemporary AuditLogChangeKey = "temporary"

	// AuditLogChangeKeyEnableEmoticons is sent when an integration's emoticon syncing setting changes.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyEnableEmoticons AuditLogChangeKey = "enable_emoticons"

	// AuditLogChangeKeyExpireBehavior is sent when an integration's subscription expiry behavior changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyExpireBehavior AuditLogChangeKey = "expire_behavior"

	// AuditLogChangeKeyExpireGracePeriod is sent when an integration's expiration grace period (in days) changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyExpireGracePeriod AuditLogChangeKey = "expire_grace_period"

	// AuditLogChangeKeyAvailable is sent when an emoji, sticker, or soundboard sound availability changes.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyAvailable AuditLogChangeKey = "available"

	// AuditLogChangeKeyAsset is sent for a sticker asset hash.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyAsset AuditLogChangeKey = "asset"

	// AuditLogChangeKeyFormatType is sent for a sticker's format type (PNG, APNG, LOTTIE, GIF).
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyFormatType AuditLogChangeKey = "format_type"

	// AuditLogChangeKeySoundID is sent for a soundboard sound's ID.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeySoundID AuditLogChangeKey = "sound_id"

	// AuditLogChangeKeyVolume is sent when a soundboard sound's volume level changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: float64 (number between 0 and 1)
	AuditLogChangeKeyVolume AuditLogChangeKey = "volume"

	// AuditLogChangeKeyEmojiID is sent when a soundboard sound's custom emoji ID changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyEmojiID AuditLogChangeKey = "emoji_id"

	// AuditLogChangeKeyEmojiName is sent when an emoji or soundboard emoji name changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyEmojiName AuditLogChangeKey = "emoji_name"

	// AuditLogChangeKeyStatus is sent when a guild scheduled event's status changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyStatus AuditLogChangeKey = "status"

	// AuditLogChangeKeyScheduledStartTime is sent when a guild scheduled event's start time changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (ISO8601 timestamp)
	//   - Discord: ISO8601 timestamp
	AuditLogChangeKeyScheduledStartTime AuditLogChangeKey = "scheduled_start_time"

	// AuditLogChangeKeyScheduledEndTime is sent when a guild scheduled event's end time changes.
	//
	// OldValue / NewValue types:
	//   - Go: string (ISO8601 timestamp)
	//   - Discord: ISO8601 timestamp
	AuditLogChangeKeyScheduledEndTime AuditLogChangeKey = "scheduled_end_time"

	// AuditLogChangeKeyEntityType is sent when a guild scheduled event's entity type changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyEntityType AuditLogChangeKey = "entity_type"

	// AuditLogChangeKeyLocation is sent when a scheduled event's external location changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyLocation AuditLogChangeKey = "location"

	// AuditLogChangeKeyImageHash is sent when a scheduled event's cover image hash changes.
	//
	// OldValue / NewValue types:
	//   - Go: string
	//   - Discord: string
	AuditLogChangeKeyImageHash AuditLogChangeKey = "image_hash"

	// AuditLogChangeKeyPrivacyLevel is sent when a stage instance or scheduled event's privacy level changes.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyPrivacyLevel AuditLogChangeKey = "privacy_level"

	// AuditLogChangeKeyTriggerType is sent for an Auto Moderation rule's trigger type.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyTriggerType AuditLogChangeKey = "trigger_type"

	// AuditLogChangeKeyTriggerMetadata is sent when an Auto Moderation rule's trigger metadata changes.
	//
	// OldValue / NewValue types:
	//   - Go: map[string]any
	//   - Discord: AutoModerationTriggerMetadata object
	AuditLogChangeKeyTriggerMetadata AuditLogChangeKey = "trigger_metadata"

	// AuditLogChangeKeyEventType is sent for an Auto Moderation rule's event type.
	//
	// OldValue / NewValue types:
	//   - Go: float64
	//   - Discord: integer
	AuditLogChangeKeyEventType AuditLogChangeKey = "event_type"

	// AuditLogChangeKeyActions is sent when an Auto Moderation rule's action list changes.
	//
	// OldValue / NewValue types:
	//   - Go: []any (elements are map[string]any representing AutoModerationAction objects)
	//   - Discord: array of AutoModerationAction objects
	AuditLogChangeKeyActions AuditLogChangeKey = "actions"

	// AuditLogChangeKeyEnabled is sent when an Auto Moderation rule or onboarding state is toggled.
	//
	// OldValue / NewValue types:
	//   - Go: bool
	//   - Discord: boolean
	AuditLogChangeKeyEnabled AuditLogChangeKey = "enabled"

	// AuditLogChangeKeyExemptRoles is sent when an Auto Moderation rule's exempt role IDs change.
	//
	// OldValue / NewValue types:
	//   - Go: []any (elements are string snowflakes)
	//   - Discord: array of snowflakes
	AuditLogChangeKeyExemptRoles AuditLogChangeKey = "exempt_roles"

	// AuditLogChangeKeyExemptChannels is sent when an Auto Moderation rule's exempt channel IDs change.
	//
	// OldValue / NewValue types:
	//   - Go: []any (elements are string snowflakes)
	//   - Discord: array of snowflakes
	AuditLogChangeKeyExemptChannels AuditLogChangeKey = "exempt_channels"

	// AuditLogChangeKeyPrompts is sent when guild onboarding prompts change.
	//
	// OldValue / NewValue types:
	//   - Go: []any (elements are map[string]any representing OnboardingPrompt objects)
	//   - Discord: array of OnboardingPrompt objects
	AuditLogChangeKeyPrompts AuditLogChangeKey = "prompts"

	// AuditLogChangeKeyDefaultChannelIDs is sent when guild onboarding default channel IDs change.
	//
	// OldValue / NewValue types:
	//   - Go: []any (elements are string snowflakes)
	//   - Discord: array of snowflakes
	AuditLogChangeKeyDefaultChannelIDs AuditLogChangeKey = "default_channel_ids"

	// AuditLogChangeKeyID is sent for the ID of a changed entity.
	//
	// OldValue / NewValue types:
	//   - Go: string (snowflake formatted as JSON string)
	//   - Discord: snowflake
	AuditLogChangeKeyID AuditLogChangeKey = "id"

	// AuditLogChangeKeyType is sent when an entity's type changes (channel, webhook, integration, sticker, overwrite target, etc.).
	//
	// OldValue / NewValue types:
	//   - Go: float64 (or string for permission overwrite type)
	//   - Discord: integer or string
	AuditLogChangeKeyType AuditLogChangeKey = "type"
)

// Is returns true if this AuditLogChangeKey matches the provided one.
func (k AuditLogChangeKey) Is(other AuditLogChangeKey) bool {
	return k == other
}

// String returns the string representation of the AuditLogChangeKey.
func (k AuditLogChangeKey) String() string {
	return string(k)
}

// AuditLogChange represents a single change in an audit log entry.
//
// Reference: https://discord.com/developers/docs/resources/audit-log#audit-log-change-object
type AuditLogChange struct {
	// NewValue is the new value of the key.
	NewValue any `json:"new_value,omitempty"`

	// OldValue is the old value of the key.
	OldValue any `json:"old_value,omitempty"`

	// Key is the name of the audit log change key.
	Key AuditLogChangeKey `json:"key"`
}

// OptionalAuditEntryInfo contains additional audit log options depending on the action type.
//
// Reference: https://discord.com/developers/docs/resources/audit-log#audit-log-entry-object-optional-audit-entry-info
type OptionalAuditEntryInfo struct {
	// ApplicationID is the ID of the app whose permissions were targeted.
	ApplicationID Snowflake `json:"application_id,omitempty"`

	// AutoModerationRuleName is name of the AutoMod rule that was triggered.
	AutoModerationRuleName string `json:"auto_moderation_rule_name,omitempty"`

	// AutoModerationRuleTriggerType is trigger type of the AutoMod rule.
	AutoModerationRuleTriggerType string `json:"auto_moderation_rule_trigger_type,omitempty"`

	// ChannelID is the channel in which the entities were targeted.
	ChannelID Snowflake `json:"channel_id,omitempty"`

	// Count is the number of entities targeted.
	Count string `json:"count,omitempty"`

	// DeleteMemberDays is number of days of inactivity for prune.
	DeleteMemberDays string `json:"delete_member_days,omitempty"`

	// ID is ID of the overwritten entity.
	ID Snowflake `json:"id,omitempty"`

	// MembersRemoved is number of members removed by the prune.
	MembersRemoved string `json:"members_removed,omitempty"`

	// MessageID is ID of the message that was targeted.
	MessageID Snowflake `json:"message_id,omitempty"`

	// RoleName is name of the role if type was "0" (role).
	RoleName string `json:"role_name,omitempty"`

	// Type is type of overwritten entity - role ("0") or member ("1").
	Type string `json:"type,omitempty"`

	// Status is the status of the stage instance.
	Status string `json:"status,omitempty"`
}

// AuditLogEntry represents a single audit log entry.
//
// Reference: https://discord.com/developers/docs/resources/audit-log#audit-log-entry-object
type AuditLogEntry struct {
	// TargetID is the ID of the affected entity (webhook, user, role, etc.).
	TargetID Snowflake `json:"target_id,omitempty"`

	// Changes is changes made to the target_id.
	Changes []AuditLogChange `json:"changes,omitempty"`

	// UserID is user or app that made the changes.
	UserID Snowflake `json:"user_id,omitempty"`

	// ID is the unique ID of the entry.
	ID Snowflake `json:"id"`

	// ActionType is the type of action that occurred.
	ActionType AuditLogEvent `json:"action_type"`

	// Options contains additional information for certain action types.
	Options *OptionalAuditEntryInfo `json:"options,omitempty"`

	// Reason is the reason for the change (1-512 characters).
	Reason string `json:"reason,omitempty"`
}

// AuditLog represents a Discord Guild Audit Log.
//
// Reference: https://discord.com/developers/docs/resources/audit-log#audit-log-object
type AuditLog struct {
	// ApplicationCommands is list of application commands referenced in the audit log.
	ApplicationCommands []ApplicationCommand `json:"application_commands"`

	// AuditLogEntries is list of audit log entries, sorted from most to least recent.
	AuditLogEntries []AuditLogEntry `json:"audit_log_entries"`

	// AutoModerationRules is list of auto moderation rules referenced in the audit log.
	AutoModerationRules []AutoModerationRule `json:"auto_moderation_rules"`

	// GuildScheduledEvents is list of guild scheduled events referenced in the audit log.
	GuildScheduledEvents []GuildScheduledEvent `json:"guild_scheduled_events"`

	// Integrations is list of partial integration objects.
	Integrations []Integration `json:"integrations"`

	// Threads is list of threads referenced in the audit log.
	Threads []Channel `json:"threads"`

	// Users is list of users referenced in the audit log.
	Users []User `json:"users"`

	// Webhooks is list of webhooks referenced in the audit log.
	Webhooks []Webhook `json:"webhooks"`
}

var _ json.Unmarshaler = (*AuditLog)(nil)

// UnmarshalJSON implements json.Unmarshaler for AuditLog, decoding polymorphic
// application_commands and threads slices.
func (a *AuditLog) UnmarshalJSON(buf []byte) error {
	type tempAuditLog struct {
		ApplicationCommands  []json.RawMessage     `json:"application_commands"`
		AuditLogEntries      []AuditLogEntry       `json:"audit_log_entries"`
		AutoModerationRules  []AutoModerationRule  `json:"auto_moderation_rules"`
		GuildScheduledEvents []GuildScheduledEvent `json:"guild_scheduled_events"`
		Integrations         []Integration         `json:"integrations"`
		Threads              []json.RawMessage     `json:"threads"`
		Users                []User                `json:"users"`
		Webhooks             []Webhook             `json:"webhooks"`
	}

	var temp tempAuditLog
	if err := json.Unmarshal(buf, &temp); err != nil {
		return err
	}

	a.AuditLogEntries = temp.AuditLogEntries
	a.AutoModerationRules = temp.AutoModerationRules
	a.GuildScheduledEvents = temp.GuildScheduledEvents
	a.Integrations = temp.Integrations
	a.Users = temp.Users
	a.Webhooks = temp.Webhooks

	if temp.ApplicationCommands != nil {
		a.ApplicationCommands = make([]ApplicationCommand, 0, len(temp.ApplicationCommands))
		for i := range len(temp.ApplicationCommands) {
			if len(temp.ApplicationCommands[i]) == 0 ||
				bytes.Equal(temp.ApplicationCommands[i], []byte("null")) {
				continue
			}
			cmd, err := UnmarshalApplicationCommand(temp.ApplicationCommands[i])
			if err != nil {
				return err
			}
			a.ApplicationCommands = append(a.ApplicationCommands, cmd)
		}
	} else {
		a.ApplicationCommands = nil
	}

	if temp.Threads != nil {
		a.Threads = make([]Channel, 0, len(temp.Threads))
		for i := range len(temp.Threads) {
			if len(temp.Threads[i]) == 0 || bytes.Equal(temp.Threads[i], []byte("null")) {
				continue
			}
			ch, err := UnmarshalChannel(temp.Threads[i])
			if err != nil {
				return err
			}
			a.Threads = append(a.Threads, ch)
		}
	} else {
		a.Threads = nil
	}

	return nil
}
