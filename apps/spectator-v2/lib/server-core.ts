/**
 * Server core — transport-agnostic request handling and the wiring between the
 * event-log tailer, session state, the spectator-dir watcher, and connected
 * clients. server.ts is a thin Bun.serve shell over this so the routes and the
 * input endpoints are unit-testable without binding a port.
 */

import {
  existsSync,
  writeFileSync,
  unlinkSync,
  mkdirSync,
  watch,
  type FSWatcher,
} from "fs";
import { join, resolve, isAbsolute } from "path";
import { EventLogTailer } from "./tailer";
import { SessionState } from "./state";
import { readCampaign } from "./campaign";
import { readInputState, type InputState } from "./input-state";
import { debounce } from "./utils";
import type { SpectatorEvent } from "./events";

export interface ServerCoreOptions {
  repoRoot: string;
  /** Path to the append-only event log (default {repoRoot}/.spectator/events.jsonl). */
  eventLogPath?: string;
}

/** Anything we can push a JSON message to (a WebSocket, or a test spy). */
export interface Client {
  send(data: string): void;
}

type WsMessage =
  | { type: "snapshot"; state: ReturnType<SessionState["snapshot"]>; input: InputState }
  | { type: "append"; events: SpectatorEvent[] }
  | { type: "state"; state: ReturnType<SessionState["snapshot"]> }
  | { type: "input"; input: InputState };

export class ServerCore {
  readonly repoRoot: string;
  readonly state = new SessionState();
  private eventLogPath: string;
  private tailer: EventLogTailer;
  private clients = new Set<Client>();
  private specWatcher: FSWatcher | null = null;
  private specWatchedDir: string | null = null;
  private pushInputDebounced: () => void;

  constructor(opts: ServerCoreOptions) {
    this.repoRoot = opts.repoRoot;
    this.eventLogPath = opts.eventLogPath ?? join(opts.repoRoot, ".spectator", "events.jsonl");
    this.pushInputDebounced = debounce(() => this.pushInputState(), 40);

    this.tailer = new EventLogTailer(this.eventLogPath, (line) => {
      const event = this.state.ingestLine(line);
      this.maybeEnrichCampaign();
      if (event) this.broadcast({ type: "append", events: [event] });
    });

    this.state.onStateChange = () => {
      this.broadcast({ type: "state", state: this.state.snapshot() });
    };
  }

  /** Backfill the existing log, start tailing, and begin watching for input. */
  start(): void {
    this.tailer.backfill();
    this.maybeEnrichCampaign();
    this.tailer.start();
    this.ensureSpectatorWatcher();
  }

  stop(): void {
    this.tailer.stop();
    if (this.specWatcher) {
      this.specWatcher.close();
      this.specWatcher = null;
    }
  }

  // --- Clients ---

  addClient(client: Client): void {
    this.clients.add(client);
    this.sendTo(client, {
      type: "snapshot",
      state: this.state.snapshot(),
      input: this.currentInputState(),
    });
  }

  removeClient(client: Client): void {
    this.clients.delete(client);
  }

  private broadcast(msg: WsMessage): void {
    const data = JSON.stringify(msg);
    for (const client of this.clients) {
      try {
        client.send(data);
      } catch {
        this.clients.delete(client);
      }
    }
  }

  private sendTo(client: Client, msg: WsMessage): void {
    try {
      client.send(JSON.stringify(msg));
    } catch {
      this.clients.delete(client);
    }
  }

  // --- Campaign enrichment ---

  private maybeEnrichCampaign(): void {
    if (this.state.getCampaign()) return;
    const name = this.state.pendingCampaignName;
    if (!name) return;
    this.state.setCampaign(readCampaign(this.repoRoot, name));
    this.ensureSpectatorWatcher();
  }

  // --- Input transport (the v1 file handshake, reflected over WS) ---

  /**
   * Resolve the spectator dir from the detected playthrough. Returns null until
   * a `playthrough:` marker has been seen. Path is repo-relative or absolute.
   */
  spectatorDir(): string | null {
    const pt = this.state.playthroughPath;
    if (!pt) return null;
    const base = isAbsolute(pt) ? pt : join(this.repoRoot, pt);
    const dir = join(base, "spectator");
    mkdirSync(dir, { recursive: true });
    return dir;
  }

  private characterIds(): string[] {
    return this.state.getCampaign()?.characters.map((c) => c.id) ?? [];
  }

  currentInputState(): InputState {
    const dir = this.spectatorDir();
    if (!dir) return { isPaused: false, modes: {}, prompts: {} };
    return readInputState(dir, this.characterIds());
  }

  private pushInputState(): void {
    this.broadcast({ type: "input", input: this.currentInputState() });
  }

  private ensureSpectatorWatcher(): void {
    const dir = this.spectatorDir();
    if (!dir || dir === this.specWatchedDir) return;
    if (this.specWatcher) this.specWatcher.close();
    try {
      this.specWatcher = watch(dir, () => this.pushInputDebounced());
      this.specWatchedDir = dir;
      // Boot scan: surface any orphaned prompt files immediately.
      this.pushInputState();
    } catch {
      this.specWatcher = null;
    }
  }

  // --- HTTP route handling ---

  /**
   * Handle a request. Returns a Response, or null if the path isn't an API
   * route this core owns (the shell then falls through to static serving).
   */
  async handle(req: Request, url: URL): Promise<Response | null> {
    const { pathname } = url;
    const method = req.method;

    if (pathname === "/api/health") return this.health();
    if (pathname === "/api/sessions") return this.sessions();

    const dir = this.spectatorDir();

    if (pathname === "/api/pause" && method === "POST") {
      if (!dir) return noPlaythrough();
      writeFileSync(join(dir, "player.pause"), "");
      this.pushInputState();
      return Response.json({ ok: true, paused: true });
    }
    if (pathname === "/api/pause" && method === "DELETE") {
      if (!dir) return noPlaythrough();
      safeUnlink(join(dir, "player.pause"));
      this.pushInputState();
      return Response.json({ ok: true, paused: false });
    }

    if (pathname === "/api/respond" && method === "POST") {
      if (!dir) return noPlaythrough();
      const body = (await req.json().catch(() => ({}))) as Record<string, unknown>;
      const character = body.character as string | undefined;
      if (!character) return badRequest("character required");
      writeFileSync(
        join(dir, `${character}-response.json`),
        JSON.stringify({ message: body.message, skip: body.skip ?? false, timestamp: Date.now() })
      );
      return Response.json({ ok: true, character });
    }

    if (pathname === "/api/interrupt" && method === "POST") {
      if (!dir) return noPlaythrough();
      const body = (await req.json().catch(() => ({}))) as Record<string, unknown>;
      const character = (body.character as string | undefined) ?? null;
      writeFileSync(join(dir, "player.lock"), "");
      writeFileSync(
        join(dir, "player-interrupt.json"),
        JSON.stringify({
          message: body.message ?? null,
          character,
          mode_change: body.mode_change ?? null,
          timestamp: Date.now(),
        })
      );
      if (body.mode_change === "full_auto" && character) {
        writeFileSync(join(dir, `${character}.auto`), "");
      } else if (body.mode_change === "human" && character) {
        safeUnlink(join(dir, `${character}.auto`));
      }
      this.pushInputState();
      return Response.json({ ok: true });
    }

    if (pathname === "/api/mode" && method === "POST") {
      if (!dir) return noPlaythrough();
      const body = (await req.json().catch(() => ({}))) as Record<string, unknown>;
      const character = body.character as string | undefined;
      const mode = body.mode as string | undefined;
      if (!character) return badRequest("character required");
      if (mode === "full_auto") {
        writeFileSync(join(dir, `${character}.auto`), "");
      } else {
        safeUnlink(join(dir, `${character}.auto`));
      }
      // Raise an interrupt so the GM picks up the mode change at the next boundary.
      writeFileSync(join(dir, "player.lock"), "");
      writeFileSync(
        join(dir, "player-interrupt.json"),
        JSON.stringify({ message: null, character, mode_change: mode, timestamp: Date.now() })
      );
      this.pushInputState();
      return Response.json({ ok: true, character, mode });
    }

    return null;
  }

  private health(): Response {
    return Response.json({
      ok: true,
      campaign: this.state.getCampaign()?.name ?? null,
      playthrough: this.state.playthroughPath ?? null,
      input: this.currentInputState(),
    });
  }

  /** Session list = the bucket list (replaces v1's transcript picker). */
  private sessions(): Response {
    return Response.json(this.state.snapshot().buckets);
  }
}

function noPlaythrough(): Response {
  return Response.json({ error: "No active playthrough" }, { status: 503 });
}

function badRequest(error: string): Response {
  return Response.json({ error }, { status: 400 });
}

function safeUnlink(path: string): void {
  try {
    unlinkSync(path);
  } catch {
    // Already gone
  }
}

export function repoRootFromHere(metaDir: string): string {
  return resolve(metaDir, "../..");
}
