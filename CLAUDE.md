# D&D Campaigner

Play D&D with an AI Game Master and AI party members, then turn the played game into a LitRPG novel and an audiobook. The play is the point; the novel and audiobook are a pipeline that follows it. Leave out anything that serves neither.

The project is being rebuilt around a Go program using `lib-agent-harness`. `README.md` has the stages and what works today.

## Rules that hold everywhere

- **Knowledge is separated by what a session is given, never by instructions.** A player's session gets `common/`, `party/opening.md` if its character is there at the start, its own `sheet.md`, everyone's `appearance.md`, and events its character witnessed. Someone outside the party gets `common/`, their own page in `cast/`, what the GM briefs them with, and what they witnessed. No session has file, shell or network tools. If isolation depends on a prompt, it isn't isolation.
- **The folder decides the audience** in `campaigns/`: see `campaigns/README.md`. Before writing to `common/`, `cast/` or a `sheet.md`, ask whether that reader's character would know it. Author commentary goes in `gm/` or `gm.md`.
- **Code runs the game, models play it.** Turn order, dice, session end, saving and who hears what belong to the daemon. Don't fix a procedural fault by adding instructions to a prompt.
- **Friction is a feature.** Left alone, AI characters agree with everything. Keep what makes them object, hesitate and act on their flaws.
- **This repo is public; played games are private.** Games are saved in the user's state folder; never commit one, or anything from the older `playthroughs/`. Something from a game goes into a campaign only when the owner asks for it, rewritten so that it doesn't tell what happened. Don't spoil a campaign's plot in the README, commit messages or conversation with someone who may play it.

## Writing campaigns

`internal/design/guides/` says how, for `campaigner new` and the skills alike. The first five minutes matter most: people and what they stand to lose, before errands, sums and history. The `campaign-art` skill has the standards for pictures.

## The code

- `internal/table` runs a session. Record events there with `t.write`, not the log's own `Record`: it first lets go of anything being held back for whoever sees them (`meanwhile.go`). Every event records who perceived it when it happens, and `audience.go` has all those rules. `game.Eyes` says which parts of an event only some of them may know, such as numbers. `internal/campaign` decides which files each reader gets, in `readers.go`. `people.go` lets a person take a character's seat, with the same tools and refusals as a model.
- `internal/seat` seals a session, `internal/game` saves and replays the log, and `internal/design` holds the conversations that make campaigns and characters. `internal/screen` prints play in the terminal. `internal/web` shows it in a browser, and `view.go`, `met.go` and `stage.go` there decide what each viewer is sent and `door.go` who may open it from elsewhere. `site.go` is the address, which outlives any game, `server.go` one game on it, `lobby.go` the menu and `glimpse.go` what a saved game may say about itself; `cmd/campaigner/hall.go` puts games on and takes them off. `internal/tailnet` gives the page an address on the owner's Tailscale network. Its page is in `page/`, one small module for each thing on screen, with no build step. `internal/names` asks a cheap model what a name is the name of, for the page only. `internal/recap` has one remind each viewer of the last session, and find what their choices changed in this one, from only what they saw. `internal/tutor` has one say what a class gets with a new level; `internal/campaign` works out every number, checks what the tutor hands in and rewrites the sheet (`levels.go`, `grow.go`), and `internal/table/growing.go` runs it. `internal/overhear` asks one whether the Game Master is about to tell somebody what they couldn't know: it's advice, so it never replaces deciding who hears what in code. `internal/explain` has one answer somebody who asks about the game itself, from only what their page has shown them, and `internal/table/asides.go` takes what needs putting right to the Game Master. `internal/remember` has one say in which lines something worth counting happened, or that answer somebody's question; it's given only what a group of people saw, and `internal/table/counting.go` and `thinking.go` there do the counting. `internal/table/striking.go` rolls attacks on the party and settles them, `foes.go` there has the party's own attacks and counts what their enemies have left, `reacting.go` asks whoever could do something about one first, and `internal/campaign/reactions.go` reads what they could do from their sheets. `internal/table/regard.go` decides when people write notes on each other, and when they're shown them. `internal/art` finds a campaign's pictures, and `internal/artist` draws people, places and big moments during play. `internal/table/moments.go` decides who may see the picture of a moment, which is saved with the game.
- **If you change who can know something, plant a secret for it** in `internal/table/audience_test.go`, which the browser page is tested with too, then break the rule on purpose and see the test fail.
- After changing `internal/seat`, or updating the harness or Claude Code, run `campaigner doctor`.
- Choices about a session, such as fading to black or which model plays whom, are settings the user picks each time, not rules in a campaign's files.
- When a command, a flag or what play looks like changes, update `README.md` in the same commit.

## Archive

`archive/2026-h1/` is the previous system, kept to copy from. Bring back only what a stage needs, one piece at a time, and rewrite it to fit. Don't edit files there, and don't make live files depend on them.
