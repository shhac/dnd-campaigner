/**
 * Tailer tests — backfill of existing lines, live append detection, and
 * partial-line safety (a write split across two fs events must not emit a
 * truncated line).
 */

import { describe, it, expect, afterEach } from "bun:test";
import { mkdtempSync, writeFileSync, appendFileSync, rmSync } from "fs";
import { join } from "path";
import { tmpdir } from "os";
import { EventLogTailer } from "../lib/tailer";

let dirs: string[] = [];
function tmp(): string {
  const d = mkdtempSync(join(tmpdir(), "tailer-test-"));
  dirs.push(d);
  return d;
}
afterEach(() => {
  for (const d of dirs) {
    try { rmSync(d, { recursive: true, force: true }); } catch {}
  }
  dirs = [];
});

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

describe("backfill", () => {
  it("emits each complete line and skips blanks", () => {
    const dir = tmp();
    const path = join(dir, "events.jsonl");
    writeFileSync(path, `{"a":1}\n\n{"a":2}\n`);
    const lines: string[] = [];
    const count = new EventLogTailer(path, (l) => lines.push(l)).backfill();
    expect(count).toBe(2);
    expect(lines).toEqual([`{"a":1}`, `{"a":2}`]);
  });

  it("returns 0 for a missing file without throwing", () => {
    const dir = tmp();
    const count = new EventLogTailer(join(dir, "missing.jsonl"), () => {}).backfill();
    expect(count).toBe(0);
  });

  it("buffers a trailing partial line (no newline) for start()", () => {
    const dir = tmp();
    const path = join(dir, "events.jsonl");
    writeFileSync(path, `{"a":1}\n{"partial":`);
    const lines: string[] = [];
    const count = new EventLogTailer(path, (l) => lines.push(l)).backfill();
    expect(count).toBe(1);
    expect(lines).toEqual([`{"a":1}`]);
  });
});

describe("live tailing", () => {
  it("emits lines appended after start()", async () => {
    const dir = tmp();
    const path = join(dir, "events.jsonl");
    writeFileSync(path, `{"a":1}\n`);
    const lines: string[] = [];
    const tailer = new EventLogTailer(path, (l) => lines.push(l));
    tailer.backfill();
    tailer.start();

    appendFileSync(path, `{"a":2}\n`);
    await sleep(120);
    appendFileSync(path, `{"a":3}\n`);
    await sleep(120);

    tailer.stop();
    expect(lines).toEqual([`{"a":1}`, `{"a":2}`, `{"a":3}`]);
  });

  it("does not emit a line until its newline arrives", async () => {
    const dir = tmp();
    const path = join(dir, "events.jsonl");
    writeFileSync(path, ``);
    const lines: string[] = [];
    const tailer = new EventLogTailer(path, (l) => lines.push(l));
    tailer.backfill();
    tailer.start();

    appendFileSync(path, `{"half":`);
    await sleep(120);
    expect(lines).toEqual([]);

    appendFileSync(path, `1}\n`);
    await sleep(120);
    expect(lines).toEqual([`{"half":1}`]);

    tailer.stop();
  });
});

it("catches up on lines appended before the watcher attaches (file initially absent)", async () => {
  const dir = mkdtempSync(join(tmpdir(), "tailer-attach-"));
  const logPath = join(dir, "events.jsonl");
  const lines: string[] = [];
  const tailer = new EventLogTailer(logPath, (line) => lines.push(line), { retryMs: 50 });

  // File doesn't exist yet: backfill is a no-op, start() enters the retry loop.
  tailer.backfill();
  tailer.start();

  // Everything written while the watcher is still retrying must not be lost.
  appendFileSync(logPath, '{"n":1}\n{"n":2}\n');
  await new Promise((r) => setTimeout(r, 150));

  expect(lines).toEqual(['{"n":1}', '{"n":2}']);

  // And live appends still flow after the catch-up.
  appendFileSync(logPath, '{"n":3}\n');
  await new Promise((r) => setTimeout(r, 100));
  expect(lines).toEqual(['{"n":1}', '{"n":2}', '{"n":3}']);

  tailer.stop();
  rmSync(dir, { recursive: true, force: true });
});
