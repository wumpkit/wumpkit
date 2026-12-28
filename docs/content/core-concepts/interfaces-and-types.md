---
title: "Interfaces & Dynamic Types"
weight: 1
---

# Interfaces & Dynamic Types

Discord sends a lot of different things under the same JSON field and uses a `type` or `key` number to tell them apart. In Go, Wumpkit turns those into interfaces, concrete pointer types, `any` fields, or raw JSON.

This page lists all of them by topic so you can quickly see what type to check and how to get your data out.

## Jump to a Section

* [Channels](#channels): `Channel`, `GuildChannel`, smaller channel interfaces, pointer types, and `UnknownChannel.Raw`
* [Interactions](#interactions): the 7 interaction types and `in.Data` helpers
* [Slash Command Options](#slash-command-options): `opt.Value`, `opt.String()`/`Int()`/`Float()`/`Bool()`/`Snowflake()`, and `*TypeMismatchError`
* [Application Commands and Options](#application-commands-and-options): `ApplicationCommand`, `ApplicationCommandOption`, and choice `Value`
* [Components](#components): messages vs. modals, interactive vs. layout, `IsMessageComponent()`/`IsModalComponent()`, and builder validation errors
* [Audit Logs](#audit-logs): `AuditLogChange.OldValue`/`NewValue` (`any`), `AuditLog.Threads`, and `AuditLog.ApplicationCommands`
* [REST, Messages, and Gateway](#rest-messages-and-gateway): `DiscordRestError.Errors`, `Nonce`, raw payloads, `Shard.Send`, and `EmbedBuilder` validation errors

---

## Channels

**Where you see it:** `client.Channel`, `client.GetChannel`, `client.FetchChannel`, channel events (`ChannelCreateEvent`, `ChannelUpdateEvent`, `ChannelDeleteEvent`), and `AuditLog.Threads` return `wumpkit.Channel`. Server channel helpers (`CreateChannel`, `ModifyGuildChannel`, `FetchGuildChannels`) return `wumpkit.GuildChannel`.

### 1. Just need the ID or type?

If you only want the ID, channel type, creation time, or `<#id>` mention text, use `wumpkit.Channel` as-is (`GetID()`, `GetType()`, `CreatedAt()`, `Mention()`, `String()`).

### 2. Need common fields like name or bitrate?

Small interfaces let you grab shared fields across different channel types without switching on every struct. Because these are interfaces, do not put a `*` in the type check:

| Interface | Methods Provided | Channel Types |
| :--- | :--- | :--- |
| `NamedChannel` | `GetName() string` | Category, Text, Voice, Announcement, Stage, Forum, Media, Thread |
| `MessageChannel` | `GetLastMessageID() Snowflake` | Text, Voice, Announcement, Stage, Forum, Media, Thread, DM, GroupDM |
| `GuildChannel` | `GetGuildID()`, `GetName()`, `GetPermissionOverwrites()`, `GetFlags()`, `IsObfuscated()`, `JumpURL()`, `PermissionsFor(...)` | Category, Text, Voice, Announcement, Stage, Forum, Media, Thread |
| `GuildMessageChannel` | `GuildChannel` + `MessageChannel` + `GetRateLimitPerUser()` | Text, Voice, Announcement, Stage, Forum, Media, Thread |
| `PositionedChannel` | `GetPosition() int` | Category, Text, Voice, Announcement, Stage, Forum, Media |
| `CategorizedChannel` | `GetParentID() Snowflake` | Text, Voice, Announcement, Stage, Forum, Media, Thread |
| `AudioChannel` | `GetBitrate()`, `GetUserLimit()`, `GetRtcRegion()` | Voice, Stage |

```go
if guildCh, ok := ch.(wumpkit.GuildChannel); ok {
	log.Printf("#%s in guild %s (%s)", guildCh.GetName(), guildCh.GetGuildID(), guildCh.JumpURL())
}
```

### 3. Need fields from one exact channel type?

If you need fields like a text channel's `Topic` or a voice channel's `Bitrate`, switch on the pointer type (`*Type`):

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
	// Future channel type that Wumpkit does not know yet; raw JSON stays in c.Raw
	log.Printf("Unknown channel type %d (id=%s)", c.Type, c.ID)
}
```

---

## Interactions

**Where you see it:** `InteractionCreateEvent.Interaction` and `UnmarshalInteraction` return `wumpkit.Interaction` (`GetID()`, `GetType()`, `GetApplicationID()`, `GetToken()`).

Discord sends slash commands, right-click menus, button clicks, autocomplete, and modal forms inside one shared interaction payload. Instead of making you check dozens of optional fields on one huge struct, Wumpkit reads `type` and `data.type` and gives you 7 separate types in `OnInteractionCreate`.

Each type gives you simple methods on `in.Data` to read what the user sent:

```go
bot.OnInteractionCreate(func(ctx context.Context, event wumpkit.InteractionCreateEvent) {
	switch in := event.Interaction.(type) {
	case *wumpkit.ChatInputCommandInteraction:
		// Slash commands: in.Data.String(name), Int, Float, Bool, User, Member, Role, Channel, Attachment
		_ = in.Data.Name
	case *wumpkit.UserContextMenuCommandInteraction:
		// Right-click user menu: in.Data.TargetUser(), in.Data.TargetMember()
		user, _ := in.Data.TargetUser()
		_ = user
	case *wumpkit.MessageContextMenuCommandInteraction:
		// Right-click message menu: in.Data.TargetMessage(), in.Data.TargetAuthor(), in.Data.TargetMember()
		msg, _ := in.Data.TargetMessage()
		_ = msg
	case *wumpkit.ComponentInteraction:
		// Message buttons and select menus: in.Data.Value(), Users(), Members(), Roles(), Channels()
		_ = in.Data.CustomID
	case *wumpkit.AutoCompleteInteraction:
		// Typing suggestions: in.Data.Focused() plus all ChatInput option helpers
		_ = in.Data.Focused()
	case *wumpkit.ModalSubmitInteraction:
		// Modal forms: in.Data.String(id), Values(id), Bool(id), Attachments(id), Users(id), Roles(id), Channels(id)
		_ = in.Data.CustomID
	case *wumpkit.PingInteraction:
		// HTTP verification ping
	}
})
```

**Other `any` fields on interaction responses:**
- `InteractionCallbackData.Data` (`any`) when building raw callback payloads by hand.
- `InteractionCallbackResource.ActivityInstance` (`any`) on interaction response resources.

---

## Slash Command Options

**Where you see it:** `ChatInputInteractionCommandOption.Value` stores `json.RawMessage` because an option can hold text, an integer, a decimal, a boolean, or an ID.

For normal commands, use the safe helpers on `in.Data` (`String`, `Int`, `Float`, `Bool`, `User`, `Member`, `Role`, `Channel`, `Attachment`) covered in [Slash Commands](../../interactions/slash-commands/).

### Reading raw options directly

If you grab an option with `in.Data.Option(name)`, you can decode its value directly. Calling the wrong getter for that option's type **panics with `*wumpkit.TypeMismatchError`**:

- `opt.String() string`
- `opt.Int() int`
- `opt.Float() float64`
- `opt.Bool() bool`
- `opt.Snowflake() Snowflake`

```go
if opt := in.Data.Option("amount"); opt != nil {
	// Panics with *wumpkit.TypeMismatchError if "amount" was registered as text instead of an int
	n := opt.Int()
	_ = n
}
```

One small thing to watch out for: `in.Data.String`, `in.Data.Int`, `in.Data.Float`, and `in.Data.Bool` check the option type first and safely return `false` if it does not match. The ID helpers (`User`, `Member`, `Role`, `Channel`, `Attachment`) assume you asked for an ID option and call `opt.Snowflake()` directly, so passing a text option name to `in.Data.User` will panic.

Wumpkit does not catch panics inside event handlers, so a panic will crash your bot with a stack trace unless you wrap your own handler with `recover()`. See [Listening to Events](../../gateway/events/#handling-panics-yourself) if you want an example wrapper.

---

## Application Commands and Options

**Where you see it:**
- `BulkOverwriteGlobalApplicationCommands` / `BulkOverwriteGuildApplicationCommands` take `[]wumpkit.ApplicationCommand` (`NewSlashCommandBuilder`, `NewUserCommandBuilder`, and `NewMessageCommandBuilder` all return types that satisfy `ApplicationCommand`).
- REST getters (`FetchGlobalApplicationCommands`, `FetchGuildApplicationCommands`, `CreateGlobalApplicationCommand`, etc.) and `AuditLog.ApplicationCommands` return `wumpkit.ApplicationCommand`.
- `ChatInputCommand.Options` and `ApplicationCommandOptionSubCommand.Options` are `[]wumpkit.ApplicationCommandOption` (`GetType()`, `GetName()`, `GetDescription()`).

### Switching on `ApplicationCommand`

Pointer types implementing `wumpkit.ApplicationCommand`:
- `*wumpkit.ChatInputCommand`
- `*wumpkit.ApplicationUserCommand`
- `*wumpkit.ApplicationMessageCommand`
- `*wumpkit.ApplicationEntryPointCommand`

### Switching on `ApplicationCommandOption`

Pointer types implementing `wumpkit.ApplicationCommandOption`:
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

**Other `any` fields on commands:**
- `ApplicationCommandOptionChoice.Value` (`any`): Autocomplete choices take `string`, `int`, or `float64`.

---

## Components

Discord uses components in two places: on **messages** and inside **modals**.

1. **On Messages** (`CreateMessageOptions.Components` takes `[]wumpkit.LayoutComponent`):
   - **Interactive** (users can click or pick items, firing `*wumpkit.ComponentInteraction`): `*ButtonComponent` (except Link and Premium buttons) and all 5 Select Menus (`*StringSelectMenuComponent`, `*UserSelectMenuComponent`, `*RoleSelectMenuComponent`, `*MentionableSelectMenuComponent`, `*ChannelSelectMenuComponent`). Put them inside an `ActionRowComponent`, or put a button as the accessory on a `SectionComponent`.
   - **Non-interactive** (display and layout only): `*ActionRowComponent`, `*ContainerComponent`, `*SectionComponent`, `*TextDisplayComponent`, `*ThumbnailComponent`, `*MediaGalleryComponent`, `*FileComponent`, `*SeparatorComponent`.
2. **Inside Modals** (`InteractionCallbackDataModal.Components` takes `[]wumpkit.Component`, up to 5 items):
   - **Interactive inputs** (wrap each one in a `*LabelComponent`, submitted as `*wumpkit.ModalSubmitInteraction`): `*TextInputComponent`, `*FileUploadComponent`, `*RadioGroupComponent`, `*CheckboxGroupComponent`, `*CheckboxComponent`, and all 5 Select Menus.
   - **Non-interactive**: `*LabelComponent`, `*TextDisplayComponent`, and legacy `*ActionRowComponent` (only for old text-input modals).

**Where interfaces appear on components:**
- `Message.Components`: `[]wumpkit.LayoutComponent`
- Nested child fields:
  - `ActionRowComponent.Components` (`[]wumpkit.InteractiveComponent`)
  - `SectionComponent.Components` (`[]wumpkit.SectionSubComponent`) and `Accessory` (`wumpkit.SectionAccessoryComponent`)
  - `ContainerComponent.Components` (`[]wumpkit.ContainerSubComponent`)
  - `LabelComponent.Component` (`wumpkit.LabelSubComponent`)

**About modal submissions:** When a user submits a modal, `modal.Data.Components` does not hold UI definition structs. It holds `[]wumpkit.ComponentInteractionResponse` objects containing the values the user entered (`Value`, `Values`, or nested `Component`). Use `modal.Data.String(id)`, `Values(id)`, `Bool(id)`, `Attachments(id)`, `Users(id)`, `Roles(id)`, `Channels(id)`, or `Response(id)` to read them.

### Component Types and Context Checks

Every component implements `wumpkit.Component` (`GetID()`, `GetType()`). You can call `comp.GetType().IsMessageComponent()` or `comp.GetType().IsModalComponent()` to check where a component can go. Interactive components also implement `wumpkit.InteractiveComponent` (`GetCustomID()`).

- **Layout & V2**: `*ActionRowComponent`, `*LabelComponent`, `*ContainerComponent`, `*SectionComponent`, `*TextDisplayComponent`, `*ThumbnailComponent`, `*MediaGalleryComponent`, `*FileComponent`, `*SeparatorComponent`
- **Interactive**: `*ButtonComponent`, `*StringSelectMenuComponent`, `*UserSelectMenuComponent`, `*RoleSelectMenuComponent`, `*MentionableSelectMenuComponent`, `*ChannelSelectMenuComponent`, `*TextInputComponent`, `*FileUploadComponent`, `*RadioGroupComponent`, `*CheckboxGroupComponent`, `*CheckboxComponent`
- **Fallback**: `*UnknownComponent` (keeps the raw JSON in `Raw json.RawMessage` if Discord adds a new component type)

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

### Component Builder Limits

These builders record the first validation error if you exceed Discord's limits and return it from `Build() (component, error)` instead of panicking (calling `Reset()` clears any recorded error):
- `ActionRowBuilder`: `SetComponent` / `AddComponent` (> 5 components)
- `StringSelectMenuBuilder`: `SetOptions` / `AddOption` (> 25 options)
- `SectionBuilder`: `SetComponents` (< 1 or > 3 components), `AddComponent` (> 3 components)
- `MediaGalleryBuilder`: `SetItems` (< 1 or > 10 items), `AddItem` (> 10 items)
- `RadioGroupBuilder`: `SetOptions` / `AddOption` (> 10 options)
- `CheckboxGroupBuilder`: `SetOptions` / `AddOption` (> 10 options)

---

## Audit Logs

**Where you see it:**
- `AuditLogChange.OldValue` and `NewValue` have type `any`, depending on `AuditLogChange.Key` (`wumpkit.AuditLogChangeKey`).
- `AuditLog.Threads` is `[]wumpkit.Channel`.
- `AuditLog.ApplicationCommands` is `[]wumpkit.ApplicationCommand`.

Go's JSON decoder turns `any` values into these types:
- Numbers always become `float64` (never `int`).
- Text, IDs (Snowflakes), icon hashes, permission bitfields, and timestamps become `string`.
- `true` and `false` become `bool`.
- Lists become `[]any`, nested objects become `map[string]any`, and empty sides are `nil`.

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

A few other places use `any`, `json.RawMessage`, or size limits:

- **`DiscordRestError.Errors` (`map[string]any`)**: Holds Discord's field-by-field error details when an HTTP 400 request fails.
- **`CreateMessageOptions.Nonce` (`any`)**: Takes an `int` or a `string` (up to 25 chars) if you want to tag a sent message with your own ID.
- **`GatewayPayload.D` and `WebhookEventBody.Data` (`json.RawMessage`)**: Raw event JSON before Wumpkit decodes it into an event struct.
- **`Shard.Send(op int, data any)` and `ShardManager.Send(op int, data any)`**: Lets you send a custom Gateway payload directly.
- **`EmbedBuilder` validation errors**: `SetTitle` (> 256 runes), `SetDescription` (> 4096 runes), `SetFooter` (> 2048 runes), `SetAuthor` (> 256 runes), and `AddField` / `AddBlankField` / `SetFields` (> 25 fields, name > 256 runes, or value > 1024 runes). `EmbedBuilder` records the first error and returns it from `Build() (Embed, error)` instead of panicking; calling `Reset()` clears it.
