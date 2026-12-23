# Spectator Architecture (v2)

The spectator is a local web app for watching Teams-based D&D sessions live and
providing player input. This is the second-generation design; the retired
transcript-scraping first generation was deleted from the tree (see git
history at the `feat[spectator]: promote v2` commit if you need it).

## The core idea: an owned event log

v1 inferred session state by scraping Claude Code's private JSONL transcripts
(undocumented path formats, regex over tool-call blocks, timestamp merging of
multiple streams, dedup in two places). Every recurring UI bug traced back to
that foundation.

v2 owns its data source. A `PostToolUse` hook (registered in
`.claude/settings.json`, matcher `SendMessage|AskUserQuestion`) appends one
JSON envelope per team message to `.spectator/events.jsonl`:

```
agents ──SendMessage/AskUserQuestion──▶ Claude Code
                                           │ PostToolUse hook (hooks/emit-event.ts)
                                           ▼
                            .spectator/events.jsonl   (append-only, gitignored)
                                           │ tail (lib/tailer.ts)
                                           ▼
                                   server (lib/server-core.ts)
                                     │         ▲ fs.watch {playthrough}/spectator/
                          WS snapshot+append   │ (prompt/response/pause/auto files)
                                     ▼         │
                                  browser    cli.ts ◀── agents via Bash
```

Consequences:

- **File order is the canonical event order.** The server assigns `seq` as it
  ingests; the client never merges or re-sorts streams.
- **Sender identity is first-class.** The hook payload's `agent_type` carries
  the teammate name (verified empirically — see the spike notes in the repo
  memory); `session_id` is the lead session's id for the whole team, which is
  the session-bucketing key.
- The hook is **capture-only** (no interpretation), always exits 0, and logs
  failures to `.spectator/hook-errors.log` — it can never disturb a session.
- All interpretation (tag→type mapping, field/dice extraction) happens
  server-side in pure functions (`lib/interpreter.ts`), so it can evolve
  without data loss: the log keeps raw messages.

## Input transport: the file handshake

Player input uses the same `{playthrough}/spectator/` file protocol as v1,
deliberately ([validated decision](#why-not-long-poll)):

| File | Meaning |
|---|---|
| `{char}-prompt.json` | CLI wrote a prompt; awaiting a response |
| `{char}-response.json` | Browser answered; CLI consumes + deletes both |
| `{char}.auto` | Character is in full-auto (AI) mode |
| `player.pause` | Session paused |
| `player.lock` + `player-interrupt.json` | Pending interrupt for the GM |

What v2 changes: the server `fs.watch`es that directory and pushes the derived
input state over the WebSocket, so the **browser never polls**. On boot the
server scans for orphaned prompt files, making it restart-safe.

The CLI (`cli.ts ask-player` / `check-interrupt`) is ported **verbatim** from
v1 — its flags, output JSON, and file semantics are pinned by agent markdown
(`.claude/agents/player-teammate.md`, `.claude/agents/gm.md`). `check-interrupt`
is file-only by contract ("returns instantly") so a hung server can never stall
the GM.

### Why not long-poll?

An HTTP long-poll `/api/ask` was considered and rejected: the file handshake
must be fully supported anyway (server restarts, serverless terminal fallback),
so long-poll would mean shipping two input transports. The CLI's 500ms file
poll is invisible to users; the browser-side polling — the actual v1 pain — is
what the WS push eliminates.

## Transport: one WebSocket, two message kinds

- `{type:"snapshot", state, input}` on connect — everything, every time.
- `{type:"append", events}` per ingested envelope.
- `{type:"state", state}` / `{type:"input", input}` — full (small) object
  resends on any change. No granular deltas, no client-side merge logic.

## Frontend

Preact + htm, vendored at `public/vendor/preact-htm.mjs` (no build step). One
store; WebSocket messages are the only mutations; full re-render per change.
Autoscroll is an `IntersectionObserver` on a bottom sentinel — not pixel math.

Degraded-mode tripwire: if prompt files appear while zero events have been
captured, the UI shows a banner pointing at the hook setup — the hook being
silently absent is the known failure mode (e.g. settings not loaded).

## Sessions

Events are bucketed by `[SESSION_COMMAND] session_start` markers; the UI shows
the latest bucket and `/api/sessions` lists all of them. One repo runs one
game at a time — concurrently interleaved sessions are documented as
unsupported.

## Testing

- `bun test apps/spectator` — unit suites for interpreter, tailer, state,
  input-state, server-core, and the CLI (the CLI suite is v1's, unchanged).
- `test/e2e/simulate-session.ts` replays a realistic session into a log and
  optionally drives the real CLI — a full live UI without spending tokens:

```bash
bun apps/spectator/server.ts --port 3333 --log /tmp/spectator-e2e/events.jsonl
bun apps/spectator/test/e2e/simulate-session.ts \
  --log /tmp/spectator-e2e/events.jsonl \
  --playthrough /tmp/spectator-e2e/playthrough --with-prompt
```

## Known limits (accepted)

- `events.jsonl` grows unbounded (compact lines; rotation deferred).
- Teammate idle/spawn/terminated signals aren't captured (they're not tool
  calls) — agent status derives from last-event time instead.
- Truncating the log mid-run re-reads from the top with fresh seqs; restart
  the server after manually editing the log.
