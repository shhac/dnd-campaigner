# D&D Campaigner

Play a D&D campaign where the Game Master and the rest of the party are AIs, and nobody at the table knows what they shouldn't.

**Being rebuilt.** There is nothing to play yet. Campaigns and the tools for making them are here; the game itself is next. The earlier system, which ran on Claude Code Teams, is under `archive/2026-h1/` and in its original layout at the tag `2026-H1-system`.

## The plan

You play one character. A daemon written in Go runs the table: it holds the story so far, rolls the dice, decides whose turn it is, and gives each character a sealed AI session of their own. A character's session is given their own sheet, what everyone knows, and what they have witnessed. It has no other way to look anything up, so secrets, motives and journals stay private because nothing else can reach them, not because a prompt asked nicely.

1. **The table**: an all-AI session in the terminal, with proof that no character's secrets reach another's session
2. **Your seat**: play a character yourself, in a web page
3. **LitRPG**: turn a played game, with its real rolls, into chapters
4. **Audiobook**: turn the chapters into audio

## What works now

In [Claude Code](https://claude.com/claude-code), from this folder:

- `/new-campaign` designs a campaign with you and writes its files
- `/new-character` creates a player character or NPC

Rolling ability scores uses [toss](https://github.com/shhac/toss): `brew install shhac/tap/toss`.

[campaigns/](campaigns/README.md) has six campaigns, and explains how they're laid out. Mind the spoilers.
