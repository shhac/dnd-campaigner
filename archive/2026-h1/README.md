# The 2026 H1 system

Everything that ran the game until December 2026: Claude Code Teams agents, their skills and commands, the spectator web app, the audiobook scripts, templates, docs and the original campaign files. The tag `2026-H1-system` is the same system in its original layout, in working order.

Nothing here is live. It is kept to copy from: a file comes back only when the new system needs it, usually rewritten. `.claude/` became `agents/`, `commands/`, `skills/` and `settings.json`, so Claude Code doesn't load it, and the old `CLAUDE.md` is `root/CLAUDE-instructions.md` for the same reason.

| Folder | What it holds | Expected use |
|---|---|---|
| `agents/`, `skills/` | GM, player, narrator, novelizer and audiobook prompts | GM and player craft for the daemon; novel prompts for the LitRPG stage |
| `apps/spectator/` | The web view of a session | Reference for the new UI |
| `scripts/` | Chatterbox and Piper TTS | Chatterbox for the audiobook stage; Piper is retired |
| `campaigns/` | Campaigns as they were, secrets and character sheets mixed together | Superseded by `/campaigns` |
| `templates/`, `commands/` | Creation templates and slash commands | Superseded by `/.claude/skills` |
| `root/` | README and guides | Reference |
