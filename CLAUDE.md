# D&D Campaigner

Play D&D with an AI Game Master and AI party members, then turn the played game into a LitRPG novel and an audiobook. The play is the point; the novel and audiobook are a pipeline that follows it. Leave out anything that serves neither.

The project is being rebuilt around a Go daemon using `lib-agent-harness`. `README.md` has the stages and what works today.

## Rules that hold everywhere

- **Knowledge is separated by what a session is given, never by instructions.** A player's session gets `common/`, its own `sheet.md`, everyone's `appearance.md`, and events its character witnessed. It has no file, shell or network tools. If isolation depends on a prompt, it isn't isolation.
- **The folder decides the audience** in `campaigns/`: see `campaigns/README.md`. Before writing to `common/` or a `sheet.md`, ask whether that reader's character would know it. Author commentary goes in `gm/` or `gm.md`.
- **Code runs the game, models play it.** Turn order, dice, session end, saving and who hears what belong to the daemon. Don't fix a procedural fault by adding instructions to a prompt.
- **Friction is a feature.** Left alone, AI characters agree with everything. Keep what makes them object, hesitate and act on their flaws.
- **This repo is public; played games are private.** Never commit anything from `playthroughs/`. Don't spoil a campaign's plot in the README, commit messages or conversation with someone who may play it.

## Archive

`archive/2026-h1/` is the previous system, kept to copy from. Bring back only what a stage needs, one piece at a time, and rewrite it to fit. Don't edit files there, and don't make live files depend on them.
