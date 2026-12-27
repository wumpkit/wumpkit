---
title: "Core Concepts"
weight: 15
---

# Core Concepts

Wumpkit uses Go interfaces, `any` payloads, `json.RawMessage` buffers, and contract panics in a few places where Discord sends dynamic or polymorphic data.

* [Interfaces & Dynamic Types](interfaces-and-types/): Every interface (`Channel`, `Interaction`, `Component`, `ApplicationCommand`, `ApplicationCommandOption`), `any` field, `json.RawMessage` field, dynamic option getter, and builder validation error in Wumpkit.
