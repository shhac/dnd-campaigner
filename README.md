# D&D Campaigner

Play a D&D campaign where the Game Master and the rest of the party are AIs, and nobody at the table knows what they shouldn't.

**Being rebuilt.** An all-AI party can play today, in the terminal. A seat for you is next. The earlier system, which ran on Claude Code Teams, is under `archive/2026-h1/` and in its original layout at the tag `2026-H1-system`.

## Play

You need Go and a signed-in [Claude Code](https://claude.com/claude-code). A session is many model turns: two scenes with a party of four took about eight minutes.

```
go build -o bin/campaigner ./cmd/campaigner

bin/campaigner play the-ember-tithe      # start a game and play its first session
bin/campaigner continue                  # play the next session, or finish one that was stopped
bin/campaigner games                     # list saved games
bin/campaigner show --as Lasinne         # read a game back as one character knows it
```

Each session has its own settings, kept until you change them:

| Flag | Does |
|---|---|
| `--beats 4` | how many scenes to play |
| `--fade-to-black=false` | stops cutting away from intimate scenes. On by default |
| `--act 2` | lets the Game Master read the campaign's secrets up to that act |
| `--gm`, `--players`, `--npcs` | which model plays the Game Master, the party, and everyone else. `claude:opus`, `claude:opus` and `claude:sonnet` unless you say |
| `--model Lasinne=claude:sonnet` | a different model for one person, in the party or with a page in `cast/`. Repeat it for more |
| `--reveal` | also prints journals, private rolls and the Game Master's notes. **Spoilers** |

Games are saved outside this folder, in `~/.local/state/app.paulie.dnd-campaigner/games/`.

## Make a campaign or a character

```
bin/campaigner new campaign the-last-ferry "three strangers miss the last boat"
bin/campaigner new character the-last-ferry
bin/campaigner check
```

Each is a conversation with a designer that asks, proposes, then writes the files. A second reader, given only the pages players see, looks for spoilers. Nothing reaches `campaigns/` until the files pass the checks and you say yes.

[campaigns/](campaigns/README.md) has the campaigns, and explains how they're laid out. Mind the spoilers.

## How secrets stay secret

A Go program runs the table. It holds the story so far, rolls the dice, decides whose turn it is, and gives each character a sealed AI session of their own. People outside the party get one too, whenever the Game Master brings them in, so an innkeeper can only give away what the innkeeper knows. A character's session is given the character's own sheet, what everyone knows, and what the character has witnessed. It has no other way to look anything up, so secrets, motives and journals stay private because nothing else can reach them, not because a prompt asked nicely.

The Game Master sees every sheet and page, but never a journal or a private roll.

- `go test ./...` plays a game with a secret planted in every private place, and fails if one reaches the wrong session.
- `bin/campaigner doctor` checks that real sessions on your machine get only the game's tools. Claude Code also tells each session your account's email address, which can't be turned off.

## The plan

1. **The table**: an all-AI session in the terminal. *Works now*
2. **Your seat**: play a character yourself, in a web page
3. **LitRPG**: turn a played game, with its real rolls, into chapters
4. **Audiobook**: turn the chapters into audio
