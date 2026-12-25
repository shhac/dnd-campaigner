# Designing a campaign

Design it together, then write it. The folder a file sits in decides who can read it, and the game relies on that:

| Path | Read by |
|---|---|
| `common/**` | every player and the Game Master (GM) |
| `party/{character}/appearance.md` | every player and the GM |
| `party/{character}/sheet.md` | that character's player and the GM |
| `party/{character}/gm.md`, `gm/**` | the GM |
| `gm/story-arcs/act-N.md` | the GM, once the game reaches that act |

## 1. Find out what they want

Ask two or three related questions at a time, offer choices, and follow up on whatever is interesting. Skip what they've already told you. Cover:

- **Tone and genre**, and the feeling they want to end a session with
- **Setting**: original, published or drawn from a real period or culture
- **Scale and length**: one town or a continent, a few sessions or many
- **Themes** to explore, and anything to keep out
- **The party**: how many, strangers or connected, and what brings them together
- **Prose style**: `script`, `novel`, `hybrid` or `minimal`

## 2. Propose

Offer a name, a two-sentence pitch, the threat, the opening situation, two or three factions that want incompatible things, and a three-act shape. If they want to be surprised as a player, ask how much of the plot to show them, and keep the rest out of the conversation. Revise until they approve.

## 3. Write

Paths are inside the campaign's folder. Templates are in `campaign-templates/`.

| File | From |
|---|---|
| `common/world.md` | `world.md` |
| `party/opening.md` | `party-opening.md` |
| `campaign.json`: `cover` | see *The start screen* below |
| `campaign.json`: `money` | only if the coins aren't gp, sp and cp. Such as `[{"crown": 100, "bit": 10, "penny": 1}]`: one group for each sort that can be changed for each other, and what each coin is worth in the smallest |
| `campaign.json`: `places` | the places that anybody living there would know, by the names people use, such as `["the Long Water", "Fettle Row"]`. Only ones that `common/` or `party/opening.md` mentions: a place in this list is marked as one whenever it's said, so one that is a secret would be given away |
| `campaign.json`: `time` | see *The clock* below |
| `campaign.json`: `early` | see *What has to be plain* below |
| `gm/overview.md`, `gm/opening.md`, `gm/style.md` | `overview.md`, `gm-opening.md`, `style.md` |
| `gm/story-arcs/UNLOCK.md`, `act-1.md` to `act-3.md` | `unlock.md`, `act.md` |
| `cast/`: the two or three people met first, each as they know themselves | `cast.md` |
| `gm/npcs/`: the same people, as only the GM knows them | `npc.md` |
| `gm/locations/`: where it starts | `location.md` |
| `gm/factions/`: each major faction | `faction.md` |
| `gm/items/`: only items that matter to the story | `item.md` |
| `gm/beats/act-1-beats.md` | plan the first session freely: scenes, likely checks with DCs, ways out |
| `gm/mechanics/{name}.md` | only if the campaign has rules of its own |
| `gm/naming-palette.md` | see `names.md`, which covers every name |

Leave out sections that have nothing to say. Give the opening a reason for the characters to disagree, not only a reason to cooperate.

Whoever plays or watches has read none of this, and decides in the first five minutes whether to stay. So the first beat in `act-1-beats.md` needs, before any errand, sum or history: two people who plainly matter to each other, something one of them wants badly, and something the audience knows that somebody at the table doesn't. Have it said aloud what a person stands to lose.

### The clock

The table keeps the time, and tells whoever runs the game when something falls due. `time` in `campaign.json` sets it:

```json
{"time": {"hour": "7:30", "dark": ["19:00", "6:00"], "coming": [
  {"what": "The ferry leaves without them", "day": 1, "hour": "18:00", "known": true},
  {"what": "The magistrate's men search the inn", "day": 3, "hour": "9:00"}
]}}
```

- `hour` is when play opens, on day 1. Add `"weekday": "Monday"` if the world has our week. `dark` is when night falls and when it ends.
- `coming` is what the villains and the world do if nobody stops them, and what the party has promised to do by a time. Three or four are plenty, and one should fall due in the first session. Put `known` only on what the party has been told by then, in words they'd use.

### What has to be plain

Whoever watches has read none of the campaign, and whoever runs it has read it all and can't tell what's been left out. `early` in `campaign.json` lists the facts that the first session makes no sense without:

```json
{"early": [
  {"what": "The magistrate hangs smugglers, and Tam's brother was one", "scene": 1},
  {"what": "Why the ferryman won't cross after dark", "scene": 2}
]}
```

Four to eight will do, each with the scene by whose end it should have been said or shown: what somebody stands to lose, what a custom or an office is for, what people have been promised, why anyone comes to the door today. Put in only what the party may know by then. The table asks for each one until it's ticked off.

Whatever a plan depends on, such as an arrest or an escape, write what follows if it doesn't happen. Players will find the way out, and they should be let through it.

### The start screen

Before anybody is anyone, they choose whether to watch or whom to play. `cover` in `campaign.json` is what they read:

```json
{"cover": {"pitch": "...", "text": "...", "lines": {"character-folder": "..."}}}
```

- `pitch`: one or two short sentences, under the title when they're choosing between campaigns. Say what the place is like and what's wrong, without a secret in it.
- `text`: two to four plain sentences on what they must know to follow the first scene. Whoever watches is never shown `common/world.md`, so if everything turns on something the whole city takes for granted, such as what mustn't be said aloud, it goes here. No history, and no more than two names.
- `lines`: leave this out until there are characters. Then, one short sentence for each one there at the start, saying who they are to the others. It's read by people choosing somebody else, so leave out anything the others don't know.

If the story turns on something that has already happened to one character, a watcher needs to see it rather than be told. Suggest a prologue to them, to add once that character is written: `campaigns/README.md` says how one is made.

Put a secret in the latest act that needs it. The GM isn't given an act until the game reaches it, so a twist written into `overview.md` or act 1 is a twist the GM can let slip.

## 4. Check for spoilers

When you finish, everyone new who will be played, in the party or in `cast/`, is read by someone given only what their player would be. If one of them knows something that person is meant to discover, fix the file that told them.
