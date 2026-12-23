/**
 * Session state — the single interpreter pipeline for spectator v2.
 *
 * Raw lines from the tailer come in here. Each line is parsed into a hook
 * envelope, assigned a monotonic `seq` (= line index, the canonical total
 * order), bucketed by session, interpreted into a SpectatorEvent, and folded
 * into derived state (agents, status, current scene).
 *
 * Buckets: a game session is delimited by `[SESSION_COMMAND] ... session_start`
 * markers. One repo runs one game at a time; the default view is the latest
 * bucket. Everything before the first marker lands in bucket 0.
 *
 * The store is the source of truth the server ships to browsers:
 *  - snapshot(): full state for a newly-connected client
 *  - the server broadcasts each interpreted event as an `append`
 */

import { parseEnvelope, BROADCAST, GM, type SpectatorEvent } from "./events";
import { interpretEnvelope } from "./interpreter";
import {
  isVisibleAgent,
  inferRole,
  formatAgentName,
  getAgentMetadata,
  type AgentRole,
} from "./agents";
import type { CampaignInfo, CharacterInfo } from "./campaign";

export interface AgentState {
  id: string;
  name: string;
  status: "active" | "idle" | "terminated";
  lastActivity?: string;
  lastActivityTime?: string;
  role: AgentRole;
  character?: CharacterInfo;
}

export type SessionStatus = "starting" | "active" | "ending" | "ended";

export interface Bucket {
  index: number;
  startedAt: string;
  /** First non-empty content line of the session_start marker, for the picker. */
  label: string;
}

export interface StateSnapshot {
  events: SpectatorEvent[];
  agents: Record<string, AgentState>;
  agentMeta: ReturnType<typeof getAgentMetadata>;
  campaign: CampaignInfo | null;
  buckets: Bucket[];
  activeBucket: number;
  currentScene: string | null;
  status: SessionStatus;
}

const MAX_EVENTS = 8000;

export class SessionState {
  private seq = 0;
  private bucketIndex = 0;
  private events: SpectatorEvent[] = [];
  private agents = new Map<string, AgentState>();
  private buckets: Bucket[] = [];
  private campaign: CampaignInfo | null = null;
  private characterLookup = new Map<string, CharacterInfo>();
  private currentScene: string | null = null;
  private status: SessionStatus = "starting";

  /** Hook fired for each interpreted, displayable event (server broadcasts it). */
  onEvent: ((event: SpectatorEvent) => void) | null = null;
  /** Hook fired when derived state (agents/status/scene) changed. */
  onStateChange: (() => void) | null = null;

  /** Detected campaign name (from a `campaign:` marker), pending enrichment. */
  pendingCampaignName: string | null = null;
  /** Detected playthrough path (from a `playthrough:` marker). */
  playthroughPath: string | null = null;

  /**
   * Ingest one raw events.jsonl line. Returns the displayable events it
   * produced — usually one, two for an answered AskUserQuestion, none for
   * malformed lines or internal plumbing.
   */
  ingestLine(line: string): SpectatorEvent[] {
    const env = parseEnvelope(line);
    if (!env) return [];

    const rawContent =
      typeof env.input?.message === "string"
        ? env.input.message
        : typeof env.input?.content === "string"
          ? env.input.content
          : "";

    // Open a new bucket on a session_start marker before interpreting it.
    if (/session_start/i.test(rawContent) && /SESSION_COMMAND/.test(rawContent)) {
      this.bucketIndex = this.buckets.length;
      this.buckets.push({
        index: this.bucketIndex,
        startedAt: env.ts,
        label: firstContentLine(rawContent) || `Session ${this.bucketIndex + 1}`,
      });
      this.status = "active";
    } else if (this.buckets.length === 0) {
      // Pre-marker events get an implicit bucket 0 so the picker always has one.
      this.buckets.push({ index: 0, startedAt: env.ts, label: "Session 1" });
    }

    const events = interpretEnvelope(env, () => this.seq++, this.bucketIndex);
    for (const event of events) {
      this.appendEvent(event);
      this.detectMetadata(event);
      this.updateDerived(event);
    }
    return events;
  }

  private appendEvent(event: SpectatorEvent): void {
    this.events.push(event);
    if (this.events.length > MAX_EVENTS) {
      this.events = this.events.slice(-MAX_EVENTS);
    }
  }

  private detectMetadata(event: SpectatorEvent): void {
    if (event.type !== "session_command" && event.type !== "system") return;
    const campaignMatch = event.content.match(/campaign:\s*([a-z0-9-]+)/i);
    if (campaignMatch && !this.campaign) {
      this.pendingCampaignName = campaignMatch[1];
    }
    const playthroughMatch = event.content.match(/playthrough:\s*(\S+)/i);
    if (playthroughMatch && !this.playthroughPath) {
      this.playthroughPath = playthroughMatch[1];
    }
  }

  private updateDerived(event: SpectatorEvent): void {
    const from = event.from;
    if (from && isVisibleAgent(from)) {
      if (!this.agents.has(from)) {
        const character = this.characterLookup.get(from);
        this.agents.set(from, {
          id: from,
          name: character?.name || formatAgentName(from),
          status: "active",
          role: inferRole(from),
          character,
        });
      }
      const agent = this.agents.get(from)!;
      agent.status = "active";
      agent.lastActivityTime = event.timestamp;
      if (event.type === "activity") {
        const doing = event.content.match(/doing:\s*(.+)/);
        if (doing) agent.lastActivity = doing[1].trim();
      } else if (event.summary) {
        agent.lastActivity = event.summary;
      }
    }

    // Mark a named, known recipient active too.
    if (event.to && event.to !== BROADCAST && this.agents.has(event.to)) {
      const toAgent = this.agents.get(event.to)!;
      if (toAgent.status !== "terminated") toAgent.status = "active";
    }

    if (event.type === "session_command" && /\bend\b/i.test(event.content)) {
      this.status = "ending";
    }
    if (event.type === "session_end") this.status = "ended";

    if (event.parsed.sceneNumber) {
      this.currentScene = event.parsed.sceneSlug || event.parsed.sceneNumber;
    }

    this.onStateChange?.();
  }

  setCampaign(campaign: CampaignInfo): void {
    this.campaign = campaign;
    for (const c of campaign.characters) this.characterLookup.set(c.id, c);
    // Enrich agents already discovered from events.
    for (const [id, agent] of this.agents) {
      if (!agent.character && this.characterLookup.has(id)) {
        agent.character = this.characterLookup.get(id);
        agent.name = agent.character!.name;
      }
    }
    this.onStateChange?.();
  }

  getCampaign(): CampaignInfo | null {
    return this.campaign;
  }

  /** Events belonging to the latest bucket (the default view). */
  activeBucketEvents(): SpectatorEvent[] {
    const active = this.buckets.length ? this.buckets[this.buckets.length - 1].index : 0;
    return this.events.filter((e) => e.bucket === active);
  }

  snapshot(): StateSnapshot {
    const active = this.buckets.length ? this.buckets[this.buckets.length - 1].index : 0;
    return {
      events: this.events.filter((e) => e.bucket === active),
      agents: Object.fromEntries(this.agents),
      agentMeta: getAgentMetadata(),
      campaign: this.campaign,
      buckets: this.buckets,
      activeBucket: active,
      currentScene: this.currentScene,
      status: this.status,
    };
  }
}

function firstContentLine(raw: string): string | null {
  for (const line of raw.split("\n")) {
    const t = line.trim();
    if (!t) continue;
    if (/^\[[A-Z_]+\]/.test(t)) continue;
    if (/^\w[\w_]*\s*:/.test(t)) continue;
    return t;
  }
  return null;
}
