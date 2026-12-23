/**
 * SessionState tests — line ingestion, seq assignment, session bucketing,
 * agent derivation, campaign enrichment, metadata detection, and the snapshot
 * shape the server ships to clients.
 */

import { describe, it, expect } from "bun:test";
import { SessionState } from "../lib/state";
import type { HookEnvelope } from "../lib/events";

function line(opts: {
  agentType?: string | null;
  to?: string;
  message: string;
  ts?: string;
}): string {
  const env: HookEnvelope = {
    v: 1,
    ts: opts.ts ?? "2026-06-12T18:30:00Z",
    sessionId: "s1",
    agentId: opts.agentType ?? null,
    agentType: opts.agentType ?? null,
    cwd: "/repo",
    input: { to: opts.to, message: opts.message },
  };
  return JSON.stringify(env);
}

describe("ingestion and seq", () => {
  it("assigns monotonic seq across events", () => {
    const s = new SessionState();
    const a = s.ingestLine(line({ agentType: "gm", to: "*", message: "[NARRATIVE]\n\nOne." }))[0];
    const b = s.ingestLine(line({ agentType: "gm", to: "*", message: "[NARRATIVE]\n\nTwo." }))[0];
    expect(a.seq).toBe(0);
    expect(b.seq).toBe(1);
  });

  it("returns null for malformed lines without consuming a seq", () => {
    const s = new SessionState();
    expect(s.ingestLine("not json")).toEqual([]);
    const e = s.ingestLine(line({ agentType: "gm", to: "*", message: "[NARRATIVE]\n\nReal." }))[0];
    // Unparseable lines never reach the interpreter, so seq stays at 0.
    expect(e.seq).toBe(0);
  });

  it("drops internal shutdown plumbing", () => {
    const s = new SessionState();
    const env: HookEnvelope = {
      v: 1, ts: "t", sessionId: "s", agentId: "team-lead", agentType: "team-lead", cwd: "/r",
      input: { to: "gm", message: { type: "shutdown_request" } as unknown as string },
    };
    expect(s.ingestLine(JSON.stringify(env))).toEqual([]);
  });
});

describe("bucketing", () => {
  it("opens a new bucket on a session_start marker", () => {
    const s = new SessionState();
    s.ingestLine(line({ agentType: "gm", to: "*", message: "[NARRATIVE]\n\nPre-session chatter." }));
    s.ingestLine(line({ agentType: "team-lead", to: "gm", message: "[SESSION_COMMAND]\ncommand: session_start\ncampaign: the-dimming" }));
    s.ingestLine(line({ agentType: "gm", to: "*", message: "[NARRATIVE]\n\nThe game begins." }));

    const snap = s.snapshot();
    expect(snap.buckets.length).toBe(2);
    expect(snap.activeBucket).toBe(1);
    // Snapshot only carries the active bucket's events.
    expect(snap.events.every((e) => e.bucket === 1)).toBe(true);
    expect(snap.events.some((e) => e.content.includes("The game begins"))).toBe(true);
    expect(snap.events.some((e) => e.content.includes("Pre-session"))).toBe(false);
  });

  it("creates an implicit bucket 0 when no marker has been seen", () => {
    const s = new SessionState();
    s.ingestLine(line({ agentType: "gm", to: "*", message: "[NARRATIVE]\n\nNo marker yet." }));
    const snap = s.snapshot();
    expect(snap.buckets.length).toBe(1);
    expect(snap.activeBucket).toBe(0);
  });
});

describe("agent derivation", () => {
  it("registers visible senders and skips team-lead/human", () => {
    const s = new SessionState();
    s.ingestLine(line({ agentType: "gm", to: "*", message: "[NARRATIVE]\n\nx" }));
    s.ingestLine(line({ agentType: "eamon-lightward", to: "gm", message: "[PLAYER_TO_GM]\n\nReady." }));
    s.ingestLine(line({ agentType: "team-lead", to: "gm", message: "[SESSION_COMMAND]\ncommand: noop" }));

    const agents = s.snapshot().agents;
    expect(Object.keys(agents).sort()).toEqual(["eamon-lightward", "gm"]);
    expect(agents["eamon-lightward"].role).toBe("player");
    expect(agents["gm"].role).toBe("gm");
  });

  it("marks status ended on session_end", () => {
    const s = new SessionState();
    s.ingestLine(line({ agentType: "gm", to: "*", message: "[SESSION_END]\n\nDone." }));
    expect(s.snapshot().status).toBe("ended");
  });

  it("tracks current scene from scene_number/scene_slug", () => {
    const s = new SessionState();
    s.ingestLine(line({
      agentType: "narrator",
      to: "team-lead",
      message: "[NARRATOR_NOTE]\nscene_number: 3\nscene_slug: the-well\n\nScene saved.",
    }));
    expect(s.snapshot().currentScene).toBe("the-well");
  });
});

describe("campaign enrichment and metadata", () => {
  it("detects pending campaign and playthrough markers", () => {
    const s = new SessionState();
    s.ingestLine(line({
      agentType: "team-lead",
      to: "gm",
      message: "[SESSION_COMMAND]\ncommand: session_start\ncampaign: the-dimming\nplaythrough: playthroughs/the-dimming/playthrough-1",
    }));
    expect(s.pendingCampaignName).toBe("the-dimming");
    expect(s.playthroughPath).toBe("playthroughs/the-dimming/playthrough-1");
  });

  it("enriches a known agent's card from setCampaign", () => {
    const s = new SessionState();
    s.ingestLine(line({ agentType: "eamon-lightward", to: "gm", message: "[PLAYER_TO_GM]\n\nReady." }));
    s.setCampaign({
      name: "test",
      title: "Test",
      characters: [
        { id: "eamon-lightward", name: "Eamon Lightward", race: "Human", class_: "Cleric", level: 3, hp: { current: 24, max: 24 }, ac: 16, role: "player" },
      ],
    });
    const agent = s.snapshot().agents["eamon-lightward"];
    expect(agent.name).toBe("Eamon Lightward");
    expect(agent.character?.ac).toBe(16);
  });
});

describe("campaign sheet parsing (real sheet formats)", () => {
  it("reads bold table fields, slash HP, and annotated AC from the-dimming sheets", async () => {
    const { readCampaign } = await import("../lib/campaign");
    const campaign = readCampaign(process.cwd(), "the-dimming");
    const eamon = campaign.characters.find((c) => c.id === "eamon-lightward");
    expect(eamon).toBeDefined();
    expect(eamon!.race).toContain("Human");
    expect(eamon!.class_).toContain("Fighter");
    expect(eamon!.hp).toEqual({ current: 11, max: 11 });
    expect(eamon!.ac).toBe(14);
  });
});

describe("AskUserQuestion envelopes (terminal-mode input)", () => {
  it("yields an ask_player and a human_response from one answered envelope", () => {
    const s = new SessionState();
    const envelope = JSON.stringify({
      v: 1,
      ts: "2026-06-12T12:00:00.000Z",
      tool: "AskUserQuestion",
      sessionId: "sess",
      agentId: "x",
      agentType: "eamon-lightward",
      cwd: null,
      input: {
        questions: [{ question: "Take the job?", header: "Decision", options: [{ label: "Yes" }, { label: "No" }] }],
      },
      response: { answers: { "Take the job?": "Yes" } },
    });
    const events = s.ingestLine(envelope);
    expect(events.length).toBe(2);
    expect(events[0].type).toBe("ask_player");
    expect(events[0].from).toBe("eamon-lightward");
    expect(events[0].to).toBe("human");
    expect(events[0].content).toContain("Take the job?");
    expect(events[1].type).toBe("human_response");
    expect(events[1].from).toBe("human");
    expect(events[1].to).toBe("eamon-lightward");
    expect(events[1].content).toBe("Yes");
    expect(events[1].seq).toBe(events[0].seq + 1);
  });

  it("yields only the ask_player when no answer is present", () => {
    const s = new SessionState();
    const envelope = JSON.stringify({
      v: 1,
      ts: "2026-06-12T12:00:00.000Z",
      tool: "AskUserQuestion",
      sessionId: "sess",
      agentId: "x",
      agentType: "korimeth",
      cwd: null,
      input: { questions: [{ question: "React how?" }] },
    });
    const events = s.ingestLine(envelope);
    expect(events.length).toBe(1);
    expect(events[0].type).toBe("ask_player");
  });
});
