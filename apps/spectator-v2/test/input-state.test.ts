/**
 * Input-state tests — deriving the snapshot-able input object from the v1 file
 * handshake in {playthrough}/spectator/: pause flag, per-character modes, and
 * pending prompts (including orphaned prompt files for unknown characters).
 */

import { describe, it, expect, afterEach } from "bun:test";
import { mkdtempSync, writeFileSync, rmSync } from "fs";
import { join } from "path";
import { tmpdir } from "os";
import { readInputState } from "../lib/input-state";

let dirs: string[] = [];
function tmp(): string {
  const d = mkdtempSync(join(tmpdir(), "input-state-test-"));
  dirs.push(d);
  return d;
}
afterEach(() => {
  for (const d of dirs) {
    try { rmSync(d, { recursive: true, force: true }); } catch {}
  }
  dirs = [];
});

describe("readInputState", () => {
  it("defaults to unpaused, human modes, no prompts", () => {
    const dir = tmp();
    const state = readInputState(dir, ["eamon-lightward", "silani-shen"]);
    expect(state.isPaused).toBe(false);
    expect(state.modes).toEqual({ "eamon-lightward": "human", "silani-shen": "human" });
    expect(state.prompts).toEqual({});
  });

  it("reflects the pause flag", () => {
    const dir = tmp();
    writeFileSync(join(dir, "player.pause"), "");
    expect(readInputState(dir, []).isPaused).toBe(true);
  });

  it("marks a character full_auto when its .auto flag exists", () => {
    const dir = tmp();
    writeFileSync(join(dir, "eamon-lightward.auto"), "");
    const state = readInputState(dir, ["eamon-lightward", "silani-shen"]);
    expect(state.modes["eamon-lightward"]).toBe("full_auto");
    expect(state.modes["silani-shen"]).toBe("human");
  });

  it("surfaces a pending prompt with its choices", () => {
    const dir = tmp();
    writeFileSync(
      join(dir, "eamon-lightward-prompt.json"),
      JSON.stringify({
        character: "eamon-lightward",
        prompt: "What do you do?",
        deadline: 123,
        choices: [{ title: "Investigate", description: "Look closer" }],
      })
    );
    const state = readInputState(dir, ["eamon-lightward"]);
    expect(state.prompts["eamon-lightward"].prompt).toBe("What do you do?");
    expect(state.prompts["eamon-lightward"].deadline).toBe(123);
    expect(state.prompts["eamon-lightward"].choices).toEqual([{ title: "Investigate", description: "Look closer" }]);
  });

  it("includes prompts for characters not in the campaign list", () => {
    const dir = tmp();
    writeFileSync(join(dir, "mystery-guest-prompt.json"), JSON.stringify({ prompt: "Hello?" }));
    const state = readInputState(dir, ["eamon-lightward"]);
    expect(state.prompts["mystery-guest"].prompt).toBe("Hello?");
    expect(state.modes["mystery-guest"]).toBe("human");
  });

  it("ignores malformed prompt files", () => {
    const dir = tmp();
    writeFileSync(join(dir, "eamon-lightward-prompt.json"), "{not json");
    const state = readInputState(dir, ["eamon-lightward"]);
    expect(state.prompts).toEqual({});
  });
});
