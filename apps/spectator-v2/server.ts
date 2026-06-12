#!/usr/bin/env bun
/**
 * Spectator v2 server — watches the hook-written event log and serves a live
 * play-script view plus the player-input controls over a single WebSocket.
 *
 * Usage:
 *   bun apps/spectator-v2/server.ts              # default :3333
 *   bun apps/spectator-v2/server.ts --port 3334  # custom port
 *
 * Unlike v1 this does NOT scrape Claude Code transcripts. Events arrive via the
 * PostToolUse hook (apps/spectator-v2/hooks/emit-event.ts) which appends each
 * SendMessage to .spectator/events.jsonl. The server tails that file.
 */

import { join } from "path";
import { ServerCore, repoRootFromHere, type Client } from "./lib/server-core";

const args = process.argv.slice(2);
let port = 3333;
let eventLogPath: string | undefined;
for (let i = 0; i < args.length; i++) {
  if (args[i] === "--port" && args[i + 1]) port = parseInt(args[++i], 10);
  if (args[i] === "--log" && args[i + 1]) eventLogPath = args[++i];
}

const repoRoot = repoRootFromHere(import.meta.dir);
const publicDir = join(import.meta.dir, "public");

const core = new ServerCore({ repoRoot, eventLogPath });
core.start();

const server = Bun.serve({
  port,
  async fetch(req, server) {
    const url = new URL(req.url);

    if (req.headers.get("upgrade") === "websocket") {
      return server.upgrade(req)
        ? undefined
        : new Response("WebSocket upgrade failed", { status: 400 });
    }

    const apiResult = await core.handle(req, url);
    if (apiResult) return apiResult;

    // Static files (no-cache in dev to avoid stale assets).
    const filePath = url.pathname === "/" ? "/index.html" : url.pathname;
    const file = Bun.file(join(publicDir, filePath));
    if (await file.exists()) {
      return new Response(file, { headers: { "Cache-Control": "no-cache" } });
    }
    return new Response("Not Found", { status: 404 });
  },
  websocket: {
    open(ws) {
      core.addClient(ws as unknown as Client);
    },
    message() {},
    close(ws) {
      core.removeClient(ws as unknown as Client);
    },
  },
});

console.log(`\n  Spectator v2: http://localhost:${server.port}\n`);
console.log(`  Event log: ${eventLogPath ?? join(repoRoot, ".spectator/events.jsonl")}`);
console.log("  Watching for events...\n");

process.on("SIGINT", () => {
  core.stop();
  server.stop();
  process.exit(0);
});
