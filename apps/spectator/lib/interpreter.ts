/**
 * Interpreter — turns a raw hook envelope into a display-ready SpectatorEvent.
 *
 * This is the single place tag→type mapping, field extraction, sender
 * resolution and dice extraction live. The pure helpers (extractTag,
 * extractFields, extractDiceRolls, cleanContent) are ported verbatim from the
 * v1 parser so the v1 test corpus still applies.
 *
 * v2 sender model (validated by the hook spike): the hook envelope carries the
 * real `agentType`/`agentId` of the sending teammate, so we don't have to infer
 * the team-lead-vs-GM relay the way v1 did. We still fall back to content-tag
 * inference when the hook fields are absent.
 */

import {
  BROADCAST,
  GM,
  NARRATOR,
  TEAM_LEAD,
  HUMAN,
  type HookEnvelope,
  type ParsedFields,
  type SendMessageInput,
  type SpectatorEvent,
  type SpectatorEventType,
} from "./events";

/**
 * Interpret one envelope into zero or more display events. AskUserQuestion
 * envelopes yield an ask_player event plus a human_response when the answers
 * are present; SendMessage envelopes yield at most one event. `nextSeq` is
 * owned by the caller (session state) so seq stays the canonical total order.
 */
export function interpretEnvelope(
  env: HookEnvelope,
  nextSeq: () => number,
  bucket: number
): SpectatorEvent[] {
  if (env.tool === "AskUserQuestion") return interpretAsk(env, nextSeq, bucket);
  const event = interpret(env, nextSeq(), bucket);
  return event ? [event] : [];
}

/** Pull the human's answer strings out of an AskUserQuestion tool response. */
function extractAnswers(response: unknown): string | null {
  if (!response || typeof response !== "object") return null;
  const rec = response as Record<string, unknown>;
  const answers = rec.answers;
  if (answers && typeof answers === "object") {
    const parts = Object.values(answers as Record<string, unknown>)
      .filter((v) => typeof v === "string" && v.trim());
    if (parts.length) return parts.join("\n");
  }
  if (typeof rec.answer === "string") return rec.answer;
  return null;
}

function interpretAsk(
  env: HookEnvelope,
  nextSeq: () => number,
  bucket: number
): SpectatorEvent[] {
  const from = resolveSender(env, undefined);
  const questions = (env.input.questions ?? [])
    .map((q) => q.question)
    .filter((q): q is string => !!q);
  if (questions.length === 0) return [];

  const events: SpectatorEvent[] = [];
  const askSeq = nextSeq();
  events.push({
    seq: askSeq,
    bucket,
    id: `evt-${askSeq}`,
    timestamp: env.ts,
    type: "ask_player",
    from,
    to: HUMAN,
    content: questions.join("\n\n"),
    summary: env.input.summary,
    agentType: env.agentType ?? undefined,
    parsed: { diceRolls: [] },
  });

  const answer = extractAnswers(env.response);
  if (answer) {
    const answerSeq = nextSeq();
    events.push({
      seq: answerSeq,
      bucket,
      id: `evt-${answerSeq}`,
      timestamp: env.ts,
      type: "human_response",
      from: HUMAN,
      to: from,
      content: answer,
      parsed: { diceRolls: [] },
    });
  }
  return events;
}

/** Extract the leading protocol tag, e.g. "[NARRATIVE]" -> "NARRATIVE". */
export function extractTag(content: string): string | undefined {
  const match = content.match(/^\[([A-Z_]+)\]/);
  return match ? match[1] : undefined;
}

function stripTag(content: string): string {
  return content.replace(/^\[[A-Z_]+\]\s*\n?/, "");
}

/** Map a protocol tag to a SpectatorEvent type. */
export function tagToEventType(
  tag: string | undefined,
  from: string,
  to: string
): SpectatorEventType {
  switch (tag) {
    case "NARRATIVE":
      return "narrative";
    case "GM_TO_PLAYER":
      return "gm_to_player";
    case "PLAYER_TO_GM":
      return "player_to_gm";
    case "PLAYER_TO_PLAYER":
      return "player_to_player";
    case "PLAYER_TO_PARTY":
      return "player_to_party";
    case "ACTIVITY":
      return "activity";
    case "DICE_RESULT":
      return "dice_result";
    case "SESSION_COMMAND":
      return "session_command";
    case "COMMAND_ACK":
      return "command_ack";
    case "SESSION_END":
      return "session_end";
    case "ASK_PLAYER":
      return "ask_player";
    case "NARRATOR_NOTE":
      return "narrator_note";
    default:
      if (from === GM && to !== BROADCAST) return "gm_to_player";
      if (to === GM && from !== GM) return "player_to_gm";
      return "system";
  }
}

/** Extract YAML-like `key: value` fields from message content. */
export function extractFields(content: string): Record<string, string> {
  const fields: Record<string, string> = {};
  for (const line of content.split("\n")) {
    const match = line.match(/^(\w[\w_]*)\s*:\s*(.+)$/);
    if (match) fields[match[1]] = match[2].trim();
  }
  return fields;
}

/** Extract dice-roll expressions, e.g. "1d20+5 = [14]+5 = 19". */
export function extractDiceRolls(content: string): string[] {
  const rolls: string[] = [];
  const resultPattern = /\d+d\d+(?:[+-]\d+)?\s*=\s*\[\d+\][^\n]*/g;
  let match: RegExpExecArray | null;
  while ((match = resultPattern.exec(content)) !== null) rolls.push(match[0]);
  if (rolls.length === 0) {
    const reqPattern = /Roll\s*(?:Required)?:\s*[^\n]+\(\d+d\d+[^\)]*\)/gi;
    while ((match = reqPattern.exec(content)) !== null) rolls.push(match[0]);
  }
  return rolls;
}

/** Strip leading metadata field lines (type, character, request_type, ...). */
export function stripMetadataFields(content: string): string {
  const metadataPattern =
    /^(type|character|scene_number|scene_slug|request_type|recipient|to|from)\s*:/;
  const lines = content.split("\n");
  let i = 0;
  while (i < lines.length && (metadataPattern.test(lines[i]) || lines[i].trim() === "")) {
    i++;
  }
  return lines.slice(i).join("\n");
}

/** Clean content for display: strip protocol tag and metadata fields. */
export function cleanContent(content: string): string {
  return stripMetadataFields(stripTag(content));
}

/** Coerce a SendMessage message/content field to a string. */
function messageText(input: SendMessageInput): string {
  const raw = input.content ?? input.message ?? "";
  if (typeof raw === "string") return raw;
  // Structured protocol messages (shutdown etc.) — stringify for visibility.
  try {
    return JSON.stringify(raw);
  } catch {
    return "";
  }
}

/** True if a SendMessage is internal team plumbing we never want to display. */
function isInternalMessage(input: SendMessageInput): boolean {
  const msgType = input.type;
  if (msgType === "shutdown_request" || msgType === "shutdown_approved" || msgType === "shutdown_response") {
    return true;
  }
  if (typeof input.message === "object" && input.message) {
    const t = (input.message as Record<string, unknown>).type;
    if (t === "shutdown_request" || t === "shutdown_response" || t === "plan_approval_request" || t === "plan_approval_response") {
      return true;
    }
  }
  return false;
}

/**
 * Resolve the sending agent ID.
 *
 * Primary: the hook's agentType (the spawned subagent's type == its id in this
 * project, e.g. "gm", "narrator", "eamon-lightward"). Fallback: infer from the
 * protocol tag the way v1 did, since some senders (the team-lead relay) carry a
 * generic agentType.
 */
export function resolveSender(env: HookEnvelope, tag: string | undefined): string {
  const fromHook = env.agentType?.trim();
  if (fromHook && fromHook !== "claude" && fromHook !== "general-purpose") {
    return fromHook;
  }
  // No useful hook identity — fall back to tag-based inference.
  if (tag === "NARRATIVE" || tag === "GM_TO_PLAYER" || tag === "ASK_PLAYER") return GM;
  if (tag === "NARRATOR_NOTE") return NARRATOR;
  if (tag === "SESSION_COMMAND") return TEAM_LEAD;
  return fromHook || TEAM_LEAD;
}

/**
 * Interpret one hook envelope into a SpectatorEvent. `seq`/`bucket` are assigned
 * by the caller (the session state), which owns ordering and bucketing.
 *
 * Returns null for messages that should never be displayed (shutdown plumbing).
 */
export function interpret(
  env: HookEnvelope,
  seq: number,
  bucket: number
): SpectatorEvent | null {
  const input = env.input ?? {};
  if (isInternalMessage(input)) return null;

  const rawContent = messageText(input);
  const tag = extractTag(rawContent);
  const fields = extractFields(rawContent);
  const from = resolveSender(env, tag);

  const rawTo = (input.to ?? input.recipient ?? BROADCAST) as string;
  // GM direct prompts name the recipient via `character:`; honour to/recipient first.
  const to =
    fields.to ||
    fields.recipient ||
    (from === GM && fields.character ? fields.character : null) ||
    rawTo ||
    BROADCAST;

  const type = tagToEventType(tag, from, to);
  const content = cleanContent(rawContent);

  const parsed: ParsedFields = {
    tag,
    requestType: fields.request_type,
    character: fields.character,
    sceneNumber: fields.scene_number,
    sceneSlug: fields.scene_slug,
    actionType: fields.type,
    diceRolls: extractDiceRolls(rawContent),
  };

  return {
    seq,
    bucket,
    id: `evt-${seq}`,
    timestamp: env.ts,
    type,
    from,
    to: tag === "NARRATIVE" || type === "session_command" || type === "session_end" ? BROADCAST : to,
    content,
    summary: input.summary,
    agentType: env.agentType ?? undefined,
    parsed,
  };
}
