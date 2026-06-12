#!/usr/bin/env bun
/**
 * E2E session simulator — replays a realistic D&D session into a spectator v2
 * event log, exactly as the capture hook would write it, and exercises the
 * player-input file handshake.
 *
 * Run the server against the same log, open the browser, and you get a live
 * session without spending a single model token:
 *
 *   bun apps/spectator-v2/server.ts --port 3399 --log /tmp/spectator-e2e/events.jsonl
 *   bun apps/spectator-v2/test/e2e/simulate-session.ts \
 *     --log /tmp/spectator-e2e/events.jsonl \
 *     --playthrough /tmp/spectator-e2e/playthrough \
 *     [--delay 800] [--with-prompt]
 *
 * --with-prompt additionally invokes the real CLI ask-player (background) so a
 * pending prompt with choices appears in the UI; answer it in the browser and
 * the CLI process prints the web-mode result, proving the full round trip.
 */

import { appendFileSync, mkdirSync, rmSync } from "fs";
import { dirname, join, resolve } from "path";
import { spawn } from "child_process";

interface Args {
  log: string;
  playthrough: string;
  delay: number;
  withPrompt: boolean;
}

function parseArgs(argv: string[]): Args {
  const args: Args = {
    log: "/tmp/spectator-e2e/events.jsonl",
    playthrough: "/tmp/spectator-e2e/playthrough",
    delay: 400,
    withPrompt: false,
  };
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === "--log" && argv[i + 1]) args.log = argv[++i];
    if (argv[i] === "--playthrough" && argv[i + 1]) args.playthrough = resolve(argv[++i]);
    if (argv[i] === "--delay" && argv[i + 1]) args.delay = parseInt(argv[++i], 10);
    if (argv[i] === "--with-prompt") args.withPrompt = true;
  }
  return args;
}

const args = parseArgs(process.argv.slice(2));
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

let session = `e2e-${Date.now().toString(36)}`;

function emit(agentType: string | null, to: string, message: string, summary?: string): void {
  const envelope = {
    v: 1,
    id: `e2e-${Math.random().toString(36).slice(2, 10)}`,
    ts: new Date().toISOString(),
    sessionId: session,
    agentId: agentType ? `e2e-${agentType}` : null,
    agentType,
    cwd: process.cwd(),
    input: { to, summary, message },
    routing: { sender: agentType, senderColor: null, target: `@${to}`, targetColor: null },
  };
  mkdirSync(dirname(args.log), { recursive: true });
  appendFileSync(args.log, JSON.stringify(envelope) + "\n");
}

const PLAYERS = ["eamon-lightward", "korimeth", "silani-shen", "thaneshi"];

async function main(): Promise<void> {
  rmSync(args.log, { force: true });
  mkdirSync(join(args.playthrough, "spectator"), { recursive: true });

  console.log(`log:         ${args.log}`);
  console.log(`playthrough: ${args.playthrough}`);
  console.log(`session:     ${session}\n`);

  const d = args.delay;

  emit(
    null,
    "gm",
    `[SESSION_COMMAND]\ncommand: session_start\ncampaign: the-dimming\nplaythrough: ${args.playthrough}\n\nBegin the session. Human player: eamon-lightward.`,
    "session start"
  );
  await sleep(d);

  emit("gm", "*", `[COMMAND_ACK]\ncommand: session_start\n\nSession underway.`, "ack");
  await sleep(d);

  emit(
    "gm",
    "*",
    `[NARRATIVE]\nscene_number: 001\nscene_slug: the-layered-rest\n\nThe Layered Rest smells of woodsmoke and wet wool. Rain has driven half of Duskwell indoors, and the common room hums with low conversation that dies — just a little — as the door bangs open.\n\nA constable stands dripping in the frame, a sealed letter in her fist. She scans the room and her eyes settle, one by one, on each of you.\n\n"I'm told," she says, "that you four are the kind who don't ask too many questions when the pay is honest."\n\n## Party Activity\n- Korimeth nurses an ale, watching the door\n- Silani reads at the corner table\n- Thaneshi mends a strap by the fire`,
    "Scene 1: the constable arrives"
  );
  await sleep(d);

  emit(
    "gm",
    "eamon-lightward",
    `[GM_TO_PLAYER]\nrequest_type: FULL_CONTEXT\ncharacter: eamon-lightward\n\nThe constable's gaze lingers on you longest — your lantern tattoo marks you as a Lightward. She's waiting for someone to speak first.\n\n## Request\nWhat do you do? You can speak for the table, deflect, or stay silent.\n\n## Dice\nIf you try to read her intent: Insight (1d20+3), DC 12.`,
    "prompt: respond to the constable"
  );
  await sleep(d / 2);

  emit(
    "gm",
    "korimeth",
    `[GM_TO_PLAYER]\nrequest_type: QUICK_REACTION\ncharacter: korimeth\n\nThe constable's seal bears the mark of the Duskwell council — the same council that fined you last spring. A flicker of old resentment. How visibly do you react?`,
    "prompt: old resentment"
  );
  await sleep(d);

  emit(
    "korimeth",
    "gm",
    `[PLAYER_TO_GM]\ntype: REACTION\ncharacter: korimeth\n\nKorimeth sets the ale down a touch too hard. "Council ink," he mutters, loud enough for the table. He doesn't stand, but his jaw is tight. Internal roll says he keeps the worst of it to himself.`,
    "korimeth bristles"
  );
  await sleep(d);

  emit(
    "eamon-lightward",
    "gm",
    `[PLAYER_TO_GM]\ntype: ACTION\ncharacter: eamon-lightward\n\nEamon rises, palm open in the old Lightward greeting. "Honest pay buys honest ears, constable. Sit. Say what the council won't put in writing."\n\nInsight roll: 1d20+3 = [14]+3 = 17 vs DC 12 — success.`,
    "eamon takes the lead"
  );
  await sleep(d);

  emit(
    "silani-shen",
    "korimeth",
    `[PLAYER_TO_PLAYER]\ntype: WHISPER\ncharacter: silani-shen\nrecipient: korimeth\n\n"Whatever she offers," Silani murmurs behind her book, "the number is wrong. Councils pay double when they're scared. Let me talk before you sign anything."`,
    "silani whispers to korimeth"
  );
  await sleep(d);

  emit(
    "gm",
    "*",
    `[NARRATIVE]\nscene_number: 001\nscene_slug: the-layered-rest\n\nThe constable takes the offered chair. Up close she is younger than her voice, and the seal in her fist is trembling — not from cold. Eamon reads it plain: she is afraid of the letter she carries.\n\n"Three nights ago the lamplighters stopped lighting the Throat," she says. "Anyone who goes down to ask why doesn't come back up. The council will pay four hundred apiece to whoever finds out what's eating the dark."\n\n**Korimeth's Resentment**: held in check — barely.\n\n## Party Activity\n- Thaneshi has quietly moved within earshot\n- Silani marks her page and closes the book`,
    "Scene 1: the offer"
  );
  await sleep(d);

  emit(
    "thaneshi",
    "*",
    `[PLAYER_TO_PARTY]\ntype: GROUP_SPEECH\ncharacter: thaneshi\n\n"Four hundred says the council already sent someone official." Thaneshi doesn't look up from the strap she's mending. "Four hundred apiece says they didn't come back."`,
    "thaneshi to the table"
  );
  await sleep(d);

  emit(
    "narrator",
    "team-lead",
    `[ACTIVITY]\ndoing: writing scene 001 to scenes/001-the-layered-rest.md`,
    "narrator activity"
  );
  await sleep(d);

  if (args.withPrompt) {
    console.log("Launching real CLI ask-player (web mode round trip)...");
    const cli = spawn(
      "bun",
      [
        "apps/spectator-v2/cli.ts",
        "ask-player",
        "--dir", join(args.playthrough, "spectator"),
        "--character", "eamon-lightward",
        "--prompt",
          "The constable offers 400 gold apiece to investigate the Throat — the lamplighters have stopped lighting it and no one who goes down comes back. Korimeth distrusts the council; Silani wants to negotiate; Thaneshi suspects a cover-up.\n\nThe GM needs your decision: do you take the job?",
        "--choices", JSON.stringify([
          { title: "Take the job", description: "Accept on the spot, terms as offered" },
          { title: "Negotiate first", description: "Let Silani push the number before agreeing" },
          { title: "Ask about the missing", description: "Who went down already, and who didn't come back?" },
        ]),
        "--timeout", "300",
      ],
      { stdio: ["ignore", "pipe", "inherit"] }
    );
    cli.stdout.on("data", (chunk: Buffer) => console.log(`CLI result: ${chunk}`));
    await sleep(d);
  }

  console.log("\nSimulation streamed. Leave this running session open in the browser,");
  console.log("or re-run with --with-prompt to exercise the input round trip.");
}

main();
