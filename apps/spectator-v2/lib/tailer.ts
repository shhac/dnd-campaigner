/**
 * Tailer — follows the append-only events.jsonl written by the hook.
 *
 * Emits each complete line to a callback in file order. Tracks a byte offset so
 * only new bytes are read on change, and buffers a trailing partial line until
 * its newline arrives (the hook appends with a trailing "\n", but fs.watch can
 * fire mid-write). File order is the canonical event order — no timestamp
 * merging, unlike v1.
 */

import {
  watch,
  readFileSync,
  openSync,
  readSync,
  closeSync,
  statSync,
  type FSWatcher,
} from "fs";
import { debounce } from "./utils";

export type LineCallback = (line: string) => void;

export class EventLogTailer {
  private path: string;
  private offset = 0;
  private buffer = "";
  private watcher: FSWatcher | null = null;
  private onLine: LineCallback;
  private debouncedRead: () => void;
  private retryTimer: ReturnType<typeof setTimeout> | null = null;
  private retryMs: number;

  constructor(path: string, onLine: LineCallback, opts?: { retryMs?: number }) {
    this.path = path;
    this.onLine = onLine;
    this.retryMs = opts?.retryMs ?? 1000;
    this.debouncedRead = debounce(() => this.readNew(), 30);
  }

  /**
   * Read everything already in the file and emit each line. Returns the count.
   * Sets the offset to end-of-file so start() only sees new appends.
   */
  backfill(): number {
    let count = 0;
    try {
      const content = readFileSync(this.path, "utf-8");
      this.offset = Buffer.byteLength(content, "utf-8");
      const lines = content.split("\n");
      // A trailing partial line (no newline yet) stays buffered for start().
      this.buffer = lines.pop() ?? "";
      for (const line of lines) {
        if (!line.trim()) continue;
        this.onLine(line);
        count++;
      }
    } catch {
      // File doesn't exist yet — fine, start() will retry.
    }
    return count;
  }

  /** Begin watching for appended lines. */
  start(): void {
    if (this.watcher) return;
    try {
      this.watcher = watch(this.path, () => this.debouncedRead());
      // Catch up on anything appended between backfill (or a failed attach
      // attempt) and the watcher actually attaching — those bytes produce no
      // watch event, so without this they would never be read.
      this.readNew();
    } catch {
      // File may not exist yet — retry until it does.
      this.retryTimer = setTimeout(() => {
        this.retryTimer = null;
        this.start();
      }, this.retryMs);
    }
  }

  private readNew(): void {
    let stat;
    try {
      stat = statSync(this.path);
    } catch {
      return;
    }
    // Truncation/rotation: reset and re-read from the top.
    if (stat.size < this.offset) {
      this.offset = 0;
      this.buffer = "";
    }
    if (stat.size <= this.offset) return;

    const bytesToRead = stat.size - this.offset;
    const buf = Buffer.alloc(bytesToRead);
    let fd: number;
    try {
      fd = openSync(this.path, "r");
    } catch {
      return;
    }
    try {
      readSync(fd, buf, 0, bytesToRead, this.offset);
    } finally {
      closeSync(fd);
    }
    this.offset = stat.size;
    this.buffer += buf.toString("utf-8");

    const lines = this.buffer.split("\n");
    this.buffer = lines.pop() ?? "";
    for (const line of lines) {
      if (!line.trim()) continue;
      this.onLine(line);
    }
  }

  stop(): void {
    if (this.watcher) {
      this.watcher.close();
      this.watcher = null;
    }
    if (this.retryTimer) {
      clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
  }
}
