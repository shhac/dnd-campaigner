---
name: new-character
description: Create a player character or NPC for a campaign with the user, then write their files. Use when asked to make, add or design a character, party member or NPC.
argument-hint: "[campaign] [pc|npc]"
---

Follow `internal/design/guides/character.md`, writing into `campaigns/{campaign}/`.

Ask with AskUserQuestion. Roll dice with `toss 4d6k3`. When the files are written, run `go run ./cmd/campaigner check {campaign}` and fix what it finds, then have a fresh subagent do the spoiler check. For pictures, use the `campaign-art` skill.

`campaigner new` runs the same guide as a conversation of its own, so change the guide rather than this file.
