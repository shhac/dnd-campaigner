---
name: new-campaign
description: Design a new D&D campaign with the user through questions and a proposal, then write its files. Use when asked to create, design or start a new campaign or world.
argument-hint: "[idea or theme]"
---

# New campaign

Design it together, then write it. Read `campaigns/README.md` first: the folder a file sits in decides who can read it, and the game relies on that.

## 1. Find out what they want

Ask with AskUserQuestion, two to four related questions at a time, and follow up on whatever is interesting. Skip what they've already told you. Cover:

- **Tone and genre**, and the feeling they want to end a session with
- **Setting**: original, published or drawn from a real period or culture
- **Scale and length**: one town or a continent, a few sessions or many
- **Themes** to explore, and anything to keep out
- **The party**: how many, strangers or connected, and what brings them together
- **Prose style**: `script`, `novel`, `hybrid` or `minimal`

## 2. Propose

Offer a name, a two-sentence pitch, the threat, the opening situation, two or three factions that want incompatible things, and a three-act shape. If they want to be surprised as a player, ask how much of the plot to show them, and keep the rest out of the conversation. Revise until they approve.

## 3. Write

Create `campaigns/{kebab-name}/` from [templates/](templates/):

| File | From |
|---|---|
| `common/world.md` | `world.md` |
| `common/opening.md` | `common-opening.md` |
| `gm/overview.md`, `gm/opening.md`, `gm/style.md` | `overview.md`, `gm-opening.md`, `style.md` |
| `gm/story-arcs/UNLOCK.md`, `act-1.md` to `act-3.md` | `unlock.md`, `act.md` |
| `gm/npcs/`: the two or three people met first | `npc.md` |
| `gm/locations/`: where it starts | `location.md` |
| `gm/factions/`: each major faction | `faction.md` |
| `gm/items/`: only items that matter to the story | `item.md` |
| `gm/beats/act-1-beats.md` | plan the first session freely: scenes, likely checks with DCs, ways out |
| `gm/mechanics/{name}.md` | only if the campaign has rules of its own |
| `gm/naming-palette.md` | the `names` skill, used for every name |

Leave out sections that have nothing to say. Give the opening a reason for the characters to disagree, not only a reason to cooperate.

Put a secret in the latest act that needs it. The GM isn't given an act until it unlocks, so a twist written into `overview.md` or act 1 is a twist the GM can let slip.

## 4. Check for spoilers

Have a fresh subagent read **only** `common/` and answer: "What do you suspect is really going on?" If it names something the players are meant to discover, fix the file that told it.

Then suggest `/new-character` for the party.
