# Campaigns

Each folder is a campaign's design: the world, its secrets and the characters who could play it. Playing never changes these files. Saved games are kept outside this repo.

**Spoilers:** if you want to play one of these, read only its `common/` folder, `party/opening.md` and your own character's `sheet.md`.

## Who can read what

The folder decides, and nothing else does. A file outside `common/`, `party/` and `cast/` is for the GM alone.

| Path | Read by |
|---|---|
| `common/**` | everyone who plays anybody, and the GM |
| `party/opening.md` | the players of whoever is there at the start, and the GM. Someone who joins later learns it from the others |
| `party/{character}/appearance.md` | every player and the GM |
| `party/{character}/sheet.md` | that character's player and the GM |
| `party/{character}/prologue.md` | that character's player, in place of their sheet and `party/opening.md`, while a prologue is played. And the GM |
| `party/{character}/before.md` | that character's player and the GM, in a game that left the prologue out |
| `party/{character}/gm.md` | the GM |
| `cast/{name}.md` | whoever plays that person, and the GM |
| `cast/{name}/prologue.md` | the same, in place of that page, while a prologue is played |
| `gm/**` | the GM. `gm/prologue.md` only while it's played, a part at a time |
| `campaign.json`: `cover`, and `art/cover/` | anyone choosing what or how to play, before they're anybody |
| `gm/story-arcs/act-N.md` | the GM, up to the act the game is set to with `--act` |

A player only ever sees those files and what happens in front of them. So a sheet is written from inside the character's head. It holds their secrets and their mistaken beliefs, never the truth behind them, and never a list of what they don't know. The game reads its Secrets section, so `campaigner check` says if that's out of shape. The same goes for a page in `cast/`, because each of those people has a sealed session too.

## What's in a campaign

| Path | Holds |
|---|---|
| `campaign.json` | who is in the party at the start, if not everyone. `cover` is how it's introduced: `pitch`, one or two short sentences for the menu that make somebody want to play and give nothing away, `text`, a few sentences on what anyone must know to follow the first scene, and `lines`, one for each character there at the start, as the others would introduce them. `money` names the coins if they aren't gp, sp and cp: one group for each sort that can be changed for each other, with what each coin is worth in the smallest, such as `[{"crown": 100, "bit": 10, "penny": 1}]`. `time` is when play opens: `hour`, `day` (its number, usually 1), `weekday` if the world has our week, `dark` (when night falls and ends), and `coming`, a list of what will happen or must be done, each with `what`, `day`, `hour`, and `known` if the party has been told. The table reminds whoever knows, and tells the Game Master when each falls due. `places` lists the places that anybody living there would know, such as `["the Long Water", "Fettle Row"]`, so that the page can mark them. Each must be in `common/` or `party/opening.md`. `early` lists what nobody watching could follow the story without, each with `what` and the `scene` by whose end it should have been said, counting from the first. The Game Master is asked for it until it has been. `prologue` is below |
| `common/world.md` | what anyone living there knows |
| `party/opening.md` | the starting party's situation as play begins |
| `gm/overview.md` | pitch, factions, threat, shape |
| `gm/opening.md` | what's really true as play begins |
| `gm/style.md` | prose style, tone and content |
| `gm/story-arcs/` | secrets by act, and what unlocks each one |
| `cast/` | people the party might meet, each as they know themselves |
| `gm/npcs/` | the same people, as only the GM knows them |
| `gm/locations/`, `factions/`, `items/`, `beats/` | the world in detail |
| `gm/mechanics/` | rules of the campaign's own, where it has any |
| `art/cover/` | `tall.webp` (2:3) and `wide.webp` (3:2), the campaign's picture on the menu. The title is printed over it, so leave the top quiet in the tall one and the left in the wide one, and put no words in either. It shows nothing that the starting party doesn't know |
| `art/theme.json` | how the campaign looks in the browser: colours, lettering, how slanted and lively. `music` is what plays under it: `key`, `scale`, `pace` in beats a minute, `beats` in a bar, a `pad` for the chords, a `lead` for the tune, and the `air` of the place. A wrong name is refused with a list of the right ones. Optional |
| `art/party/{character}/usual/`, `art/cast/{name}/usual/` | pictures of people: `neutral`, and one for each mood (`amused`, `angry`, `worried`, `sad`, `surprised`, `determined`, `hurt` by what somebody said or did, and `injured` in the body). Each `.webp` with a `.json` beside it saying what it shows and which description it was drawn from. Optional |
| `art/party/{character}/{outfit}/` | the same, in other clothes: `home`, `evening`, `night`, or whatever suits them. Give people what they'd own, so someone who fled with nothing has only something to sleep in. `for` says what the outfit is for, and goes after "dressed", such as `for bed`. In play, a character with outfits can change, and so can the Game Master change them. Optional |
| `art/party/{character}/worn-{name}/` | an outfit they were drawn in during a game, and that's worth keeping. Nobody owns it, so it never changes what they start in or can choose to wear. It's used when they next put on something like it, before anything new is drawn. `shows.clothes` is what's compared, so describe the clothes there in full and tell nothing of how they came by them. Give it a name in words, since a number could be one that a game uses. Optional |
| `art/extras/{number}/usual/` | the same pictures of people who are nobody in particular, for anyone the Game Master makes up. They have numbers and no names. Play uses one when somebody of that description turns up, and never twice in a game. `kind` is their people and sex, such as `human woman` (a girl is one too, and a boy is a `human man`), and `age` is `child`, `young`, `grown`, `middle-aged` or `old`. Optional |
| `art/style.txt` | how the campaign's people are drawn, for drawing more of them during play. Optional |
| `art/places.txt` | how the campaign's places are drawn, for drawing more of them during play. Optional |
| `art/places/{place}/` | pictures of a place, one for each light it's seen in, such as `day.webp` and `night.webp`. `place.json` says what a Game Master would call it, and which light is usual. Optional |
| `reference.webp`, beside a person's `usual/` and in each place's folder | the drawing every other picture of them was made from, untouched. New moods, lights and looks start from it, and it's never shown in play |

### A prologue

Some campaigns turn on something that has already happened to one character. If a watcher would have to be told about it, play it. In `campaign.json`, `prologue` has `who` it happened to, the `place`, its `light`, and what the story says `then`, such as "Two weeks later". Nobody else at the table ever hears that there was one. It's played for whoever watches everyone or plays that character, and left out for anyone playing somebody else.

- `gm/prologue.md` says how to run it, then has a `##` heading for each part. The program gives the GM a part a turn, and the character answers before the next. So what has to happen does, whatever they do, and the last part is only the GM's. Three or four short parts are enough. Say what's settled, leave the rest to them, and have `gm/opening.md` bring back what they did.
- `party/{character}/prologue.md` is who they were then. They don't have their sheet yet, because it knows how this ends.
- `cast/{name}/prologue.md` is anyone from `cast/` who's in it, as they were then. Without one they can't be brought in, because their page knows what comes later. If they've changed since, draw how they looked in `art/cast/{name}/before/`.
- `party/{character}/before.md` is how it went when it wasn't played. Their sheet must be true either way, so anything they could have done differently goes here.

Pictures show only what the party could see for themselves, and are never shared between campaigns.

Paths written inside these files are relative to the campaign folder or to `gm/`.

Make new ones with `campaigner new campaign` and `campaigner new character`, and look for mistakes with `campaigner check`.

## The campaigns

Start one from the repo's root with `bin/campaigner play` and its folder name. [The main README](../README.md#play) has the rest.

| Campaign | Folder | Characters | In a line |
|---|---|---|---|
| Banked Fires | `banked-fires` | 7, 3 at the start | In a steam city that hunts witches, a young engine-fitter has something to hide |
| The Dimming | `the-dimming` | 4 | A dying investigator's compass, on a world slowly forgetting itself |
| The Ember Tithe | `the-ember-tithe` | 9, usually 3 to 5 at once | Dark romance horror among the survivors of a conquered kingdom. Mature themes |
| The Gilded Accord | `the-gilded-accord` | 4 | Rival factions' operatives share one murder investigation and a thirty-day clock |
| The Rot Beneath | `the-rot-beneath` | 4 | Goods and people are hollowing out in Baldur's Gate's Lower City |
| The Starving Reach | `the-starving-reach` | 4 | Forty soldiers followed a hum into the tundra and didn't come back |
| The Vault of Echoes | `the-vault-of-echoes` | 4 | Four strangers in debt, one impossible vault, in a city where contracts bind by magic |
