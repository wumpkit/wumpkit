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
	"context"
	"encoding/json"
	"slices"
	"sync"
)

// handlerGroup stores and safely dispatches typed event handlers across goroutines
type handlerGroup[E any] struct {
	mu       sync.RWMutex
	handlers []func(context.Context, E)
}

func (g *handlerGroup[E]) addHandler(handler any) {
	g.mu.Lock()
	g.handlers = append(g.handlers, handler.(func(context.Context, E)))
	g.mu.Unlock()
}

func (g *handlerGroup[E]) dispatch(ctx context.Context, evt E, concurrent bool) {
	g.mu.RLock()
	if len(g.handlers) == 0 {
		g.mu.RUnlock()
		return
	}
	handlers := slices.Clone(g.handlers)
	g.mu.RUnlock()
	dispatchHandlers(ctx, handlers, evt, concurrent)
}

// dispatchHandlers executes a slice of event handlers either concurrently (in new goroutines) or sequentially.
func dispatchHandlers[E any](
	ctx context.Context,
	handlers []func(context.Context, E),
	evt E,
	concurrent bool,
) {
	if len(handlers) == 0 {
		return
	}
	if !concurrent {
		for _, handler := range handlers {
			handler(ctx, evt)
		}
		return
	}

	runner, _ := ctx.Value(dispatchRunnerKey{}).(*dispatchRunner)
	for _, handler := range handlers {
		if runner != nil && runner.wg != nil {
			runner.wg.Add(1)
		}
		go func(h func(context.Context, E)) {
			if runner != nil && runner.wg != nil {
				defer runner.wg.Done()
			}
			h(ctx, evt)
		}(handler)
	}
}

/*****************************
 *   READY Handler
 *****************************/

type readyHandlers struct {
	logger Logger
	handlerGroup[ReadyEvent]
}

func (h *readyHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ReadyEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "READY", "error", err)
		return
	}

	if cache != nil {
		if cache.CacheFlags().Has(CacheFlagUsers) && evt.User.ID != 0 {
			cache.AddUser(ctx, evt.User)
		}
		if cache.CacheFlags().Has(CacheFlagGuilds) {
			for i := range evt.Guilds {
				// update unavailable status for existing guilds without overwriting full data
				if existing, ok := cache.GetGuild(ctx, evt.Guilds[i].ID); ok {
					existing.Unavailable = evt.Guilds[i].Unavailable
					cache.AddGuild(ctx, existing)
				}
			}
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   RESUMED Handler
 *****************************/

type resumedHandlers struct {
	logger Logger
	handlerGroup[ResumedEvent]
}

func (h *resumedHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ResumedEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "RESUMED", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_CREATE Handler
 *****************************/

type guildCreateHandlers struct {
	logger Logger
	handlerGroup[GuildCreateEvent]
}

func (h *guildCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildCreateEvent{ShardID: shardID}

	if err := json.Unmarshal(data, &evt.Guild); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_CREATE", "error", err)
		return
	}

	if cache != nil {
		flags := cache.CacheFlags()
		if flags.Has(CacheFlagGuilds) {
			cache.AddGuild(ctx, evt.Guild.Guild)
		}
		if flags.Has(CacheFlagChannels) {
			for i := range len(evt.Guild.Channels) {
				cache.AddChannel(ctx, evt.Guild.Channels[i])
			}
		}
		if flags.Has(CacheFlagRoles) {
			for i := range len(evt.Guild.Roles) {
				cache.AddRole(ctx, evt.Guild.Roles[i])
			}
		}
		if flags.Has(CacheFlagVoiceStates) {
			for i := range len(evt.Guild.VoiceStates) {
				cache.AddVoiceState(ctx, evt.Guild.VoiceStates[i])
			}
		}
		if flags.Has(CacheFlagMembers) {
			for i := range len(evt.Guild.Members) {
				cache.AddMember(ctx, evt.Guild.Members[i].Member)
			}
		}
		if flags.Has(CacheFlagUsers) {
			for i := range len(evt.Guild.Members) {
				cache.AddUser(ctx, evt.Guild.Members[i].User)
			}
		}
		if flags.Has(CacheFlagChannels) {
			for i := range len(evt.Guild.Threads) {
				cache.AddChannel(ctx, &evt.Guild.Threads[i])
			}
		}
		if flags.Has(CacheFlagStageInstances) {
			for i := range len(evt.Guild.StageInstances) {
				cache.AddStageInstance(ctx, evt.Guild.StageInstances[i])
			}
		}
		if flags.Has(CacheFlagEmojis) {
			for i := range len(evt.Guild.Emojis) {
				evt.Guild.Emojis[i].GuildID = evt.Guild.ID
				cache.AddEmoji(ctx, evt.Guild.Emojis[i])
			}
		}
		if flags.Has(CacheFlagStickers) {
			for i := range len(evt.Guild.Stickers) {
				evt.Guild.Stickers[i].GuildID = evt.Guild.ID
				cache.AddSticker(ctx, evt.Guild.Stickers[i])
			}
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_UPDATE Handler
 *****************************/

type guildUpdateHandlers struct {
	logger Logger
	handlerGroup[GuildUpdateEvent]
}

func (h *guildUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt.NewGuild); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_UPDATE", "error", err)
		return
	}

	if cache != nil {
		if oldGuild, ok := cache.GetGuild(ctx, evt.NewGuild.ID); ok {
			evt.OldGuild = oldGuild
		}
		if cache.CacheFlags().Has(CacheFlagGuilds) {
			cache.AddGuild(ctx, evt.NewGuild)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_DELETE Handler
 *****************************/

type guildDeleteHandlers struct {
	logger Logger
	handlerGroup[GuildDeleteEvent]
}

func (h *guildDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_DELETE", "error", err)
		return
	}

	if cache != nil {
		if evt.Unavailable {
			if cache.CacheFlags().Has(CacheFlagGuilds) {
				if existing, ok := cache.GetGuild(ctx, evt.ID); ok {
					existing.Unavailable = true
					cache.AddGuild(ctx, existing)
				}
			}
		} else {
			cache.DelGuild(ctx, evt.ID)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   CHANNEL_CREATE Handler
 *****************************/

type channelCreateHandlers struct {
	logger Logger
	handlerGroup[ChannelCreateEvent]
}

func (h *channelCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ChannelCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "CHANNEL_CREATE", "error", err)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagChannels) {
		cache.AddChannel(ctx, evt.Channel)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   CHANNEL_UPDATE Handler
 *****************************/

type channelUpdateHandlers struct {
	logger Logger
	handlerGroup[ChannelUpdateEvent]
}

func (h *channelUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ChannelUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "CHANNEL_UPDATE", "error", err)
		return
	}

	if cache != nil {
		if evt.NewChannel != nil {
			if oldCh, ok := cache.GetChannel(ctx, evt.NewChannel.GetID()); ok {
				evt.OldChannel = oldCh
			}
		}
		if cache.CacheFlags().Has(CacheFlagChannels) {
			cache.AddChannel(ctx, evt.NewChannel)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   CHANNEL_DELETE Handler
 *****************************/

type channelDeleteHandlers struct {
	logger Logger
	handlerGroup[ChannelDeleteEvent]
}

func (h *channelDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ChannelDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "CHANNEL_DELETE", "error", err)
		return
	}

	if cache != nil && evt.Channel != nil {
		cache.DelChannel(ctx, evt.Channel.GetID())
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   CHANNEL_PINS_UPDATE Handler
 *****************************/

type channelPinsUpdateHandlers struct {
	logger Logger
	handlerGroup[ChannelPinsUpdateEvent]
}

func (h *channelPinsUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ChannelPinsUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "CHANNEL_PINS_UPDATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   THREAD_CREATE Handler
 *****************************/

type threadCreateHandlers struct {
	logger Logger
	handlerGroup[ThreadCreateEvent]
}

func (h *threadCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ThreadCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "THREAD_CREATE", "error", err)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagChannels) && evt.Thread != nil {
		cache.AddChannel(ctx, evt.Thread)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   THREAD_UPDATE Handler
 *****************************/

type threadUpdateHandlers struct {
	logger Logger
	handlerGroup[ThreadUpdateEvent]
}

func (h *threadUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ThreadUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "THREAD_UPDATE", "error", err)
		return
	}

	if cache != nil {
		if evt.NewThread != nil {
			if oldCh, ok := cache.GetChannel(ctx, evt.NewThread.ID); ok {
				if tc, ok := oldCh.(*ThreadChannel); ok {
					evt.OldThread = tc
				}
			}
		}
		if cache.CacheFlags().Has(CacheFlagChannels) && evt.NewThread != nil {
			cache.AddChannel(ctx, evt.NewThread)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   THREAD_DELETE Handler
 *****************************/

type threadDeleteHandlers struct {
	logger Logger
	handlerGroup[ThreadDeleteEvent]
}

func (h *threadDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ThreadDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "THREAD_DELETE", "error", err)
		return
	}

	if cache != nil {
		cache.DelChannel(ctx, evt.ID)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   THREAD_LIST_SYNC Handler
 *****************************/

type threadListSyncHandlers struct {
	logger Logger
	handlerGroup[ThreadListSyncEvent]
}

func (h *threadListSyncHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ThreadListSyncEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "THREAD_LIST_SYNC", "error", err)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagChannels) {
		for i := range evt.Threads {
			if evt.Threads[i].GuildID == 0 {
				evt.Threads[i].GuildID = evt.GuildID
			}
			cache.AddChannel(ctx, &evt.Threads[i])
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   THREAD_MEMBER_UPDATE Handler
 *****************************/

type threadMemberUpdateHandlers struct {
	logger Logger
	handlerGroup[ThreadMemberUpdateEvent]
}

func (h *threadMemberUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ThreadMemberUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "THREAD_MEMBER_UPDATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   THREAD_MEMBERS_UPDATE Handler
 *****************************/

type threadMembersUpdateHandlers struct {
	logger Logger
	handlerGroup[ThreadMembersUpdateEvent]
}

func (h *threadMembersUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ThreadMembersUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "THREAD_MEMBERS_UPDATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_MEMBER_ADD Handler
 *****************************/

type guildMemberAddHandlers struct {
	logger Logger
	handlerGroup[GuildMemberAddEvent]
}

func (h *guildMemberAddHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildMemberAddEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_MEMBER_ADD", "error", err)
		return
	}

	if cache != nil {
		if cache.CacheFlags().Has(CacheFlagMembers) {
			cache.AddMember(ctx, evt.Member.Member)
		}
		if cache.CacheFlags().Has(CacheFlagUsers) {
			cache.AddUser(ctx, evt.Member.User)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_MEMBER_UPDATE Handler
 *****************************/

type guildMemberUpdateHandlers struct {
	logger Logger
	handlerGroup[GuildMemberUpdateEvent]
}

func (h *guildMemberUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildMemberUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_MEMBER_UPDATE", "error", err)
		return
	}

	evt.NewMember = Member{
		ID:                         evt.User.ID,
		GuildID:                    evt.GuildID,
		Nickname:                   evt.Nick,
		Avatar:                     evt.Avatar,
		Banner:                     evt.Banner,
		RoleIDs:                    evt.Roles,
		JoinedAt:                   evt.JoinedAt,
		PremiumSince:               evt.PremiumSince,
		Deaf:                       evt.Deaf,
		Mute:                       evt.Mute,
		Pending:                    evt.Pending,
		CommunicationDisabledUntil: evt.CommunicationDisabledUntil,
		Flags:                      evt.Flags,
		AvatarDecorationData:       evt.AvatarDecorationData,
	}

	if cache != nil {
		if oldMember, ok := cache.GetMember(ctx, evt.GuildID, evt.User.ID); ok {
			evt.OldMember = oldMember
		}
		if cache.CacheFlags().Has(CacheFlagMembers) {
			cache.AddMember(ctx, evt.NewMember)
		}
		if cache.CacheFlags().Has(CacheFlagUsers) {
			cache.AddUser(ctx, evt.User)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_MEMBER_REMOVE Handler
 *****************************/

type guildMemberRemoveHandlers struct {
	logger Logger
	handlerGroup[GuildMemberRemoveEvent]
}

func (h *guildMemberRemoveHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildMemberRemoveEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_MEMBER_REMOVE", "error", err)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagMembers) {
		cache.DelMember(ctx, evt.GuildID, evt.User.ID)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_MEMBERS_CHUNK Handler
 *****************************/

type guildMembersChunkHandlers struct {
	logger Logger
	handlerGroup[GuildMembersChunkEvent]
}

func (h *guildMembersChunkHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildMembersChunkEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_MEMBERS_CHUNK", "error", err)
		return
	}

	if cache != nil {
		if cache.CacheFlags().Has(CacheFlagMembers) {
			for i := range len(evt.Members) {
				cache.AddMember(ctx, evt.Members[i].Member)
			}
		}
		if cache.CacheFlags().Has(CacheFlagUsers) {
			for i := range len(evt.Members) {
				cache.AddUser(ctx, evt.Members[i].User)
			}
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_ROLE_CREATE Handler
 *****************************/

type guildRoleCreateHandlers struct {
	logger Logger
	handlerGroup[GuildRoleCreateEvent]
}

func (h *guildRoleCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildRoleCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_ROLE_CREATE", "error", err)
		return
	}

	evt.Role.GuildID = evt.GuildID
	if cache != nil && cache.CacheFlags().Has(CacheFlagRoles) {
		cache.AddRole(ctx, evt.Role)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_ROLE_UPDATE Handler
 *****************************/

type guildRoleUpdateHandlers struct {
	logger Logger
	handlerGroup[GuildRoleUpdateEvent]
}

func (h *guildRoleUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildRoleUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_ROLE_UPDATE", "error", err)
		return
	}

	evt.NewRole.GuildID = evt.GuildID
	if cache != nil {
		if oldRole, ok := cache.GetRole(ctx, evt.NewRole.ID); ok {
			evt.OldRole = oldRole
		}
		if cache.CacheFlags().Has(CacheFlagRoles) {
			cache.AddRole(ctx, evt.NewRole)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_ROLE_DELETE Handler
 *****************************/

type guildRoleDeleteHandlers struct {
	logger Logger
	handlerGroup[GuildRoleDeleteEvent]
}

func (h *guildRoleDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildRoleDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_ROLE_DELETE", "error", err)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagRoles) {
		cache.DelRole(ctx, evt.GuildID, evt.RoleID)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_EMOJIS_UPDATE Handler
 *****************************/

type guildEmojisUpdateHandlers struct {
	logger Logger
	handlerGroup[GuildEmojisUpdateEvent]
}

func (h *guildEmojisUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildEmojisUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_EMOJIS_UPDATE", "error", err)
		return
	}

	if cache != nil {
		if oldMap, ok := cache.GetGuildEmojis(ctx, evt.GuildID); ok {
			oldEmojis := make([]Emoji, 0, len(oldMap))
			newIDs := make(map[Snowflake]struct{}, len(evt.NewEmojis))
			for i := range evt.NewEmojis {
				newIDs[evt.NewEmojis[i].ID] = struct{}{}
			}
			for id, oldEmoji := range oldMap {
				oldEmojis = append(oldEmojis, oldEmoji)
				if _, exists := newIDs[id]; !exists && cache.CacheFlags().Has(CacheFlagEmojis) {
					cache.DelEmoji(ctx, evt.GuildID, id)
				}
			}
			evt.OldEmojis = oldEmojis
		}
		if cache.CacheFlags().Has(CacheFlagEmojis) {
			for i := range len(evt.NewEmojis) {
				evt.NewEmojis[i].GuildID = evt.GuildID
				cache.AddEmoji(ctx, evt.NewEmojis[i])
			}
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_STICKERS_UPDATE Handler
 *****************************/

type guildStickersUpdateHandlers struct {
	logger Logger
	handlerGroup[GuildStickersUpdateEvent]
}

func (h *guildStickersUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildStickersUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_STICKERS_UPDATE", "error", err)
		return
	}

	if cache != nil {
		if oldMap, ok := cache.GetGuildStickers(ctx, evt.GuildID); ok {
			oldStickers := make([]Sticker, 0, len(oldMap))
			newIDs := make(map[Snowflake]struct{}, len(evt.NewStickers))
			for i := range evt.NewStickers {
				newIDs[evt.NewStickers[i].ID] = struct{}{}
			}
			for id, oldSticker := range oldMap {
				oldStickers = append(oldStickers, oldSticker)
				if _, exists := newIDs[id]; !exists && cache.CacheFlags().Has(CacheFlagStickers) {
					cache.DelSticker(ctx, evt.GuildID, id)
				}
			}
			evt.OldStickers = oldStickers
		}
		if cache.CacheFlags().Has(CacheFlagStickers) {
			for i := range len(evt.NewStickers) {
				evt.NewStickers[i].GuildID = evt.GuildID
				cache.AddSticker(ctx, evt.NewStickers[i])
			}
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_INTEGRATIONS_UPDATE Handler
 *****************************/

type guildIntegrationsUpdateHandlers struct {
	logger Logger
	handlerGroup[GuildIntegrationsUpdateEvent]
}

func (h *guildIntegrationsUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildIntegrationsUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_INTEGRATIONS_UPDATE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_AUDIT_LOG_ENTRY_CREATE Handler
 *****************************/

type guildAuditLogEntryCreateHandlers struct {
	logger Logger
	handlerGroup[GuildAuditLogEntryCreateEvent]
}

func (h *guildAuditLogEntryCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildAuditLogEntryCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_AUDIT_LOG_ENTRY_CREATE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_BAN_ADD Handler
 *****************************/

type guildBanAddHandlers struct {
	logger Logger
	handlerGroup[GuildBanAddEvent]
}

func (h *guildBanAddHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildBanAddEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_BAN_ADD", "error", err)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagMembers) && evt.User.ID != 0 {
		cache.DelMember(ctx, evt.GuildID, evt.User.ID)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_BAN_REMOVE Handler
 *****************************/

type guildBanRemoveHandlers struct {
	logger Logger
	handlerGroup[GuildBanRemoveEvent]
}

func (h *guildBanRemoveHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildBanRemoveEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "GUILD_BAN_REMOVE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_SCHEDULED_EVENT_CREATE Handler
 *****************************/

type guildScheduledEventCreateHandlers struct {
	logger Logger
	handlerGroup[GuildScheduledEventCreateEvent]
}

func (h *guildScheduledEventCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildScheduledEventCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_SCHEDULED_EVENT_CREATE",
			"error",
			err,
		)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagGuildScheduledEvents) {
		cache.AddGuildScheduledEvent(ctx, evt.GuildScheduledEvent)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_SCHEDULED_EVENT_UPDATE Handler
 *****************************/

type guildScheduledEventUpdateHandlers struct {
	logger Logger
	handlerGroup[GuildScheduledEventUpdateEvent]
}

func (h *guildScheduledEventUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildScheduledEventUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_SCHEDULED_EVENT_UPDATE",
			"error",
			err,
		)
		return
	}

	if cache != nil {
		if oldEvt, ok := cache.GetGuildScheduledEvent(ctx, evt.NewGuildScheduledEvent.ID); ok {
			evt.OldGuildScheduledEvent = oldEvt
		}
		if cache.CacheFlags().Has(CacheFlagGuildScheduledEvents) {
			cache.AddGuildScheduledEvent(ctx, evt.NewGuildScheduledEvent)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_SCHEDULED_EVENT_DELETE Handler
 *****************************/

type guildScheduledEventDeleteHandlers struct {
	logger Logger
	handlerGroup[GuildScheduledEventDeleteEvent]
}

func (h *guildScheduledEventDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildScheduledEventDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_SCHEDULED_EVENT_DELETE",
			"error",
			err,
		)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagGuildScheduledEvents) {
		cache.DelGuildScheduledEvent(ctx, evt.ID)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_SCHEDULED_EVENT_USER_ADD Handler
 *****************************/

type guildScheduledEventUserAddHandlers struct {
	logger Logger
	handlerGroup[GuildScheduledEventUserAddEvent]
}

func (h *guildScheduledEventUserAddHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildScheduledEventUserAddEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_SCHEDULED_EVENT_USER_ADD",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_SCHEDULED_EVENT_USER_REMOVE Handler
 *****************************/

type guildScheduledEventUserRemoveHandlers struct {
	logger Logger
	handlerGroup[GuildScheduledEventUserRemoveEvent]
}

func (h *guildScheduledEventUserRemoveHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildScheduledEventUserRemoveEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_SCHEDULED_EVENT_USER_REMOVE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_SOUNDBOARD_SOUND_CREATE Handler
 *****************************/

type guildSoundboardSoundCreateHandlers struct {
	logger Logger
	handlerGroup[GuildSoundboardSoundCreateEvent]
}

func (h *guildSoundboardSoundCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildSoundboardSoundCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_SOUNDBOARD_SOUND_CREATE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_SOUNDBOARD_SOUND_UPDATE Handler
 *****************************/

type guildSoundboardSoundUpdateHandlers struct {
	logger Logger
	handlerGroup[GuildSoundboardSoundUpdateEvent]
}

func (h *guildSoundboardSoundUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildSoundboardSoundUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_SOUNDBOARD_SOUND_UPDATE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_SOUNDBOARD_SOUND_DELETE Handler
 *****************************/

type guildSoundboardSoundDeleteHandlers struct {
	logger Logger
	handlerGroup[GuildSoundboardSoundDeleteEvent]
}

func (h *guildSoundboardSoundDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildSoundboardSoundDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_SOUNDBOARD_SOUND_DELETE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GUILD_SOUNDBOARD_SOUNDS_UPDATE Handler
 *****************************/

type guildSoundboardSoundsUpdateHandlers struct {
	logger Logger
	handlerGroup[GuildSoundboardSoundsUpdateEvent]
}

func (h *guildSoundboardSoundsUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GuildSoundboardSoundsUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GUILD_SOUNDBOARD_SOUNDS_UPDATE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   SOUNDBOARD_SOUNDS Handler
 *****************************/

type soundboardSoundsHandlers struct {
	logger Logger
	handlerGroup[SoundboardSoundsEvent]
}

func (h *soundboardSoundsHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := SoundboardSoundsEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "SOUNDBOARD_SOUNDS", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   INTEGRATION_CREATE Handler
 *****************************/

type integrationCreateHandlers struct {
	logger Logger
	handlerGroup[IntegrationCreateEvent]
}

func (h *integrationCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := IntegrationCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "INTEGRATION_CREATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   INTEGRATION_UPDATE Handler
 *****************************/

type integrationUpdateHandlers struct {
	logger Logger
	handlerGroup[IntegrationUpdateEvent]
}

func (h *integrationUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := IntegrationUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "INTEGRATION_UPDATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   INTEGRATION_DELETE Handler
 *****************************/

type integrationDeleteHandlers struct {
	logger Logger
	handlerGroup[IntegrationDeleteEvent]
}

func (h *integrationDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := IntegrationDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "INTEGRATION_DELETE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   INTERACTION_CREATE Handler
 *****************************/

type interactionCreateHandlers struct {
	logger Logger
	handlerGroup[InteractionCreateEvent]
}

func (h *interactionCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := InteractionCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "INTERACTION_CREATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   INVITE_CREATE Handler
 *****************************/

type inviteCreateHandlers struct {
	logger Logger
	handlerGroup[InviteCreateEvent]
}

func (h *inviteCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := InviteCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "INVITE_CREATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   INVITE_DELETE Handler
 *****************************/

type inviteDeleteHandlers struct {
	logger Logger
	handlerGroup[InviteDeleteEvent]
}

func (h *inviteDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := InviteDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "INVITE_DELETE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   MESSAGE_CREATE Handler
 *****************************/

type messageCreateHandlers struct {
	logger Logger
	handlerGroup[MessageCreateEvent]
}

func (h *messageCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := MessageCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt.Message); err != nil {
		h.logger.Error("failed parsing event data", "event", "MESSAGE_CREATE", "error", err)
		return
	}

	if cache != nil {
		if cache.CacheFlags().Has(CacheFlagMessages) {
			cache.AddMessage(ctx, evt.Message)
		}
		if cache.CacheFlags().Has(CacheFlagUsers) &&
			evt.Message.Author.ID != 0 &&
			evt.Message.WebhookID == 0 {
			cache.AddUser(ctx, evt.Message.Author)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   MESSAGE_UPDATE Handler
 *****************************/

type messageUpdateHandlers struct {
	logger Logger
	handlerGroup[MessageUpdateEvent]
}

func (h *messageUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := MessageUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt.NewMessage); err != nil {
		h.logger.Error("failed parsing event data", "event", "MESSAGE_UPDATE", "error", err)
		return
	}

	if cache != nil {
		toCache := evt.NewMessage
		if oldMsg, ok := cache.GetMessage(ctx, evt.NewMessage.ID); ok {
			evt.OldMessage = oldMsg
			var present map[string]json.RawMessage
			_ = json.Unmarshal(data, &present)
			has := func(key string) bool {
				_, exists := present[key]
				return exists
			}
			if !has("channel_id") {
				toCache.ChannelID = oldMsg.ChannelID
			}
			if !has("guild_id") {
				toCache.GuildID = oldMsg.GuildID
			}
			if !has("author") {
				toCache.Author = oldMsg.Author
			}
			if !has("content") {
				toCache.Content = oldMsg.Content
			}
			if !has("timestamp") {
				toCache.Timestamp = oldMsg.Timestamp
			}
			if !has("edited_timestamp") {
				toCache.EditedTimestamp = oldMsg.EditedTimestamp
			}
			if !has("tts") {
				toCache.TTS = oldMsg.TTS
			}
			if !has("mention_everyone") {
				toCache.MentionEveryone = oldMsg.MentionEveryone
			}
			if !has("mentions") {
				toCache.Mentions = oldMsg.Mentions
			}
			if !has("mention_roles") {
				toCache.MentionRoles = oldMsg.MentionRoles
			}
			if !has("mention_channels") {
				toCache.MentionChannels = oldMsg.MentionChannels
			}
			if !has("attachments") {
				toCache.Attachments = oldMsg.Attachments
			}
			if !has("embeds") {
				toCache.Embeds = oldMsg.Embeds
			}
			if !has("reactions") {
				toCache.Reactions = oldMsg.Reactions
			}
			if !has("nonce") {
				toCache.Nonce = oldMsg.Nonce
			}
			if !has("pinned") {
				toCache.Pinned = oldMsg.Pinned
			}
			if !has("webhook_id") {
				toCache.WebhookID = oldMsg.WebhookID
			}
			if !has("type") {
				toCache.Type = oldMsg.Type
			}
			if !has("activity") {
				toCache.Activity = oldMsg.Activity
			}
			if !has("application") {
				toCache.Application = oldMsg.Application
			}
			if !has("application_id") {
				toCache.ApplicationID = oldMsg.ApplicationID
			}
			if !has("flags") {
				toCache.Flags = oldMsg.Flags
			}
			if !has("message_reference") {
				toCache.MessageReference = oldMsg.MessageReference
			}
			if !has("message_snapshots") {
				toCache.MessageSnapshots = oldMsg.MessageSnapshots
			}
			if !has("referenced_message") {
				toCache.ReferencedMessage = oldMsg.ReferencedMessage
			}
			if !has("interaction_metadata") {
				toCache.InteractionMetadata = oldMsg.InteractionMetadata
			}
			if !has("thread") {
				toCache.Thread = oldMsg.Thread
			}
			if !has("components") {
				toCache.Components = oldMsg.Components
			}
			if !has("sticker_items") {
				toCache.StickerItems = oldMsg.StickerItems
			}
			if !has("position") {
				toCache.Position = oldMsg.Position
			}
			if !has("poll") {
				toCache.Poll = oldMsg.Poll
			}
			if !has("call") {
				toCache.Call = oldMsg.Call
			}
			if !has("actor") {
				toCache.Actor = oldMsg.Actor
			}
		}
		if cache.CacheFlags().Has(CacheFlagMessages) {
			cache.AddMessage(ctx, toCache)
		}
		if cache.CacheFlags().Has(CacheFlagUsers) &&
			toCache.Author.ID != 0 &&
			toCache.WebhookID == 0 {
			cache.AddUser(ctx, toCache.Author)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   MESSAGE_DELETE Handler
 *****************************/

type messageDeleteHandlers struct {
	logger Logger
	handlerGroup[MessageDeleteEvent]
}

func (h *messageDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := MessageDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt.Message); err != nil {
		h.logger.Error("failed parsing event data", "event", "MESSAGE_DELETE", "error", err)
		return
	}

	if cache != nil {
		if msg, ok := cache.GetMessage(ctx, evt.Message.ID); ok {
			evt.Message = msg
		}
		cache.DelMessage(ctx, evt.Message.ID)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   MESSAGE_DELETE_BULK Handler
 *****************************/

type messageDeleteBulkHandlers struct {
	logger Logger
	handlerGroup[MessageDeleteBulkEvent]
}

func (h *messageDeleteBulkHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := MessageDeleteBulkEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "MESSAGE_DELETE_BULK", "error", err)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagMessages) {
		for _, id := range evt.IDs {
			cache.DelMessage(ctx, id)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   MESSAGE_REACTION_ADD Handler
 *****************************/

type messageReactionAddHandlers struct {
	logger Logger
	handlerGroup[MessageReactionAddEvent]
}

func (h *messageReactionAddHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := MessageReactionAddEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "MESSAGE_REACTION_ADD", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   MESSAGE_REACTION_REMOVE Handler
 *****************************/

type messageReactionRemoveHandlers struct {
	logger Logger
	handlerGroup[MessageReactionRemoveEvent]
}

func (h *messageReactionRemoveHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := MessageReactionRemoveEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"MESSAGE_REACTION_REMOVE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   MESSAGE_REACTION_REMOVE_ALL Handler
 *****************************/

type messageReactionRemoveAllHandlers struct {
	logger Logger
	handlerGroup[MessageReactionRemoveAllEvent]
}

func (h *messageReactionRemoveAllHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := MessageReactionRemoveAllEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"MESSAGE_REACTION_REMOVE_ALL",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   MESSAGE_REACTION_REMOVE_EMOJI Handler
 *****************************/

type messageReactionRemoveEmojiHandlers struct {
	logger Logger
	handlerGroup[MessageReactionRemoveEmojiEvent]
}

func (h *messageReactionRemoveEmojiHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := MessageReactionRemoveEmojiEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"MESSAGE_REACTION_REMOVE_EMOJI",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   MESSAGE_POLL_VOTE_ADD Handler
 *****************************/

type messagePollVoteAddHandlers struct {
	logger Logger
	handlerGroup[MessagePollVoteAddEvent]
}

func (h *messagePollVoteAddHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := MessagePollVoteAddEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "MESSAGE_POLL_VOTE_ADD", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   MESSAGE_POLL_VOTE_REMOVE Handler
 *****************************/

type messagePollVoteRemoveHandlers struct {
	logger Logger
	handlerGroup[MessagePollVoteRemoveEvent]
}

func (h *messagePollVoteRemoveHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := MessagePollVoteRemoveEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"MESSAGE_POLL_VOTE_REMOVE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   PRESENCE_UPDATE Handler
 *****************************/

type presenceUpdateHandlers struct {
	logger Logger
	handlerGroup[PresenceUpdateEvent]
}

func (h *presenceUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := PresenceUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "PRESENCE_UPDATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   STAGE_INSTANCE_CREATE Handler
 *****************************/

type stageInstanceCreateHandlers struct {
	logger Logger
	handlerGroup[StageInstanceCreateEvent]
}

func (h *stageInstanceCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := StageInstanceCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "STAGE_INSTANCE_CREATE", "error", err)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagStageInstances) {
		cache.AddStageInstance(ctx, evt.StageInstance)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   STAGE_INSTANCE_UPDATE Handler
 *****************************/

type stageInstanceUpdateHandlers struct {
	logger Logger
	handlerGroup[StageInstanceUpdateEvent]
}

func (h *stageInstanceUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := StageInstanceUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "STAGE_INSTANCE_UPDATE", "error", err)
		return
	}

	if cache != nil {
		if oldStage, ok := cache.GetStageInstance(ctx, evt.NewStageInstance.ChannelID); ok {
			evt.OldStageInstance = oldStage
		}
		if cache.CacheFlags().Has(CacheFlagStageInstances) {
			cache.AddStageInstance(ctx, evt.NewStageInstance)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   STAGE_INSTANCE_DELETE Handler
 *****************************/

type stageInstanceDeleteHandlers struct {
	logger Logger
	handlerGroup[StageInstanceDeleteEvent]
}

func (h *stageInstanceDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := StageInstanceDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "STAGE_INSTANCE_DELETE", "error", err)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagStageInstances) {
		cache.DelStageInstance(ctx, evt.ChannelID)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   SUBSCRIPTION_CREATE Handler
 *****************************/

type subscriptionCreateHandlers struct {
	logger Logger
	handlerGroup[SubscriptionCreateEvent]
}

func (h *subscriptionCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := SubscriptionCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "SUBSCRIPTION_CREATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   SUBSCRIPTION_UPDATE Handler
 *****************************/

type subscriptionUpdateHandlers struct {
	logger Logger
	handlerGroup[SubscriptionUpdateEvent]
}

func (h *subscriptionUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := SubscriptionUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "SUBSCRIPTION_UPDATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   SUBSCRIPTION_DELETE Handler
 *****************************/

type subscriptionDeleteHandlers struct {
	logger Logger
	handlerGroup[SubscriptionDeleteEvent]
}

func (h *subscriptionDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := SubscriptionDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "SUBSCRIPTION_DELETE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   TYPING_START Handler
 *****************************/

type typingStartHandlers struct {
	logger Logger
	handlerGroup[TypingStartEvent]
}

func (h *typingStartHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := TypingStartEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "TYPING_START", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   USER_UPDATE Handler
 *****************************/

type userUpdateHandlers struct {
	logger Logger
	handlerGroup[UserUpdateEvent]
}

func (h *userUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := UserUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "USER_UPDATE", "error", err)
		return
	}

	if cache != nil {
		if oldUser, ok := cache.GetUser(ctx, evt.NewUser.ID); ok {
			evt.OldUser = oldUser
		}
		if cache.CacheFlags().Has(CacheFlagUsers) {
			cache.AddUser(ctx, evt.NewUser)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   VOICE_CHANNEL_EFFECT_SEND Handler
 *****************************/

type voiceChannelEffectSendHandlers struct {
	logger Logger
	handlerGroup[VoiceChannelEffectSendEvent]
}

func (h *voiceChannelEffectSendHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := VoiceChannelEffectSendEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"VOICE_CHANNEL_EFFECT_SEND",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   VOICE_STATE_UPDATE Handler
 *****************************/

type voiceStateUpdateHandlers struct {
	logger Logger
	handlerGroup[VoiceStateUpdateEvent]
}

func (h *voiceStateUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := VoiceStateUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "VOICE_STATE_UPDATE", "error", err)
		return
	}

	if cache != nil {
		if oldState, ok := cache.GetVoiceState(ctx, evt.NewState.GuildID, evt.NewState.UserID); ok {
			evt.OldState = GatewayVoiceState{VoiceState: oldState}
		}
		if cache.CacheFlags().Has(CacheFlagVoiceStates) {
			if evt.NewState.ChannelID == 0 {
				cache.DelVoiceState(ctx, evt.NewState.GuildID, evt.NewState.UserID)
			} else {
				cache.AddVoiceState(ctx, evt.NewState.VoiceState)
			}
		}
		if evt.NewState.Member.ID != 0 && cache.CacheFlags().Has(CacheFlagMembers) {
			cache.AddMember(ctx, evt.NewState.Member.Member)
		}
		if evt.NewState.Member.User.ID != 0 && cache.CacheFlags().Has(CacheFlagUsers) {
			cache.AddUser(ctx, evt.NewState.Member.User)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   VOICE_SERVER_UPDATE Handler
 *****************************/

type voiceServerUpdateHandlers struct {
	logger Logger
	handlerGroup[VoiceServerUpdateEvent]
}

func (h *voiceServerUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := VoiceServerUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "VOICE_SERVER_UPDATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   WEBHOOKS_UPDATE Handler
 *****************************/

type webhooksUpdateHandlers struct {
	logger Logger
	handlerGroup[WebhooksUpdateEvent]
}

func (h *webhooksUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := WebhooksUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "WEBHOOKS_UPDATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   APPLICATION_COMMAND_PERMISSIONS_UPDATE Handler
 *****************************/

type applicationCommandPermissionsUpdateHandlers struct {
	logger Logger
	handlerGroup[ApplicationCommandPermissionsUpdateEvent]
}

func (h *applicationCommandPermissionsUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ApplicationCommandPermissionsUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"APPLICATION_COMMAND_PERMISSIONS_UPDATE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   AUTO_MODERATION_RULE_CREATE Handler
 *****************************/

type autoModerationRuleCreateHandlers struct {
	logger Logger
	handlerGroup[AutoModerationRuleCreateEvent]
}

func (h *autoModerationRuleCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := AutoModerationRuleCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"AUTO_MODERATION_RULE_CREATE",
			"error",
			err,
		)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagAutoModerationRules) {
		cache.AddAutoModerationRule(ctx, evt.AutoModerationRule)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   AUTO_MODERATION_RULE_UPDATE Handler
 *****************************/

type autoModerationRuleUpdateHandlers struct {
	logger Logger
	handlerGroup[AutoModerationRuleUpdateEvent]
}

func (h *autoModerationRuleUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := AutoModerationRuleUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"AUTO_MODERATION_RULE_UPDATE",
			"error",
			err,
		)
		return
	}

	if cache != nil {
		if oldRule, ok := cache.GetAutoModerationRule(ctx, evt.NewAutoModerationRule.ID); ok {
			evt.OldAutoModerationRule = oldRule
		}
		if cache.CacheFlags().Has(CacheFlagAutoModerationRules) {
			cache.AddAutoModerationRule(ctx, evt.NewAutoModerationRule)
		}
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   AUTO_MODERATION_RULE_DELETE Handler
 *****************************/

type autoModerationRuleDeleteHandlers struct {
	logger Logger
	handlerGroup[AutoModerationRuleDeleteEvent]
}

func (h *autoModerationRuleDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := AutoModerationRuleDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"AUTO_MODERATION_RULE_DELETE",
			"error",
			err,
		)
		return
	}

	if cache != nil && cache.CacheFlags().Has(CacheFlagAutoModerationRules) {
		cache.DelAutoModerationRule(ctx, evt.GuildID, evt.ID)
	}

	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   AUTO_MODERATION_ACTION_EXECUTION Handler
 *****************************/

type autoModerationActionExecutionHandlers struct {
	logger Logger
	handlerGroup[AutoModerationActionExecutionEvent]
}

func (h *autoModerationActionExecutionHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := AutoModerationActionExecutionEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"AUTO_MODERATION_ACTION_EXECUTION",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   ENTITLEMENT_CREATE Handler
 *****************************/

type entitlementCreateHandlers struct {
	logger Logger
	handlerGroup[EntitlementCreateEvent]
}

func (h *entitlementCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := EntitlementCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "ENTITLEMENT_CREATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   ENTITLEMENT_UPDATE Handler
 *****************************/

type entitlementUpdateHandlers struct {
	logger Logger
	handlerGroup[EntitlementUpdateEvent]
}

func (h *entitlementUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := EntitlementUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "ENTITLEMENT_UPDATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   ENTITLEMENT_DELETE Handler
 *****************************/

type entitlementDeleteHandlers struct {
	logger Logger
	handlerGroup[EntitlementDeleteEvent]
}

func (h *entitlementDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := EntitlementDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "ENTITLEMENT_DELETE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   CHANNEL_INFO Handler
 *****************************/

type channelInfoHandlers struct {
	logger Logger
	handlerGroup[ChannelInfoEvent]
}

func (h *channelInfoHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ChannelInfoEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "CHANNEL_INFO", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   VOICE_CHANNEL_STATUS_UPDATE Handler
 *****************************/

type voiceChannelStatusUpdateHandlers struct {
	logger Logger
	handlerGroup[VoiceChannelStatusUpdateEvent]
}

func (h *voiceChannelStatusUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := VoiceChannelStatusUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"VOICE_CHANNEL_STATUS_UPDATE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   VOICE_CHANNEL_START_TIME_UPDATE Handler
 *****************************/

type voiceChannelStartTimeUpdateHandlers struct {
	logger Logger
	handlerGroup[VoiceChannelStartTimeUpdateEvent]
}

func (h *voiceChannelStartTimeUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := VoiceChannelStartTimeUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"VOICE_CHANNEL_START_TIME_UPDATE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   APPLICATION_AUTHORIZED Handler
 *****************************/

type applicationAuthorizedHandlers struct {
	logger Logger
	handlerGroup[ApplicationAuthorizedEvent]
}

func (h *applicationAuthorizedHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ApplicationAuthorizedEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "APPLICATION_AUTHORIZED", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   APPLICATION_DEAUTHORIZED Handler
 *****************************/

type applicationDeauthorizedHandlers struct {
	logger Logger
	handlerGroup[ApplicationDeauthorizedEvent]
}

func (h *applicationDeauthorizedHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := ApplicationDeauthorizedEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"APPLICATION_DEAUTHORIZED",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   RATE_LIMITED Handler
 *****************************/

type rateLimitedHandlers struct {
	logger Logger
	handlerGroup[RateLimitedEvent]
}

func (h *rateLimitedHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := RateLimitedEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "RATE_LIMITED", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   QUEST_USER_ENROLLMENT Handler
 *****************************/

type questUserEnrollmentHandlers struct {
	logger Logger
	handlerGroup[QuestUserEnrollmentEvent]
}

func (h *questUserEnrollmentHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := QuestUserEnrollmentEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "QUEST_USER_ENROLLMENT", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   LOBBY_MESSAGE_CREATE Handler
 *****************************/

type lobbyMessageCreateHandlers struct {
	logger Logger
	handlerGroup[LobbyMessageCreateEvent]
}

func (h *lobbyMessageCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := LobbyMessageCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "LOBBY_MESSAGE_CREATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   LOBBY_MESSAGE_UPDATE Handler
 *****************************/

type lobbyMessageUpdateHandlers struct {
	logger Logger
	handlerGroup[LobbyMessageUpdateEvent]
}

func (h *lobbyMessageUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := LobbyMessageUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "LOBBY_MESSAGE_UPDATE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   LOBBY_MESSAGE_DELETE Handler
 *****************************/

type lobbyMessageDeleteHandlers struct {
	logger Logger
	handlerGroup[LobbyMessageDeleteEvent]
}

func (h *lobbyMessageDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := LobbyMessageDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error("failed parsing event data", "event", "LOBBY_MESSAGE_DELETE", "error", err)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GAME_DIRECT_MESSAGE_CREATE Handler
 *****************************/

type gameDirectMessageCreateHandlers struct {
	logger Logger
	handlerGroup[GameDirectMessageCreateEvent]
}

func (h *gameDirectMessageCreateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GameDirectMessageCreateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GAME_DIRECT_MESSAGE_CREATE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GAME_DIRECT_MESSAGE_UPDATE Handler
 *****************************/

type gameDirectMessageUpdateHandlers struct {
	logger Logger
	handlerGroup[GameDirectMessageUpdateEvent]
}

func (h *gameDirectMessageUpdateHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GameDirectMessageUpdateEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GAME_DIRECT_MESSAGE_UPDATE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}

/*****************************
 *   GAME_DIRECT_MESSAGE_DELETE Handler
 *****************************/

type gameDirectMessageDeleteHandlers struct {
	logger Logger
	handlerGroup[GameDirectMessageDeleteEvent]
}

func (h *gameDirectMessageDeleteHandlers) handleEvent(
	ctx context.Context,
	cache CacheManager,
	concurrent bool,
	shardID ShardID,
	data []byte,
) {
	evt := GameDirectMessageDeleteEvent{ShardID: shardID}
	if err := json.Unmarshal(data, &evt); err != nil {
		h.logger.Error(
			"failed parsing event data",
			"event",
			"GAME_DIRECT_MESSAGE_DELETE",
			"error",
			err,
		)
		return
	}
	h.dispatch(ctx, evt, concurrent)
}
