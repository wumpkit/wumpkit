---
title: "Interfaces & Dynamic Types"
weight: 1
---

# Interfaces & Dynamic Types

Discord's API sends several fields whose shape depends on a `type` or `key` field at runtime. This page groups every interface, `any` field, `json.RawMessage` field, unchecked decoder (`*TypeMismatchError`), and limit panic in Wumpkit **by feature** so you can jump straight to what you are using.

## Jump to a Section

* [Channels](#channels): `Channel`, `GuildChannel`, sub-interfaces, concrete types, and `UnknownChannel.Raw`
* [Interactions](#interactions): `Interaction` concrete types and `InteractionCallbackData`
* [Slash Command Options](#slash-command-options): `opt.Value`, `opt.String()`/`Int()`/`Float()`/`Bool()`/`Snowflake()`, `*TypeMismatchError`, and dispatcher panics
* [Application Commands and Schemas](#application-commands-and-schemas): `ApplicationCommand`, `ApplicationCommandOption`, and choice `Value`
* [Components](#components): `Component`, `LayoutComponent`, sub-interfaces, `UnknownComponent.Raw`, and builder limits
* [Audit Logs](#audit-logs): `AuditLogChange.OldValue`/`NewValue` (`any`), `AuditLog.Threads`, and `AuditLog.ApplicationCommands`
* [REST, Messages, and Gateway](#rest-messages-and-gateway): `DiscordRestError.Errors`, `Nonce`, raw payloads, `Shard.Send`, and `EmbedBuilder` limits

---

## Channels

**Where you see it:** `client.Channel`, `client.GetChannel`, `client.FetchChannel`, `ChannelCreateEvent`, `ChannelUpdateEvent`, `ChannelDeleteEvent`, and `AuditLog.Threads` return `wumpkit.Channel`. Guild endpoints (`CreateChannel`, `ModifyGuildChannel`, `FetchGuildChannels`) return `wumpkit.GuildChannel`.

### 1. Using `Channel` Directly

If you only need the ID, channel type, creation time, or `<#id>` mention string, you can use `wumpkit.Channel` as-is with no type assertion (`GetID()`, `GetType()`, `CreatedAt()`, `Mention()`, `String()`).

### 2. Using Capability Sub-Interfaces

If you need fields shared across multiple channel types (like a name, guild ID, or bitrate) without switching on every struct, check one of Wumpkit's capability interfaces (interface assertions have no `*`):

| Interface | Methods Provided | Implementing Concrete Types |
| :--- | :--- | :--- |
| `NamedChannel` | `GetName() string` | Category, Text, Voice, Announcement, Stage, Forum, Media, Thread |
| `MessageChannel` | `GetLastMessageID() Snowflake` | Text, Voice, Announcement, Stage, Forum, Media, Thread, DM, GroupDM |
| `GuildChannel` | `GetGuildID()`, `GetName()`, `GetPermissionOverwrites()`, `GetFlags()`, `JumpURL()`, `PermissionsFor(...)` | Category, Text, Voice, Announcement, Stage, Forum, Media, Thread |
| `GuildMessageChannel` | `GuildChannel` + `MessageChannel` + `GetRateLimitPerUser()` | Text, Voice, Announcement, Stage, Forum, Media, Thread |
| `PositionedChannel` | `GetPosition() int` | Category, Text, Voice, Announcement, Stage, Forum, Media |
| `CategorizedChannel` | `GetParentID() Snowflake` | Text, Voice, Announcement, Stage, Forum, Media, Thread |
| `AudioChannel` | `GetBitrate()`, `GetUserLimit()`, `GetRtcRegion()` | Voice, Stage |

```go
if guildCh, ok := ch.(wumpkit.GuildChannel); ok {
	log.Printf("#%s in guild %s (%s)", guildCh.GetName(), guildCh.GetGuildID(), guildCh.JumpURL())
}
```

### 3. Switching on Concrete Channel Types (`*Type`)

Wumpkit unmarshals channel JSON into struct pointers (`*TextChannel`, `*VoiceChannel`, etc.) stored inside `Channel`. When you need type-specific struct fields (`Topic`, `Bitrate`, `AvailableTags`, `Recipients`), switch on the concrete pointer types:

```go
switch c := ch.(type) {
case *wumpkit.TextChannel:
	log.Printf("#%s topic: %s", c.Name, c.Topic)
case *wumpkit.AnnouncementChannel:
	log.Printf("Announcement #%s", c.Name)
case *wumpkit.VoiceChannel:
	log.Printf("Voice %s (bitrate=%d limit=%d)", c.Name, c.Bitrate, c.UserLimit)
case *wumpkit.StageVoiceChannel:
	log.Printf("Stage %s", c.Name)
case *wumpkit.ForumChannel:
	log.Printf("Forum #%s (%d tags)", c.Name, len(c.AvailableTags))
case *wumpkit.MediaChannel:
	log.Printf("Media #%s", c.Name)
case *wumpkit.ThreadChannel:
	log.Printf("Thread %s (parent=%s)", c.Name, c.ParentID)
case *wumpkit.CategoryChannel:
	log.Printf("Category %s", c.Name)
case *wumpkit.DMChannel:
	log.Printf("DM %s (%d recipient(s))", c.ID, len(c.Recipients))
case *wumpkit.GroupDMChannel:
	log.Printf("Group DM %q (owner=%s)", c.Name, c.OwnerID)
case *wumpkit.DirectoryChannel:
	log.Printf("Directory #%s", c.Name)
case *wumpkit.UnknownChannel:
	// Unrecognized future channel type; original JSON bytes kept in c.Raw (json.RawMessage)
	log.Printf("Unknown channel type %d (id=%s)", c.Type, c.ID)
}
```

---

## Interactions

**Where you see it:** `InteractionCreateEvent.Interaction` and `UnmarshalInteraction` return `wumpkit.Interaction` (`GetID()`, `GetType()`, `GetApplicationID()`, `GetToken()`).

Switch on the concrete pointer type for the interaction kind you are handling:

```go
bot.OnInteractionCreate(func(ctx context.Context, event wumpkit.InteractionCreateEvent) {
	switch in := event.Interaction.(type) {
	case *wumpkit.ChatInputCommandInteraction:
		_ = in.Data.Name
	case *wumpkit.UserContextMenuCommandInteraction:
		_ = in.Data.TargetID
	case *wumpkit.MessageContextMenuCommandInteraction:
		_ = in.Data.TargetID
	case *wumpkit.ComponentInteraction:
		_ = in.Data.CustomID
	case *wumpkit.AutoCompleteInteraction: // note the capital C
		_ = in.Data.Options
	case *wumpkit.ModalSubmitInteraction:
		_ = in.Data.CustomID
	case *wumpkit.PingInteraction:
		// HTTP verification ping
	}
})
```

**Other dynamic fields on interaction responses:**
- `InteractionCallbackData.Data` (`any`) when constructing raw callback payloads manually.
- `InteractionCallbackResource.Activity` (`any`) on interaction response resources.

---

## Slash Command Options

**Where you see it:** `ChatInputInteractionCommandOption.Value` holds `json.RawMessage` so different option kinds can share one struct. (For normal option reading via `in.Data.String`, `in.Data.Int`, `in.Data.User`, etc., see [Slash Commands](../../interactions/slash-commands/).)

### Direct Option Decoders (`*TypeMismatchError`)

Calling the direct getters on `*wumpkit.ChatInputInteractionCommandOption` unmarshals `o.Value` (`json.RawMessage`) into the requested Go type and **panics with `*wumpkit.TypeMismatchError`** if the JSON cannot be decoded into that type:

- `opt.String() string`
- `opt.Int() int`
- `opt.Float() float64`
- `opt.Bool() bool`
- `opt.Snowflake() Snowflake`

```go
if opt := in.Data.Option("amount"); opt != nil {
	// Panics with *wumpkit.TypeMismatchError if "amount" was registered as a string option
	n := opt.Int()
	_ = n
}
```

Note one nuance on `ChatInputCommandInteractionData` helpers: `in.Data.String`, `in.Data.Int`, `in.Data.Float`, and `in.Data.Bool` check `opt.Type` before decoding and return `(zero, false)` on mismatch, whereas `in.Data.User`, `in.Data.Member`, `in.Data.Role`, `in.Data.Channel`, and `in.Data.Attachment` call `opt.Snowflake()` directly without checking `opt.Type` first (so passing a non-snowflake option name to them will panic with `*TypeMismatchError`).

### Dispatcher Panic Behavior

Every event handler runs inside a `recover()` wrapper. Normal runtime panics inside your handlers are caught and logged with a stack trace so the bot process keeps running.

`*wumpkit.TypeMismatchError` is the intentional exception: the dispatcher re-panics it instead of swallowing it, because calling an incompatible getter indicates a mismatch between your command definition and your handler code.

---

## Application Commands and Schemas

**Where you see it:**
- `BulkOverwriteGlobalApplicationCommands` / `BulkOverwriteGuildApplicationCommands` take `[]wumpkit.ApplicationCommand` (`NewSlashCommandBuilder`, `NewUserCommandBuilder`, `NewMessageCommandBuilder` all return concrete pointers implementing `ApplicationCommand`).
- REST getters (`FetchGlobalApplicationCommands`, `FetchGuildApplicationCommands`, `CreateGlobalApplicationCommand`, etc.) and `AuditLog.ApplicationCommands` return `wumpkit.ApplicationCommand`.
- `ChatInputCommand.Options` and `ApplicationCommandOptionSubCommand.Options` are `[]wumpkit.ApplicationCommandOption` (`GetType()`, `GetName()`, `GetDescription()`).

### Switching on `ApplicationCommand`

Concrete pointer types implementing `wumpkit.ApplicationCommand`:
- `*wumpkit.ChatInputCommand`
- `*wumpkit.ApplicationUserCommand`
- `*wumpkit.ApplicationMessageCommand`
- `*wumpkit.ApplicationEntryPointCommand`

### Switching on `ApplicationCommandOption`

Concrete pointer types implementing `wumpkit.ApplicationCommandOption`:
- `*wumpkit.ApplicationCommandOptionSubCommand` (used for both subcommands and subcommand groups)
- `*wumpkit.ApplicationCommandOptionString`
- `*wumpkit.ApplicationCommandOptionInteger`
- `*wumpkit.ApplicationCommandOptionFloat`
- `*wumpkit.ApplicationCommandOptionBool`
- `*wumpkit.ApplicationCommandOptionUser`
- `*wumpkit.ApplicationCommandOptionChannel`
- `*wumpkit.ApplicationCommandOptionRole`
- `*wumpkit.ApplicationCommandOptionMentionable`
- `*wumpkit.ApplicationCommandOptionAttachment`

```go
if chatCmd, ok := cmd.(*wumpkit.ChatInputCommand); ok {
	for _, opt := range chatCmd.Options {
		switch o := opt.(type) {
		case *wumpkit.ApplicationCommandOptionString:
			log.Printf("String option %s (choices: %d)", o.Name, len(o.Choices))
		case *wumpkit.ApplicationCommandOptionSubCommand:
			log.Printf("Subcommand %s (%d nested options)", o.Name, len(o.Options))
		default:
			log.Printf("Option %s (type=%d)", o.GetName(), o.GetType())
		}
	}
}
```

**Other dynamic fields on commands:**
- `ApplicationCommandOptionChoice.Value` (`any`): Autocomplete choices accept `string`, `int`, or `float64`.

---

## Components

**Where you see it:**
- `Message.Components`: `[]wumpkit.LayoutComponent`
- `ModalSubmitInteraction.Data.Components`: `[]wumpkit.Component`
- Child fields on container components:
  - `ActionRowComponent.Components` (`[]wumpkit.InteractiveComponent`)
  - `SectionComponent.Components` (`[]wumpkit.SectionSubComponent`) and `Accessory` (`wumpkit.SectionAccessoryComponent`)
  - `ContainerComponent.Components` (`[]wumpkit.ContainerSubComponent`)
  - `LabelComponent.Components` (`[]wumpkit.LabelSubComponent`)

### Concrete Component Types

All components implement `wumpkit.Component` (`GetID()`, `GetType()`), and interactive controls also implement `wumpkit.InteractiveComponent` (`GetCustomID()`):

- **Layout & V2**: `*ActionRowComponent`, `*LabelComponent`, `*ContainerComponent`, `*SectionComponent`, `*TextDisplayComponent`, `*ThumbnailComponent`, `*MediaGalleryComponent`, `*FileComponent`, `*SeparatorComponent`
- **Interactive**: `*ButtonComponent`, `*StringSelectMenuComponent`, `*UserSelectMenuComponent`, `*RoleSelectMenuComponent`, `*MentionableSelectMenuComponent`, `*ChannelSelectMenuComponent`, `*TextInputComponent`
- **Fallback**: `*UnknownComponent` (preserves raw JSON bytes in `Raw json.RawMessage` if Discord adds a new component type)

```go
for _, top := range msg.Components {
	switch comp := top.(type) {
	case *wumpkit.ActionRowComponent:
		for _, item := range comp.Components {
			if btn, ok := item.(*wumpkit.ButtonComponent); ok {
				log.Printf("Button %q (custom_id=%s)", btn.Label, btn.CustomID)
			}
		}
	case *wumpkit.ContainerComponent:
		log.Printf("Container with %d items", len(comp.Components))
	case *wumpkit.UnknownComponent:
		log.Printf("Unknown component type %d", comp.GetType())
	}
}
```

### Component Builder Panics

These component builders panic immediately when you exceed Discord's item count bounds:
- `ActionRowBuilder`: `SetComponent` / `AddComponent` (> 5 components)
- `StringSelectMenuBuilder`: `SetOptions` / `AddOption` (> 25 options)
- `SectionBuilder`: `SetComponents` (< 1 or > 3 components), `AddComponent` (> 3 components)
- `MediaGalleryBuilder`: `SetItems` (< 1 or > 10 items), `AddItem` (> 10 items)

---

## Audit Logs

**Where you see it:**
- `AuditLogChange.OldValue` and `NewValue` have Go type `any`, keyed by `AuditLogChange.Key` (`wumpkit.AuditLogChangeKey`).
- `AuditLog.Threads` is `[]wumpkit.Channel`.
- `AuditLog.ApplicationCommands` is `[]wumpkit.ApplicationCommand`.

Because `encoding/json` decodes JSON directly into `OldValue` and `NewValue` (`any`):
- Numbers always decode as `float64` (never `int`).
- Strings, Snowflakes, hashes, permission bitfield strings, and timestamps decode as `string`.
- Booleans decode as `bool`.
- Arrays decode as `[]any`, objects as `map[string]any`, and added or cleared sides are `nil`.

### Complete `AuditLogChange.Key` Values & `OldValue` / `NewValue` Types

| `Key` String | Wumpkit Constant (`wumpkit.*`) | `OldValue` / `NewValue` Go Type |
| :--- | :--- | :--- |
| `"$add"` | `AuditLogChangeKeyAdd` | `[]any` (`map[string]any` with `"id"`, `"name"` string fields; usually `NewValue` only) |
| `"$remove"` | `AuditLogChangeKeyRemove` | `[]any` (`map[string]any` with `"id"`, `"name"` string fields; usually `NewValue` only) |
| `"actions"` | `AuditLogChangeKeyActions` | `[]any` (`map[string]any` AutoMod action objects) |
| `"afk_channel_id"` | `AuditLogChangeKeyAFKChannelID` | `string` (Snowflake ID) |
| `"afk_timeout"` | `AuditLogChangeKeyAFKTimeout` | `float64` |
| `"allow"` | `AuditLogChangeKeyAllow` | `string` (permission bitfield string) |
| `"application_id"` | `AuditLogChangeKeyApplicationID` | `string` (Snowflake ID) |
| `"applied_tags"` | `AuditLogChangeKeyAppliedTags` | `[]any` (`string` Snowflake IDs) |
| `"archived"` | `AuditLogChangeKeyArchived` | `bool` |
| `"asset"` | `AuditLogChangeKeyAsset` | `string` |
| `"auto_archive_duration"` | `AuditLogChangeKeyAutoArchiveDuration` | `float64` |
| `"available"` | `AuditLogChangeKeyAvailable` | `bool` |
| `"available_tags"` | `AuditLogChangeKeyAvailableTags` | `[]any` (`map[string]any` ForumTag objects) |
| `"avatar_hash"` | `AuditLogChangeKeyAvatarHash` | `string` |
| `"banner_hash"` | `AuditLogChangeKeyBannerHash` | `string` |
| `"bitrate"` | `AuditLogChangeKeyBitrate` | `float64` |
| `"channel_id"` | `AuditLogChangeKeyChannelID` | `string` (Snowflake ID) |
| `"code"` | `AuditLogChangeKeyCode` | `string` |
| `"color"` | `AuditLogChangeKeyColor` | `float64` |
| `"communication_disabled_until"` | `AuditLogChangeKeyCommunicationDisabledUntil` | `string` (ISO8601 timestamp) |
| `"deaf"` | `AuditLogChangeKeyDeaf` | `bool` |
| `"default_auto_archive_duration"` | `AuditLogChangeKeyDefaultAutoArchiveDuration` | `float64` |
| `"default_channel_ids"` | `AuditLogChangeKeyDefaultChannelIDs` | `[]any` (`string` Snowflake IDs) |
| `"default_forum_layout"` | `AuditLogChangeKeyDefaultForumLayout` | `float64` |
| `"default_message_notifications"` | `AuditLogChangeKeyDefaultMessageNotifications` | `float64` |
| `"default_reaction_emoji"` | `AuditLogChangeKeyDefaultReactionEmoji` | `map[string]any` (`emoji_id` / `emoji_name`) |
| `"default_sort_order"` | `AuditLogChangeKeyDefaultSortOrder` | `float64` |
| `"default_thread_rate_limit_per_user"` | `AuditLogChangeKeyDefaultThreadRateLimitPerUser` | `float64` |
| `"deny"` | `AuditLogChangeKeyDeny` | `string` (permission bitfield string) |
| `"description"` | `AuditLogChangeKeyDescription` | `string` |
| `"discovery_splash_hash"` | `AuditLogChangeKeyDiscoverySplashHash` | `string` |
| `"emoji_id"` | `AuditLogChangeKeyEmojiID` | `string` (Snowflake ID) |
| `"emoji_name"` | `AuditLogChangeKeyEmojiName` | `string` |
| `"enable_emoticons"` | `AuditLogChangeKeyEnableEmoticons` | `bool` |
| `"enabled"` | `AuditLogChangeKeyEnabled` | `bool` |
| `"entity_type"` | `AuditLogChangeKeyEntityType` | `float64` |
| `"event_type"` | `AuditLogChangeKeyEventType` | `float64` |
| `"exempt_channels"` | `AuditLogChangeKeyExemptChannels` | `[]any` (`string` Snowflake IDs) |
| `"exempt_roles"` | `AuditLogChangeKeyExemptRoles` | `[]any` (`string` Snowflake IDs) |
| `"expire_behavior"` | `AuditLogChangeKeyExpireBehavior` | `float64` |
| `"expire_grace_period"` | `AuditLogChangeKeyExpireGracePeriod` | `float64` |
| `"explicit_content_filter"` | `AuditLogChangeKeyExplicitContentFilter` | `float64` |
| `"flags"` | `AuditLogChangeKeyFlags` | `float64` |
| `"format_type"` | `AuditLogChangeKeyFormatType` | `float64` |
| `"hoist"` | `AuditLogChangeKeyHoist` | `bool` |
| `"icon_hash"` | `AuditLogChangeKeyIconHash` | `string` |
| `"id"` | `AuditLogChangeKeyID` | `string` (Snowflake ID) |
| `"image_hash"` | `AuditLogChangeKeyImageHash` | `string` |
| `"invitable"` | `AuditLogChangeKeyInvitable` | `bool` |
| `"inviter_id"` | `AuditLogChangeKeyInviterID` | `string` (Snowflake ID) |
| `"location"` | `AuditLogChangeKeyLocation` | `string` |
| `"locked"` | `AuditLogChangeKeyLocked` | `bool` |
| `"max_age"` | `AuditLogChangeKeyMaxAge` | `float64` |
| `"max_uses"` | `AuditLogChangeKeyMaxUses` | `float64` |
| `"mentionable"` | `AuditLogChangeKeyMentionable` | `bool` |
| `"mfa_level"` | `AuditLogChangeKeyMFALevel` | `float64` |
| `"mute"` | `AuditLogChangeKeyMute` | `bool` |
| `"name"` | `AuditLogChangeKeyName` | `string` |
| `"nick"` | `AuditLogChangeKeyNick` | `string` |
| `"nsfw"` | `AuditLogChangeKeyNSFW` | `bool` |
| `"owner_id"` | `AuditLogChangeKeyOwnerID` | `string` (Snowflake ID) |
| `"parent_id"` | `AuditLogChangeKeyParentID` | `string` (Snowflake ID) |
| `"permission_overwrites"` | `AuditLogChangeKeyPermissionOverwrites` | `[]any` (`map[string]any` PermissionOverwrite objects) |
| `"permissions"` | `AuditLogChangeKeyPermissions` | `string` (permission bitfield string) |
| `"position"` | `AuditLogChangeKeyPosition` | `float64` |
| `"preferred_locale"` | `AuditLogChangeKeyPreferredLocale` | `string` |
| `"premium_progress_bar_enabled"` | `AuditLogChangeKeyPremiumProgressBarEnabled` | `bool` |
| `"privacy_level"` | `AuditLogChangeKeyPrivacyLevel` | `float64` |
| `"prompts"` | `AuditLogChangeKeyPrompts` | `[]any` (`map[string]any` OnboardingPrompt objects) |
| `"prune_delete_days"` | `AuditLogChangeKeyPruneDeleteDays` | `float64` |
| `"public_updates_channel_id"` | `AuditLogChangeKeyPublicUpdatesChannelID` | `string` (Snowflake ID) |
| `"rate_limit_per_user"` | `AuditLogChangeKeyRateLimitPerUser` | `float64` |
| `"region"` | `AuditLogChangeKeyRegion` | `string` |
| `"rtc_region"` | `AuditLogChangeKeyRTCRegion` | `string` |
| `"rules_channel_id"` | `AuditLogChangeKeyRulesChannelID` | `string` (Snowflake ID) |
| `"safety_alerts_channel_id"` | `AuditLogChangeKeySafetyAlertsChannelID` | `string` (Snowflake ID) |
| `"scheduled_end_time"` | `AuditLogChangeKeyScheduledEndTime` | `string` (ISO8601 timestamp) |
| `"scheduled_start_time"` | `AuditLogChangeKeyScheduledStartTime` | `string` (ISO8601 timestamp) |
| `"sound_id"` | `AuditLogChangeKeySoundID` | `string` (Snowflake ID) |
| `"splash_hash"` | `AuditLogChangeKeySplashHash` | `string` |
| `"status"` | `AuditLogChangeKeyStatus` | `float64` |
| `"system_channel_flags"` | `AuditLogChangeKeySystemChannelFlags` | `float64` |
| `"system_channel_id"` | `AuditLogChangeKeySystemChannelID` | `string` (Snowflake ID) |
| `"tags"` | `AuditLogChangeKeyTags` | `string` |
| `"temporary"` | `AuditLogChangeKeyTemporary` | `bool` |
| `"topic"` | `AuditLogChangeKeyTopic` | `string` |
| `"trigger_metadata"` | `AuditLogChangeKeyTriggerMetadata` | `map[string]any` |
| `"trigger_type"` | `AuditLogChangeKeyTriggerType` | `float64` |
| `"type"` | `AuditLogChangeKeyType` | `float64` (or `string` for overwrite target type) |
| `"unicode_emoji"` | `AuditLogChangeKeyUnicodeEmoji` | `string` |
| `"user_limit"` | `AuditLogChangeKeyUserLimit` | `float64` |
| `"uses"` | `AuditLogChangeKeyUses` | `float64` |
| `"vanity_url_code"` | `AuditLogChangeKeyVanityURLCode` | `string` |
| `"verification_level"` | `AuditLogChangeKeyVerificationLevel` | `float64` |
| `"video_quality_mode"` | `AuditLogChangeKeyVideoQualityMode` | `float64` |
| `"volume"` | `AuditLogChangeKeyVolume` | `float64` |
| `"widget_channel_id"` | `AuditLogChangeKeyWidgetChannelID` | `string` (Snowflake ID) |
| `"widget_enabled"` | `AuditLogChangeKeyWidgetEnabled` | `bool` |

For fetching and filtering audit log entries, see [Audit Logs](../../guilds/audit-logs/).

---

## REST, Messages, and Gateway

Remaining `any`, `json.RawMessage`, and builder panic places in the library:

- **`DiscordRestError.Errors` (`map[string]any`)**: Holds Discord's nested field-level validation error object from HTTP 400 responses.
- **`CreateMessageOptions.Nonce` (`any`)**: Discord accepts an `int` or a `string` (up to 25 characters) to correlate sent messages.
- **`GatewayPayload.D` (`json.RawMessage`) & `WebhookEventBody.Data` (`json.RawMessage`)**: Raw Gateway event data and incoming Webhook event JSON before event unmarshaling.
- **`Shard.Send(op int, data any)` & `ShardManager.Send(op int, data any)`**: Sends arbitrary Gateway payloads when no helper method exists.
- **`EmbedBuilder` limit panics**: `SetTitle` (> 256 chars), `SetDescription` (> 4096 chars), `SetFooter` (> 2048 chars), `SetAuthor` (> 256 chars), `AddField` / `AddBlankField` / `SetFields` (> 25 fields, field name > 256 chars, field value > 1024 chars).
