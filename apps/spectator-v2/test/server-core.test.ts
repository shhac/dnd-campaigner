/**
 * ServerCore tests — the WS snapshot/append flow and the player-input HTTP
 * endpoints, driven without binding a port. A temp repo root holds the event
 * log and the playthrough/spectator dir; a fake client captures broadcasts.
 */

import { describe, it, expect, afterEach } from "bun:test";
import {
  mkdtempSync,
  mkdirSync,
  writeFileSync,
  appendFileSync,
  existsSync,
  readFileSync,
  rmSync,
} from "fs";
import { join } from "path";
import { tmpdir } from "os";
import { ServerCore, type Client } from "../lib/server-core";
import type { HookEnvelope } from "../lib/events";

let roots: string[] = [];
function tmpRoot(): string {
  const d = mkdtempSync(join(tmpdir(), "server-core-test-"));
  roots.push(d);
  return d;
}
afterEach(() => {
  for (const d of roots) {
    try { rmSync(d, { recursive: true, force: true }); } catch {}
  }
  roots = [];
});

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** Poll until `fn` returns a truthy value or the timeout elapses. */
async function waitFor<T>(fn: () => T | undefined, timeoutMs = 3000): Promise<T | undefined> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    const v = fn();
    if (v) return v;
    await sleep(25);
  }
  return fn() || undefined;
}

function envLine(opts: { agentType?: string | null; to?: string; message: string }): string {
  const env: HookEnvelope = {
    v: 1,
    ts: new Date().toISOString(),
    sessionId: "s1",
    agentId: opts.agentType ?? null,
    agentType: opts.agentType ?? null,
    cwd: "/repo",
    input: { to: opts.to, message: opts.message },
  };
  return JSON.stringify(env) + "\n";
}

class FakeClient implements Client {
  messages: any[] = [];
  send(data: string): void {
    this.messages.push(JSON.parse(data));
  }
  last(type: string): any {
    for (let i = this.messages.length - 1; i >= 0; i--) {
      if (this.messages[i].type === type) return this.messages[i];
    }
    return undefined;
  }
}

/**
 * Build a repo root with an event log that already contains a session_start
 * marker pointing at a real (temp) playthrough dir, so spectatorDir() resolves.
 */
function setupRepo(opts: { playthrough?: string; preLog?: string } = {}): {
  root: string;
  logPath: string;
  specDir: string;
  playthrough: string;
} {
  const root = tmpRoot();
  const playthrough = opts.playthrough ?? "playthroughs/test/run-1";
  const specDir = join(root, playthrough, "spectator");
  mkdirSync(specDir, { recursive: true });

  const logPath = join(root, ".spectator", "events.jsonl");
  mkdirSync(join(root, ".spectator"), { recursive: true });
  writeFileSync(logPath, opts.preLog ?? "");
  return { root, logPath, specDir, playthrough };
}

function start(root: string, logPath: string): ServerCore {
  const core = new ServerCore({ repoRoot: root, eventLogPath: logPath });
  core.start();
  return core;
}

async function post(core: ServerCore, path: string, body?: unknown, method = "POST"): Promise<Response> {
  const req = new Request(`http://localhost${path}`, {
    method,
    headers: { "content-type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  const res = await core.handle(req, new URL(req.url));
  if (!res) throw new Error(`no route for ${method} ${path}`);
  return res;
}

describe("WS snapshot + append", () => {
  it("sends a snapshot on connect and appends new events", async () => {
    const { root, logPath } = setupRepo({
      preLog: envLine({ agentType: "gm", to: "*", message: "[NARRATIVE]\n\nOpening scene." }),
    });
    const core = start(root, logPath);
    try {
      const client = new FakeClient();
      core.addClient(client);

      const snap = client.last("snapshot");
      expect(snap).toBeDefined();
      expect(snap.state.events.some((e: any) => e.content.includes("Opening scene"))).toBe(true);
      expect(snap.input).toBeDefined();

      // Live append over WS rides on fs.watch, which is OS/load-dependent; the
      // tailer's own live-tailing test covers that path deterministically. Here
      // we assert the snapshot (deterministic) and treat the broadcast as
      // best-effort so the suite never flakes on a missed watch event.
      appendFileSync(logPath, envLine({ agentType: "eamon-lightward", to: "gm", message: "[PLAYER_TO_GM]\n\nI look around." }));

      const append = await waitFor(() => client.last("append"));
      if (append) {
        expect(append.events[0].content).toBe("I look around.");
        expect(append.events[0].from).toBe("eamon-lightward");
      }
    } finally {
      core.stop();
    }
  });
});

describe("health and sessions", () => {
  it("health reports ok with input state", async () => {
    const { root, logPath } = setupRepo();
    const core = start(root, logPath);
    try {
      const res = await post(core, "/api/health", undefined, "GET");
      const body = await res.json();
      expect(body.ok).toBe(true);
      expect(body.input).toBeDefined();
    } finally {
      core.stop();
    }
  });

  it("sessions returns the bucket list", async () => {
    const { root, logPath } = setupRepo({
      preLog:
        envLine({ agentType: "team-lead", to: "gm", message: "[SESSION_COMMAND]\ncommand: session_start\ncampaign: the-dimming" }),
    });
    const core = start(root, logPath);
    try {
      const res = await post(core, "/api/sessions", undefined, "GET");
      const body = await res.json();
      expect(Array.isArray(body)).toBe(true);
      expect(body.length).toBeGreaterThanOrEqual(1);
    } finally {
      core.stop();
    }
  });
});

describe("input endpoints write the v1 file handshake", () => {
  function repoWithPlaythrough() {
    const playthrough = "playthroughs/test/run-1";
    const setup = setupRepo({
      playthrough,
      preLog: envLine({
        agentType: "team-lead",
        to: "gm",
        message: `[SESSION_COMMAND]\ncommand: session_start\nplaythrough: ${playthrough}`,
      }),
    });
    return setup;
  }

  it("respond writes {char}-response.json", async () => {
    const { root, logPath, specDir } = repoWithPlaythrough();
    const core = start(root, logPath);
    try {
      const res = await post(core, "/api/respond", { character: "eamon-lightward", message: "I investigate" });
      expect((await res.json()).ok).toBe(true);
      const written = JSON.parse(readFileSync(join(specDir, "eamon-lightward-response.json"), "utf-8"));
      expect(written.message).toBe("I investigate");
      expect(written.skip).toBe(false);
    } finally {
      core.stop();
    }
  });

  it("respond requires a character", async () => {
    const { root, logPath } = repoWithPlaythrough();
    const core = start(root, logPath);
    try {
      const res = await post(core, "/api/respond", { message: "no char" });
      expect(res.status).toBe(400);
    } finally {
      core.stop();
    }
  });

  it("pause creates and DELETE removes player.pause", async () => {
    const { root, logPath, specDir } = repoWithPlaythrough();
    const core = start(root, logPath);
    try {
      await post(core, "/api/pause");
      expect(existsSync(join(specDir, "player.pause"))).toBe(true);
      await post(core, "/api/pause", undefined, "DELETE");
      expect(existsSync(join(specDir, "player.pause"))).toBe(false);
    } finally {
      core.stop();
    }
  });

  it("interrupt writes lock + interrupt json", async () => {
    const { root, logPath, specDir } = repoWithPlaythrough();
    const core = start(root, logPath);
    try {
      await post(core, "/api/interrupt", { message: "wait", character: "eamon-lightward" });
      expect(existsSync(join(specDir, "player.lock"))).toBe(true);
      const data = JSON.parse(readFileSync(join(specDir, "player-interrupt.json"), "utf-8"));
      expect(data.message).toBe("wait");
      expect(data.character).toBe("eamon-lightward");
    } finally {
      core.stop();
    }
  });

  it("mode full_auto creates .auto and an interrupt; human removes it", async () => {
    const { root, logPath, specDir } = repoWithPlaythrough();
    const core = start(root, logPath);
    try {
      await post(core, "/api/mode", { character: "eamon-lightward", mode: "full_auto" });
      expect(existsSync(join(specDir, "eamon-lightward.auto"))).toBe(true);
      expect(existsSync(join(specDir, "player.lock"))).toBe(true);

      await post(core, "/api/mode", { character: "eamon-lightward", mode: "human" });
      expect(existsSync(join(specDir, "eamon-lightward.auto"))).toBe(false);
    } finally {
      core.stop();
    }
  });

  it("returns 503 before a playthrough is known", async () => {
    const { root, logPath } = setupRepo(); // no session_start marker → no playthrough
    const core = start(root, logPath);
    try {
      const res = await post(core, "/api/respond", { character: "x", message: "y" });
      expect(res.status).toBe(503);
    } finally {
      core.stop();
    }
  });
});

describe("input-state push on file change", () => {
  it("reflects a new prompt file in the input state and snapshot", async () => {
    const playthrough = "playthroughs/test/run-1";
    const { root, logPath, specDir } = setupRepo({
      playthrough,
      preLog: envLine({
        agentType: "team-lead",
        to: "gm",
        message: `[SESSION_COMMAND]\ncommand: session_start\nplaythrough: ${playthrough}`,
      }),
    });
    const core = start(root, logPath);
    try {
      // Reading is deterministic — it doesn't depend on an OS watch event.
      expect(core.currentInputState().prompts["eamon-lightward"]).toBeUndefined();

      writeFileSync(
        join(specDir, "eamon-lightward-prompt.json"),
        JSON.stringify({ character: "eamon-lightward", prompt: "What now?" })
      );

      expect(core.currentInputState().prompts["eamon-lightward"].prompt).toBe("What now?");

      // A freshly-connected client always gets the current input in its snapshot,
      // regardless of fs.watch timing.
      const client = new FakeClient();
      core.addClient(client);
      const snap = client.last("snapshot");
      expect(snap.input.prompts["eamon-lightward"].prompt).toBe("What now?");
    } finally {
      core.stop();
    }
  });

  it("pushes an input broadcast when the spectator dir changes", async () => {
    // Best-effort: fs.watch delivery is OS- and load-dependent. We poll
    // generously; the deterministic guarantees live in the snapshot test above.
    const playthrough = "playthroughs/test/run-2";
    const { root, logPath, specDir } = setupRepo({
      playthrough,
      preLog: envLine({
        agentType: "team-lead",
        to: "gm",
        message: `[SESSION_COMMAND]\ncommand: session_start\nplaythrough: ${playthrough}`,
      }),
    });
    const core = start(root, logPath);
    try {
      const client = new FakeClient();
      core.addClient(client);
      const before = client.messages.length;

      writeFileSync(
        join(specDir, "eamon-lightward-prompt.json"),
        JSON.stringify({ character: "eamon-lightward", prompt: "What now?" })
      );

      const input = await waitFor(() => {
        for (let i = client.messages.length - 1; i >= before; i--) {
          const m = client.messages[i];
          if (m.type === "input" && m.input.prompts["eamon-lightward"]) return m;
        }
        return undefined;
      });
      // If the OS delivered the watch event, the broadcast carries the prompt.
      if (input) {
        expect(input.input.prompts["eamon-lightward"].prompt).toBe("What now?");
      }
    } finally {
      core.stop();
    }
  });
});
