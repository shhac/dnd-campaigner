#!/usr/bin/env bun
/**
 * PostToolUse hook (matcher: SendMessage) — captures team messages into the
 * spectator event log.
 *
 * Capture only, no interpretation: the spectator server derives event types,
 * tags, and routing from the stored envelope. This script must never disturb
 * a session — it always exits 0 and reports problems to hook-errors.log.
 *
 * Output: one JSON line per SendMessage appended to .spectator/events.jsonl.
 * File append order is the canonical event order (no timestamp merging).
 */

import { appendFileSync, mkdirSync } from "fs";
import { join } from "path";

function spectatorDir(): string {
  const projectDir = process.env.CLAUDE_PROJECT_DIR || process.cwd();
  const dir = join(projectDir, ".spectator");
  mkdirSync(dir, { recursive: true });
  return dir;
}

function logError(dir: string, message: string): void {
  try {
    appendFileSync(join(dir, "hook-errors.log"), `${new Date().toISOString()} ${message}\n`);
  } catch {
    // Nothing left to do — never fail the session over logging.
  }
}

async function main(): Promise<void> {
  const dir = spectatorDir();

  let raw: string;
  try {
    raw = await Bun.stdin.text();
  } catch (err) {
    logError(dir, `stdin read failed: ${err}`);
    return;
  }

  let payload: Record<string, unknown>;
  try {
    payload = JSON.parse(raw);
  } catch {
    logError(dir, `unparseable payload: ${raw.slice(0, 300)}`);
    return;
  }

  const tool = payload.tool_name;
  if (tool !== "SendMessage" && tool !== "AskUserQuestion") return;

  // routing (from SendMessage's tool_response) carries canonical sender/target
  // names + UI colors. Its `content` duplicates tool_input.message, so keep
  // only the identity fields.
  const response = (payload.tool_response ?? {}) as Record<string, unknown>;
  const rawRouting = (response.routing ?? {}) as Record<string, unknown>;
  const routing = {
    sender: rawRouting.sender ?? null,
    senderColor: rawRouting.senderColor ?? null,
    target: rawRouting.target ?? null,
    targetColor: rawRouting.targetColor ?? null,
  };

  const envelope: Record<string, unknown> = {
    v: 1,
    id: payload.tool_use_id ?? null,
    ts: new Date().toISOString(),
    tool,
    sessionId: payload.session_id ?? null,
    agentId: payload.agent_id ?? null,
    agentType: payload.agent_type ?? null,
    cwd: payload.cwd ?? null,
    input: payload.tool_input ?? {},
    routing,
  };

  // AskUserQuestion: the human's answers live in the tool response — capture
  // them so terminal-mode Q&A shows up in the spectator ("You" filter).
  if (tool === "AskUserQuestion") {
    envelope.response = payload.tool_response ?? null;
  }

  try {
    appendFileSync(join(dir, "events.jsonl"), JSON.stringify(envelope) + "\n");
  } catch (err) {
    logError(dir, `append failed: ${err}`);
  }

  // Spike-phase schema discovery: keep a few full raw payloads so we can see
  // exactly what Claude Code sends (field names are not fully documented).
  // Removed once the envelope is confirmed against real teammate traffic.
  if (process.env.SPECTATOR_CAPTURE_RAW === "1") {
    try {
      appendFileSync(join(dir, "raw-capture.jsonl"), raw.trim() + "\n");
    } catch {
      // best-effort
    }
  }
}

main()
  .catch((err) => logError(spectatorDir(), `unhandled: ${err}`))
  .finally(() => process.exit(0));
