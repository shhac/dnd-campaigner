/**
 * Campaign file reader — extracts character data and campaign metadata from the
 * local campaign directory. Ported from v1 (now apps/spectator-v1/lib/campaign.ts); the
 * server enriches agent cards (HP/AC/class) from this when a `campaign:` marker
 * is detected in the event stream.
 */

import { readFileSync, readdirSync, existsSync } from "fs";
import { join, basename } from "path";

export interface CharacterInfo {
  id: string;
  name: string;
  race: string;
  class_: string;
  level: number;
  hp: { current: number; max: number };
  ac: number;
  role: "player" | "gm" | "narrator";
}

export interface CampaignInfo {
  name: string;
  title: string;
  characters: CharacterInfo[];
}

/**
 * Read a `| Field | value |` table row. Real sheets bold the field name
 * (`| **Race** |`) and pack annotations into values (`14 (Shield active) / 12`,
 * `11/11`), so the field name tolerates `**` and the raw value is returned for
 * the caller to interpret.
 */
function tableField(content: string, field: string): string | null {
  const pattern = new RegExp(
    `\\|\\s*\\*{0,2}${field}\\*{0,2}\\s*\\|\\s*([^|]+)\\|`,
    "i"
  );
  const match = content.match(pattern);
  return match ? match[1].replace(/\*\*/g, "").trim() : null;
}

function parseCharacterSheet(filepath: string): Partial<CharacterInfo> {
  try {
    const content = readFileSync(filepath, "utf-8");
    const info: Partial<CharacterInfo> = {};

    const nameMatch = content.match(/^#\s+(.+)/m);
    if (nameMatch) info.name = nameMatch[1].trim();

    const race = tableField(content, "Race");
    if (race) info.race = race;

    const cls = tableField(content, "Class");
    if (cls) info.class_ = cls;

    const level = tableField(content, "Level");
    if (level && /^\d+/.test(level)) info.level = parseInt(level, 10);

    // "11/11" (current/max), or a single number.
    const hp = tableField(content, "Hit Points");
    const hpMatch = hp?.match(/(\d+)(?:\s*\/\s*(\d+))?/);
    if (hpMatch) {
      const current = parseInt(hpMatch[1], 10);
      const max = hpMatch[2] ? parseInt(hpMatch[2], 10) : current;
      info.hp = { current, max };
    }

    // "14 (Energy Shield active) / 12 (offline)" — first number is the headline AC.
    const ac = tableField(content, "Armor Class");
    const acMatch = ac?.match(/\d+/);
    if (acMatch) info.ac = parseInt(acMatch[0], 10);

    return info;
  } catch {
    return {};
  }
}

export function readCampaign(repoRoot: string, campaignName: string): CampaignInfo {
  const campaignDir = join(repoRoot, "campaigns", campaignName);
  const characters: CharacterInfo[] = [];

  const partyDir = join(campaignDir, "party");
  if (existsSync(partyDir)) {
    const files = readdirSync(partyDir).filter(
      (f) =>
        f.endsWith(".md") &&
        !f.endsWith("-brief.md") &&
        !f.endsWith("-journal.md") &&
        !f.endsWith("-relationships.md")
    );
    for (const file of files) {
      const id = basename(file, ".md");
      const info = parseCharacterSheet(join(partyDir, file));
      characters.push({
        id,
        name: info.name || id,
        race: info.race || "Unknown",
        class_: info.class_ || "Unknown",
        level: info.level || 1,
        hp: info.hp || { current: 10, max: 10 },
        ac: info.ac || 10,
        role: "player",
      });
    }
  }

  let title = campaignName;
  const overviewPath = join(campaignDir, "overview.md");
  if (existsSync(overviewPath)) {
    try {
      const overview = readFileSync(overviewPath, "utf-8");
      const titleMatch = overview.match(/^#\s+(.+)/m);
      if (titleMatch) title = titleMatch[1].trim();
    } catch {
      // Use default
    }
  }

  return { name: campaignName, title, characters };
}
