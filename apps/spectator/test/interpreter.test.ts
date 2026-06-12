/**
 * Interpreter tests — drive the v2 interpreter with hook envelopes (the shape
 * the PostToolUse hook writes) and check tag→type mapping, sender resolution,
 * content cleaning, field/dice extraction, and internal-message filtering.
 *
 * The pure helpers are ported from v1's parser, so these mirror v1's corpus.
 */

import { describe, it, expect } from "bun:test";
import {
  interpret,
  extractTag,
  extractFields,
  extractDiceRolls,
  stripMetadataFields,
  cleanContent,
  tagToEventType,
} from "../lib/interpreter";
import type { HookEnvelope } from "../lib/events";

function env(opts: {
  agentType?: string | null;
  to?: string;
  message: string;
  summary?: string;
  type?: string;
}): HookEnvelope {
  return {
    v: 1,
    ts: "2026-06-12T18:30:00Z",
    sessionId: "s1",
    agentId: opts.agentType ?? null,
    agentType: opts.agentType ?? null,
    cwd: "/repo",
    input: {
      to: opts.to,
      message: opts.message,
      summary: opts.summary,
      type: opts.type,
    },
  };
}

function one(opts: Parameters<typeof env>[0]) {
  return interpret(env(opts), 0, 0);
}

describe("pure helpers", () => {
  it("extractTag", () => {
    expect(extractTag("[NARRATIVE]\nx")).toBe("NARRATIVE");
    expect(extractTag("[GM_TO_PLAYER]\ncharacter: eamon")).toBe("GM_TO_PLAYER");
    expect(extractTag("plain")).toBeUndefined();
    expect(extractTag("text [NARRATIVE] mid")).toBeUndefined();
  });

  it("extractFields", () => {
    const f = extractFields("character: eamon\nrequest_type: FULL_CONTEXT\n\nBody");
    expect(f.character).toBe("eamon");
    expect(f.request_type).toBe("FULL_CONTEXT");
  });

  it("extractDiceRolls", () => {
    expect(extractDiceRolls("Attack: 1d20+5 = [14]+5 = 19")[0]).toContain("1d20+5");
    expect(extractDiceRolls("Roll Required: Persuasion (1d20+4)")[0]).toContain("Persuasion");
    expect(extractDiceRolls("no dice")).toEqual([]);
  });

  it("stripMetadataFields", () => {
    expect(stripMetadataFields("character: e\nrequest_type: F\n\nThe body")).toBe("The body");
    expect(stripMetadataFields("just text\nmore")).toBe("just text\nmore");
  });

  it("cleanContent strips tag and metadata", () => {
    expect(cleanContent("[PLAYER_TO_GM]\ntype: ACTION\ncharacter: e\n\nI charge.")).toBe("I charge.");
  });

  it("tagToEventType maps and infers", () => {
    expect(tagToEventType("NARRATIVE", "gm", "*")).toBe("narrative");
    expect(tagToEventType(undefined, "gm", "eamon")).toBe("gm_to_player");
    expect(tagToEventType(undefined, "eamon", "gm")).toBe("player_to_gm");
    expect(tagToEventType(undefined, "eamon", "lasinne")).toBe("system");
  });
});

describe("tag → event type and recipients", () => {
  it("NARRATIVE broadcasts as gm", () => {
    const e = one({ agentType: "gm", to: "*", message: "[NARRATIVE]\n\nThe sun rises." })!;
    expect(e.type).toBe("narrative");
    expect(e.from).toBe("gm");
    expect(e.to).toBe("*");
    expect(e.content).toBe("The sun rises.");
  });

  it("GM_TO_PLAYER uses character/to as recipient", () => {
    const e = one({
      agentType: "gm",
      to: "eamon-lightward",
      message: "[GM_TO_PLAYER]\ncharacter: eamon-lightward\nrequest_type: FULL_CONTEXT\n\nWhat do you do?",
    })!;
    expect(e.type).toBe("gm_to_player");
    expect(e.from).toBe("gm");
    expect(e.to).toBe("eamon-lightward");
    expect(e.parsed.requestType).toBe("FULL_CONTEXT");
    expect(e.content).toBe("What do you do?");
  });

  it("PLAYER_TO_GM with metadata stripped", () => {
    const e = one({
      agentType: "eamon-lightward",
      to: "gm",
      message: "[PLAYER_TO_GM]\ntype: ACTION\ncharacter: eamon-lightward\n\nI draw my sword.",
    })!;
    expect(e.type).toBe("player_to_gm");
    expect(e.from).toBe("eamon-lightward");
    expect(e.to).toBe("gm");
    expect(e.content).toBe("I draw my sword.");
    expect(e.parsed.actionType).toBe("ACTION");
  });

  it("PLAYER_TO_PLAYER routes to named recipient", () => {
    const e = one({
      agentType: "eamon-lightward",
      to: "lasinne",
      message: "[PLAYER_TO_PLAYER]\nto: lasinne\ncharacter: eamon-lightward\n\n*whispers* Watch the innkeeper.",
    })!;
    expect(e.type).toBe("player_to_player");
    expect(e.to).toBe("lasinne");
    expect(e.content).toContain("Watch the innkeeper");
  });

  it("DICE_RESULT extracts rolls", () => {
    const e = one({
      agentType: "eamon-lightward",
      to: "gm",
      message: "[DICE_RESULT]\ncharacter: eamon-lightward\n\nPersuasion: 1d20+4 = [17]+4 = 21",
    })!;
    expect(e.type).toBe("dice_result");
    expect(e.parsed.diceRolls).toHaveLength(1);
  });

  it("NARRATOR_NOTE attributed to narrator agentType", () => {
    const e = one({ agentType: "narrator", to: "team-lead", message: "[NARRATOR_NOTE]\n\nScene written." })!;
    expect(e.type).toBe("narrator_note");
    expect(e.from).toBe("narrator");
  });

  it("SESSION_COMMAND broadcasts", () => {
    const e = one({ agentType: "team-lead", to: "gm", message: "[SESSION_COMMAND]\ncommand: end" })!;
    expect(e.type).toBe("session_command");
    expect(e.to).toBe("*");
  });

  it("ASK_PLAYER goes to human, from gm", () => {
    const e = one({ agentType: "gm", to: "eamon-lightward", message: "[ASK_PLAYER]\ncharacter: eamon-lightward\n\nHow do you respond?" })!;
    expect(e.type).toBe("ask_player");
    expect(e.from).toBe("gm");
  });

  it("untagged GM message infers gm_to_player", () => {
    const e = one({ agentType: "gm", to: "eamon-lightward", message: "You notice a shadow." })!;
    expect(e.type).toBe("gm_to_player");
    expect(e.to).toBe("eamon-lightward");
  });
});

describe("sender resolution", () => {
  it("prefers the hook agentType", () => {
    const e = one({ agentType: "silani-shen", to: "gm", message: "Ready." })!;
    expect(e.from).toBe("silani-shen");
  });

  it("falls back to tag inference when agentType is generic", () => {
    const e = one({ agentType: "claude", to: "*", message: "[NARRATIVE]\n\nThe tavern is quiet." })!;
    expect(e.from).toBe("gm");
  });

  it("falls back to team-lead for untagged generic sender", () => {
    const e = one({ agentType: null, to: "gm", message: "Session starting." })!;
    expect(e.from).toBe("team-lead");
  });
});

describe("internal message filtering", () => {
  it("drops shutdown_request by input.type", () => {
    expect(one({ agentType: "gm", to: "narrator", message: "", type: "shutdown_request" })).toBeNull();
  });

  it("drops structured shutdown/plan-approval message objects", () => {
    const e = interpret(
      {
        v: 1,
        ts: "t",
        sessionId: "s",
        agentId: "team-lead",
        agentType: "team-lead",
        cwd: "/r",
        input: { to: "gm", message: { type: "shutdown_response", request_id: "x", approve: true } },
      },
      0,
      0
    );
    expect(e).toBeNull();
  });
});

describe("seq/bucket/summary passthrough", () => {
  it("carries seq, bucket, summary, agentType", () => {
    const e = interpret(env({ agentType: "gm", to: "*", message: "[NARRATIVE]\n\nx", summary: "Scene 1" }), 7, 3)!;
    expect(e.seq).toBe(7);
    expect(e.bucket).toBe(3);
    expect(e.id).toBe("evt-7");
    expect(e.summary).toBe("Scene 1");
    expect(e.agentType).toBe("gm");
  });
});
