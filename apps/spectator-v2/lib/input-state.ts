/**
 * Input-state derivation — reads the v1 file handshake in {playthrough}/spectator/
 * and produces a small, snapshot-able object the server pushes over WS whenever
 * the directory changes. This is what replaces v1's 1-second browser polling
 * loops: the server fs.watches the dir and resends this object on any change.
 *
 * The files themselves remain THE input transport (the CLI reads/writes them).
 * The server stays stateless about input — it only reflects the files.
 */

import { existsSync, readFileSync, readdirSync } from "fs";
import { join } from "path";

export interface PromptState {
  character: string;
  prompt: string;
  deadline?: number;
  choices?: Array<{ title: string; description?: string }>;
}

export interface InputState {
  isPaused: boolean;
  /** Per-character control mode, keyed by character id. */
  modes: Record<string, "human" | "full_auto">;
  /** Pending prompts awaiting a response, keyed by character id. */
  prompts: Record<string, PromptState>;
}

function readJson(path: string): Record<string, unknown> | null {
  try {
    return JSON.parse(readFileSync(path, "utf-8")) as Record<string, unknown>;
  } catch {
    return null;
  }
}

/**
 * Scan the spectator dir into an InputState. `characterIds` (from the campaign)
 * seeds the mode map so every known character has an explicit mode; prompts are
 * discovered from any `*-prompt.json` actually present.
 */
export function readInputState(dir: string, characterIds: string[] = []): InputState {
  const isPaused = existsSync(join(dir, "player.pause"));

  const modes: Record<string, "human" | "full_auto"> = {};
  for (const id of characterIds) {
    modes[id] = existsSync(join(dir, `${id}.auto`)) ? "full_auto" : "human";
  }

  const prompts: Record<string, PromptState> = {};
  let files: string[] = [];
  try {
    files = readdirSync(dir);
  } catch {
    files = [];
  }
  for (const file of files) {
    if (!file.endsWith("-prompt.json")) continue;
    const character = file.slice(0, -"-prompt.json".length);
    const data = readJson(join(dir, file));
    if (!data) continue;
    prompts[character] = {
      character,
      prompt: (data.prompt as string) ?? "",
      deadline: data.deadline as number | undefined,
      choices: data.choices as PromptState["choices"],
    };
    // A prompt file for an unknown character still implies it's human-driven.
    if (!(character in modes)) {
      modes[character] = existsSync(join(dir, `${character}.auto`)) ? "full_auto" : "human";
    }
  }

  return { isPaused, modes, prompts };
}
