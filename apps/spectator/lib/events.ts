/**
 * Event schema for spectator v2.
 *
 * Two layers:
 *  - HookEnvelope: the raw line written by the PostToolUse hook
 *    (hooks/emit-event.ts). One JSON object per captured tool call
 *    (SendMessage, AskUserQuestion).
 *  - SpectatorEvent: the interpreted, display-ready event the server keeps in
 *    state and ships to the browser. `seq` is the canonical total order
 *    (assigned in log-file order), so the client never has to merge or
 *    re-sort streams the way v1 did.
 */

/** Raw envelope appended by the hook. Field names mirror emit-event.ts. */
export interface HookEnvelope {
  v: number;
  ts: string;
  /** "SendMessage" (default for envelopes written before this field existed) or "AskUserQuestion". */
  tool?: string | null;
  sessionId: string | null;
  agentId: string | null;
  agentType: string | null;
  cwd: string | null;
  input: SendMessageInput & AskUserQuestionInput;
  /** AskUserQuestion only: the tool response carrying the human's answers. */
  response?: unknown;
}

/** The SendMessage tool_input shape (only the fields we read). */
export interface SendMessageInput {
  to?: string;
  recipient?: string;
  message?: string | Record<string, unknown>;
  content?: string;
  summary?: string;
  type?: string;
}

/** The AskUserQuestion tool_input shape (only the fields we read). */
export interface AskUserQuestionInput {
  questions?: Array<{
    question?: string;
    header?: string;
    options?: Array<{ label?: string; description?: string }>;
  }>;
}

export type SpectatorEventType =
  | "narrative"
  | "gm_to_player"
  | "player_to_gm"
  | "player_to_player"
  | "player_to_party"
  | "activity"
  | "dice_result"
  | "session_command"
  | "command_ack"
  | "session_end"
  | "ask_player"
  | "human_response"
  | "narrator_note"
  | "system";

export interface ParsedFields {
  tag?: string;
  requestType?: string;
  character?: string;
  sceneNumber?: string;
  sceneSlug?: string;
  actionType?: string;
  diceRolls?: string[];
}

export interface SpectatorEvent {
  /** Canonical total order — assigned in log-file order by the session state. */
  seq: number;
  /** Session bucket this event belongs to (see state.ts bucketing). */
  bucket: number;
  id: string;
  timestamp: string;
  type: SpectatorEventType;
  from: string;
  to: string;
  content: string;
  summary?: string;
  agentType?: string;
  parsed: ParsedFields;
}

/** Broadcast recipient sentinel. */
export const BROADCAST = "*";

/** System agent IDs that are never player characters. */
export const GM = "gm";
export const NARRATOR = "narrator";
export const TEAM_LEAD = "team-lead";
export const HUMAN = "human";

/**
 * Parse a raw events.jsonl line into a HookEnvelope, or null if malformed.
 * Tolerant by design — a bad line must never crash the tailer.
 */
export function parseEnvelope(line: string): HookEnvelope | null {
  const trimmed = line.trim();
  if (!trimmed) return null;
  try {
    const obj = JSON.parse(trimmed) as Record<string, unknown>;
    if (!obj || typeof obj !== "object") return null;
    if (!("input" in obj)) return null;
    return {
      v: typeof obj.v === "number" ? obj.v : 1,
      ts: typeof obj.ts === "string" ? obj.ts : new Date().toISOString(),
      tool: (obj.tool as string) ?? "SendMessage",
      sessionId: (obj.sessionId as string) ?? null,
      agentId: (obj.agentId as string) ?? null,
      agentType: (obj.agentType as string) ?? null,
      cwd: (obj.cwd as string) ?? null,
      input: (obj.input as SendMessageInput & AskUserQuestionInput) ?? {},
      response: obj.response,
    };
  } catch {
    return null;
  }
}
