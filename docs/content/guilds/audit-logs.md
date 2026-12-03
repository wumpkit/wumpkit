---
title: "Audit Logs"
weight: 50
---

# Audit Logs

The server audit log records administrative and moderation events, such as kicked members, created roles, modified channels, and purged messages.

Wumpkit lets you fetch and filter audit log entries to build security monitors, logging bots, or moderation dashboards.

## Fetching Audit Logs

Use `FetchGuildAuditLog` on your client:

```go
package main

import (
	"context"
	"log"

	"github.com/wumpkit/wumpkit"
)

func printRecentAuditEvents(ctx context.Context, client *wumpkit.Client, guildID wumpkit.Snowflake) {
	auditLog, err := client.FetchGuildAuditLog(ctx, guildID, wumpkit.FetchAuditLogOptions{
		Limit: 20,
	})
	if err != nil {
		log.Printf("failed to fetch audit log: %v", err)
		return
	}

	for _, entry := range auditLog.AuditLogEntries {
		log.Printf("Action: %v | Moderator: %s | Target: %s | Reason: %s",
			entry.ActionType,
			entry.UserID,
			entry.TargetID,
			entry.Reason,
		)
	}
}
```

## Filtering by Action Type or Moderator

You can narrow your queries to specific event types or specific users:

```go
// fetch only recent member kicks
kickLogs, err := client.FetchGuildAuditLog(ctx, guildID, wumpkit.FetchAuditLogOptions{
	ActionType: wumpkit.AuditLogEventMemberKick,
	Limit:      10,
})

// fetch actions performed by a specific moderator
moderatorLogs, err := client.FetchGuildAuditLog(ctx, guildID, wumpkit.FetchAuditLogOptions{
	UserID: targetModeratorID,
	Limit:  25,
})
```

## Common Audit Log Events

* `wumpkit.AuditLogEventMemberKick`: A member was kicked.
* `wumpkit.AuditLogEventMemberBanAdd`: A member was banned.
* `wumpkit.AuditLogEventMemberBanRemove`: A ban was lifted.
* `wumpkit.AuditLogEventMemberUpdate`: A member's nickname, timeout, or roles changed.
* `wumpkit.AuditLogEventChannelCreate`: A channel was created.
* `wumpkit.AuditLogEventChannelDelete`: A channel was deleted.
* `wumpkit.AuditLogEventRoleCreate`: A role was created.
* `wumpkit.AuditLogEventRoleDelete`: A role was deleted.
* `wumpkit.AuditLogEventMessageDelete`: Messages were deleted by a moderator.

## Inspecting Changes (`AuditLogChangeKey`)

Each `AuditLogChange` has `Key` (`wumpkit.AuditLogChangeKey`), `OldValue` (`any`), and `NewValue` (`any`). Use `wumpkit.AuditLogChangeKey*` constants when checking what changed:

```go
for _, change := range entry.Changes {
	switch change.Key {
	case wumpkit.AuditLogChangeKeyName:
		oldName, _ := change.OldValue.(string)
		newName, _ := change.NewValue.(string)
		log.Printf("Name changed: %q -> %q", oldName, newName)

	case wumpkit.AuditLogChangeKeyBitrate:
		oldRate, _ := change.OldValue.(float64)
		newRate, _ := change.NewValue.(float64)
		log.Printf("Bitrate changed: %.0f -> %.0f", oldRate, newRate)

	case wumpkit.AuditLogChangeKeyAdd, wumpkit.AuditLogChangeKeyRemove:
		if roles, ok := change.NewValue.([]any); ok {
			for _, item := range roles {
				if r, ok := item.(map[string]any); ok {
					log.Printf("Role update (%s): id=%v name=%v", change.Key, r["id"], r["name"])
				}
			}
		}
	}
}
```

For the full list of all `AuditLogChangeKey` strings and the exact Go type (`string`, `float64`, `bool`, `[]any`, `map[string]any`) to assert on `OldValue` and `NewValue`, see [Interfaces & Dynamic Types: Audit Logs](../../core-concepts/interfaces-and-types/#audit-logs).
