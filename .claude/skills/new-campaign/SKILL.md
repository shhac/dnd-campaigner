---
name: new-campaign
description: Design a new D&D campaign with the user through questions and a proposal, then write its files. Use when asked to create, design or start a new campaign or world.
argument-hint: "[idea or theme]"
---

Follow `internal/design/guides/campaign.md`, writing into `campaigns/{kebab-name}/`. Then suggest `/new-character` for the party.

Ask with AskUserQuestion. Roll dice with `toss 4d6k3`. When the files are written, run `go run ./cmd/campaigner check {campaign}` and fix what it finds, then have a fresh subagent do the spoiler check. For pictures, use the `campaign-art` skill.

`campaigner new` runs the same guide as a conversation of its own, so change the guide rather than this file.
