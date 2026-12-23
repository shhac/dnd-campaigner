---
name: new-character
description: Create a player character or NPC for a campaign with the user, then write their files. Use when asked to make, add or design a character, party member or NPC.
argument-hint: "[campaign] [pc|npc]"
---

# New character

Work out the campaign and whether this is a player character or an NPC, asking only if it isn't clear. Read `campaigns/README.md`, the campaign's `common/`, `gm/overview.md` and `gm/opening.md`, and the existing party.

Ask with AskUserQuestion, two to four related questions at a time. Offer choices that fit this campaign rather than generic classes. Use the `names` skill for the name. If the user will play in this campaign, don't reveal GM material in your questions.

## Player characters

Settle, in whatever order the conversation goes:

- **Who they are**: concept, people, class, background and what they want
- **What pulls them apart**: an ideal, a bond and a flaw that will cause trouble at the table. Someone with no reason to say no makes a dull party member.
- **What they hide**, and who they'd hide it from
- **How they talk**: enough that two of their lines couldn't be swapped with another character's
- **Ability scores**: standard array, point buy, or `toss 4d6k3 4d6k3 4d6k3 4d6k3 4d6k3 4d6k3`

Work out the numbers, then write three files in `campaigns/{campaign}/party/{kebab-name}/`:

| File | Who reads it | From |
|---|---|---|
| `sheet.md` | the character's player, and the GM | `templates/sheet.md` |
| `appearance.md` | everyone | `templates/appearance.md` |
| `gm.md` | the GM only | `templates/gm.md` |

The sheet is all the player ever learns about their character, so write it from inside the character's head. Test each line with "would they say this about themselves?" Things they're wrong about go in as they believe them, and the truth goes in `gm.md`. So do plans for their arc. Don't write a "doesn't know" list in the sheet: naming a secret tells them it exists.

Finish by having a fresh subagent read only `common/` and the new `sheet.md`, and say what it suspects is really going on. If it names something the character is meant to discover, fix the file that told it.

Keep the Inner Conflict table's shape: the game rolls on it. A low roll always means friction, and each row covers 1 to 20 with no gaps. Move the ranges until the odds match the description. The defaults lean towards friction on purpose, because AI players left alone agree too easily.

## NPCs

Settle their role, what they want, what they fear, how they speak, and what they know. Write `campaigns/{campaign}/gm/npcs/{kebab-name}.md` from `../new-campaign/templates/npc.md`. Skip the stat block unless a fight is likely.
