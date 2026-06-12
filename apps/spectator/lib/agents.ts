/**
 * Agent identity registry — single source of truth for system-agent metadata.
 * Ported from v1 (apps/spectator/lib/agents.ts), trimmed to what v2 uses.
 */

import { GM, NARRATOR, TEAM_LEAD, HUMAN } from "./events";

export const SYSTEM_AGENT_IDS = [GM, NARRATOR, TEAM_LEAD, HUMAN] as const;

export type AgentRole = "gm" | "narrator" | "lead" | "player";

export interface AgentIdentity {
  id: string;
  displayName: string;
  shortName: string;
  color: string;
  role: AgentRole;
  isSystem: boolean;
}

const SYSTEM_AGENTS: Record<string, AgentIdentity> = {
  [GM]: { id: GM, displayName: "Game Master", shortName: "GM", color: "gm", role: "gm", isSystem: true },
  [NARRATOR]: { id: NARRATOR, displayName: "Narrator", shortName: "Narrator", color: "narrator", role: "narrator", isSystem: true },
  [TEAM_LEAD]: { id: TEAM_LEAD, displayName: "Team Lead", shortName: "Lead", color: "lead", role: "lead", isSystem: true },
  [HUMAN]: { id: HUMAN, displayName: "Human Player", shortName: "Human", color: "human", role: "player", isSystem: true },
};

export function isSystemAgent(id: string): boolean {
  return id in SYSTEM_AGENTS;
}

/**
 * True if the agent should appear in the spectator event stream.
 * Hidden: team-lead (orchestration relay) and human (input relay, not a character).
 */
export function isVisibleAgent(id: string): boolean {
  return id !== TEAM_LEAD && id !== HUMAN;
}

export function inferRole(id: string): AgentRole {
  return SYSTEM_AGENTS[id]?.role ?? "player";
}

/**
 * Format an agent ID for display. System agents return their displayName;
 * kebab-case IDs get title-cased: "eamon-lightward" -> "Eamon Lightward".
 */
export function formatAgentName(id: string): string {
  const known = SYSTEM_AGENTS[id];
  if (known) return known.displayName;
  return id
    .split("-")
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(" ");
}

export function getAgentMetadata(): Record<string, AgentIdentity> {
  return { ...SYSTEM_AGENTS };
}
