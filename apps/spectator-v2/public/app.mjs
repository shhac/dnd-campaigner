/**
 * Spectator v2 frontend.
 *
 * One store, one update path: WebSocket messages are the only state mutations
 * (plus a 1s countdown tick while a prompt is pending). Every change schedules
 * a full re-render through preact — no imperative DOM patching, no polling.
 *
 * Autoscroll: an IntersectionObserver watches a sentinel element at the bottom
 * of the play-script. While the sentinel is visible we follow new events;
 * scrolled away, a jump-to-latest button appears. No pixel-threshold math.
 */

import { html, render } from "./vendor/preact-htm.mjs";

// === Store ===

const store = {
  connected: false,
  everConnected: false,
  state: null, // server snapshot: events, agents, agentMeta, campaign, status, buckets
  input: { isPaused: false, modes: {}, prompts: {} },
  filters: {
    narrative: true,
    story: true,
    moments: true,
    you: true,
    crosstalk: true,
    activity: false,
    idle: false,
    session: true,
  },
  activePromptChar: null,
  drafts: {},
  responded: {}, // optimistic: prompts answered locally, awaiting file cleanup
  interruptOpen: false,
  interruptDraft: "",
  follow: true,
  now: Date.now(),
};

let renderQueued = false;
function update(mutate) {
  if (mutate) mutate(store);
  if (renderQueued) return;
  renderQueued = true;
  requestAnimationFrame(() => {
    renderQueued = false;
    render(App(), document.getElementById("app"));
    afterRender();
  });
}

// === WebSocket (single transport) ===

let reconnectDelay = 500;

function connect() {
  const ws = new WebSocket(`ws://${location.host}`);

  ws.onopen = () => {
    reconnectDelay = 500;
    update((s) => {
      s.connected = true;
      s.everConnected = true;
    });
  };

  ws.onmessage = (msg) => {
    const data = JSON.parse(msg.data);
    update((s) => {
      if (data.type === "snapshot") {
        s.state = data.state;
        s.input = data.input;
        reconcilePrompts(s);
      } else if (data.type === "append") {
        if (s.state) s.state.events.push(...data.events);
      } else if (data.type === "state") {
        if (s.state) {
          const events = s.state.events;
          s.state = { ...data.state, events };
        } else {
          s.state = data.state;
        }
      } else if (data.type === "input") {
        s.input = data.input;
        reconcilePrompts(s);
      }
    });
  };

  ws.onclose = () => {
    update((s) => {
      s.connected = false;
    });
    setTimeout(connect, reconnectDelay);
    reconnectDelay = Math.min(reconnectDelay * 2, 8000);
  };

  ws.onerror = () => ws.close();
}

function reconcilePrompts(s) {
  const pending = Object.keys(s.input.prompts);
  // Prompt files removed → clear the optimistic responded flags.
  for (const char of Object.keys(s.responded)) {
    if (!pending.includes(char)) delete s.responded[char];
  }
  const visible = pending.filter((c) => !s.responded[c]);
  if (!s.activePromptChar || !visible.includes(s.activePromptChar)) {
    s.activePromptChar = visible[0] ?? null;
  }
  ensureCountdown(visible.length > 0);
}

// Countdown tick — only runs while a prompt is pending.
let countdownTimer = null;
function ensureCountdown(active) {
  if (active && !countdownTimer) {
    countdownTimer = setInterval(() => update((s) => (s.now = Date.now())), 1000);
  } else if (!active && countdownTimer) {
    clearInterval(countdownTimer);
    countdownTimer = null;
  }
}

// === HTTP actions (fire; state arrives back over WS) ===

const post = (path, body) =>
  fetch(path, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(body ?? {}),
  }).catch(() => {});

function sendResponse(character, message, skip = false) {
  post("/api/respond", skip ? { character, skip: true } : { character, message });
  update((s) => {
    s.responded[character] = true;
    delete s.drafts[character];
    const remaining = Object.keys(s.input.prompts).filter((c) => !s.responded[c]);
    s.activePromptChar = remaining[0] ?? null;
    ensureCountdown(remaining.length > 0);
  });
}

function toggleMode(character) {
  const mode = store.input.modes[character] === "human" ? "full_auto" : "human";
  post("/api/mode", { character, mode });
}

function togglePause() {
  fetch("/api/pause", { method: store.input.isPaused ? "DELETE" : "POST" }).catch(() => {});
}

function sendInterrupt() {
  const message = store.interruptDraft.trim();
  if (!message) return;
  post("/api/interrupt", { message });
  update((s) => {
    s.interruptOpen = false;
    s.interruptDraft = "";
  });
}

// === Identity & formatting (ported from v1) ===

const CHARACTER_PALETTE = [
  "#ffd54f", "#ce93d8", "#ffab40", "#f48fb1", "#64b5f6", "#81c784",
  "#ef9a9a", "#a5d6a7", "#fff176", "#b0bec5", "#ffcc80", "#e6ee9c",
  "#f8bbd0", "#b39ddb", "#90caf9", "#c5e1a5",
];

const SYSTEM_COLORS = {
  gm: "var(--color-gm)",
  narrator: "var(--color-narrator)",
  "team-lead": "var(--color-lead)",
  human: "var(--color-human)",
};

function stableHash(str) {
  let hash = 0x811c9dc5;
  for (let i = 0; i < str.length; i++) {
    hash ^= str.charCodeAt(i);
    hash = (hash * 0x01000193) | 0;
  }
  return Math.abs(hash);
}

function agentColor(id) {
  return SYSTEM_COLORS[id] ?? CHARACTER_PALETTE[stableHash(id) % CHARACTER_PALETTE.length];
}

function shortName(id) {
  if (id === "*") return "All";
  const first = id.split("-")[0];
  return first.charAt(0).toUpperCase() + first.slice(1);
}

function fullName(id) {
  const agent = store.state?.agents?.[id];
  if (agent?.character?.name) return agent.character.name;
  if (agent?.name) return agent.name;
  if (id === "*") return "All";
  return id.split("-").map((w) => w.charAt(0).toUpperCase() + w.slice(1)).join(" ");
}

function formatTime(ts) {
  try {
    return new Date(ts).toLocaleTimeString("en-US", {
      hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false,
    });
  } catch {
    return "";
  }
}

function escapeHtml(s) {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

/**
 * Render message prose to HTML: escape, then bold, dice-roll chips, dialogue
 * tinting, and ## headings. Returns a string for dangerouslySetInnerHTML —
 * input is escaped first, so event content can't inject markup.
 */
function prose(content, diceRolls = []) {
  let s = escapeHtml(content);
  for (const roll of diceRolls) {
    const esc = escapeHtml(roll);
    s = s.replace(esc, `<span class="dice-roll">${esc}</span>`);
  }
  s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
  s = s.replace(/^##\s+(.+)$/gm, '<div class="inline-heading">$1</div>');
  s = s.replace(/&quot;([^&]{2,240}?)&quot;/g, '<span class="dialogue">&quot;$1&quot;</span>');
  return s;
}

/** GM→player prompts: lift out ## Request and ## Dice; rest goes behind details. */
function gmPromptSections(content) {
  const sections = {};
  let current = null;
  let lines = [];
  for (const line of content.split("\n")) {
    const heading = line.match(/^##\s+(.+)/);
    if (heading) {
      if (current) sections[current] = lines.join("\n").trim();
      current = heading[1].trim();
      lines = [];
    } else {
      lines.push(line);
    }
  }
  if (current) sections[current] = lines.join("\n").trim();
  const preamble = content.split(/^##\s/m)[0].trim();
  return {
    preamble,
    request: sections["Request"] || sections["Question"] || null,
    dice: sections["Dice"] || null,
  };
}

function splitPartyActivity(content) {
  const idx = content.indexOf("## Party Activity");
  if (idx === -1) return { body: content, activity: null };
  return {
    body: content.slice(0, idx).trim(),
    activity: content.slice(idx + "## Party Activity".length).trim(),
  };
}

// === Filtering (ported from v1 shouldShow) ===

function shouldShow(event) {
  const f = store.filters;
  switch (event.type) {
    case "narrative":
      return f.narrative;
    case "gm_to_player":
    case "narrator_note": {
      const rt = event.parsed?.requestType;
      if (rt === "REFLECTION" || rt === "INTERACTION" || rt === "OPTIONAL_REACTION") return f.moments;
      return f.story;
    }
    case "player_to_gm":
      return event.parsed?.actionType === "REACTION" ? f.moments : f.story;
    case "ask_player":
    case "human_response":
      return f.you;
    case "player_to_player":
    case "player_to_party":
      return f.crosstalk;
    case "activity":
      return f.activity;
    case "idle":
      return f.idle && !!event.summary;
    case "session_command":
    case "session_end":
    case "command_ack":
    case "system":
      // v2 never hides unknown traffic completely — it lives behind 'session'.
      return f.session;
    default:
      return f.session;
  }
}

const FILTER_DEFS = [
  { key: "narrative", label: "Narrative", dot: "#b388ff" },
  { key: "story", label: "Story", dot: "#64b5f6" },
  { key: "moments", label: "Moments", dot: "#ffd54f" },
  { key: "you", label: "You", dot: "#4fc3f7" },
  { key: "crosstalk", label: "Crosstalk", dot: "#ffab40" },
  { key: "activity", label: "Activity", dot: "#8888a0" },
  { key: "idle", label: "Idle", dot: "#555566" },
  { key: "session", label: "Session", dot: "#c4a04a" },
];

// === Components ===

function Header() {
  const s = store.state;
  const visible = s ? s.events.filter(shouldShow).length : 0;
  return html`
    <header>
      <div class="header-left">
        <span class="header-icon">◆</span>
        <h1>${s?.campaign?.name ?? "Spectator"}</h1>
      </div>
      <div class="header-center">
        ${FILTER_DEFS.map(
          (f) => html`
            <button
              key=${f.key}
              class="filter-btn ${store.filters[f.key] ? "active" : ""}"
              onClick=${() => update((st) => (st.filters[f.key] = !st.filters[f.key]))}
            >
              <span class="filter-dot" style="background:${f.dot}"></span> ${f.label}
            </button>
          `
        )}
      </div>
      <div class="header-right">
        <span class="conn-dot ${store.connected ? "on" : "off"}" title=${store.connected ? "Connected" : "Disconnected"}></span>
        <span class="status-badge ${s?.status ?? "starting"}">${s?.status ?? "starting"}</span>
        <span class="event-count">${visible} events</span>
      </div>
    </header>
  `;
}

function Banners() {
  const banners = [];
  if (!store.connected && store.everConnected) {
    banners.push(html`<div class="banner warn" key="conn">Connection lost — reconnecting…</div>`);
  }
  const hasPrompts = Object.keys(store.input.prompts).length > 0;
  const noEvents = !store.state || store.state.events.length === 0;
  if (hasPrompts && noEvents) {
    banners.push(html`
      <div class="banner error" key="degraded">
        Session active but no events captured — check the SendMessage hook setup
        (.claude/settings.json) and .spectator/hook-errors.log
      </div>
    `);
  }
  if (store.input.isPaused) {
    banners.push(html`<div class="banner info" key="paused">Session paused — agents wait at the next input point</div>`);
  }
  return banners;
}

function AgentCards() {
  const s = store.state;
  if (!s) return null;
  const order = { gm: 0, narrator: 1, lead: 99 };
  const agents = Object.values(s.agents)
    .filter((a) => a.role !== "lead")
    .sort((a, b) => (order[a.role] ?? 3) - (order[b.role] ?? 3) || a.id.localeCompare(b.id));

  return html`
    <aside id="party-panel">
      <h2>Party</h2>
      ${agents.map((agent) => {
        const color = agentColor(agent.id);
        const char = agent.character;
        const mode = store.input.modes[agent.id];
        const hasPrompt = !!store.input.prompts[agent.id] && !store.responded[agent.id];
        return html`
          <div class="agent-card" key=${agent.id} style="border-left: 3px solid ${color}">
            <div class="agent-name" style="color: ${color}">${fullName(agent.id)}</div>
            ${char &&
            html`
              <div class="agent-info">${char.race} ${char.class_} ${char.level}</div>
              <div class="hp-bar-container">
                <div class="hp-bar" style="width: ${(char.hp.current / char.hp.max) * 100}%"></div>
              </div>
              <div class="agent-info">${char.hp.current}/${char.hp.max} HP · AC ${char.ac}</div>
            `}
            ${!char && agent.role === "gm" && html`<div class="agent-info">Game Master</div>`}
            ${!char && agent.role === "narrator" && html`<div class="agent-info">Narrator</div>`}
            <div class="agent-status">
              <span class="status-dot ${agent.status}"></span>
              <span>${agent.status}</span>
            </div>
            ${agent.lastActivity && html`<div class="agent-activity" title=${agent.lastActivity}>${agent.lastActivity}</div>`}
            ${mode &&
            html`
              <button class="mode-toggle ${mode === "human" ? "human" : "auto"}" onClick=${() => toggleMode(agent.id)}>
                ${mode === "human" ? "Human" : "Auto"}${hasPrompt ? html` <span class="prompt-dot">●</span>` : ""}
              </button>
            `}
          </div>
        `;
      })}
    </aside>
  `;
}

function EventBlock(event) {
  const time = formatTime(event.timestamp);
  const fromColor = agentColor(event.from);

  const header = html`
    <div class="event-header">
      <span class="event-from" style="color:${fromColor}">${shortName(event.from)}</span>
      ${event.to !== "*" &&
      html`<span class="event-arrow">→</span>
        <span class="event-to" style="color:${agentColor(event.to)}">${shortName(event.to)}</span>`}
      ${event.parsed?.tag && html`<span class="event-tag">${event.parsed.tag}</span>`}
      <span class="event-meta">${time}</span>
    </div>
  `;

  let body;
  if (event.type === "narrative") {
    const { body: text, activity } = splitPartyActivity(event.content);
    body = html`
      <div class="event-content">
        ${text.split(/\n\s*\n/).map(
          (p, i) => html`<p key=${i} dangerouslySetInnerHTML=${{ __html: prose(p, event.parsed?.diceRolls) }}></p>`
        )}
      </div>
      ${activity && html`<div class="party-activity" dangerouslySetInnerHTML=${{ __html: prose(activity) }}></div>`}
    `;
  } else if (event.type === "gm_to_player") {
    const { preamble, request, dice } = gmPromptSections(event.content);
    body = html`
      ${preamble && html`<div class="event-content" dangerouslySetInnerHTML=${{ __html: prose(preamble, event.parsed?.diceRolls) }}></div>`}
      ${request && html`<div class="gm-prompt-request"><div class="inline-heading">Request</div><div dangerouslySetInnerHTML=${{ __html: prose(request) }}></div></div>`}
      ${dice && html`<div class="gm-prompt-dice"><div class="inline-heading">Dice</div><div dangerouslySetInnerHTML=${{ __html: prose(dice, event.parsed?.diceRolls) }}></div></div>`}
      ${(request || dice) &&
      html`<details class="gm-prompt-full"><summary class="expand-btn">full prompt</summary>
        <div class="expandable-content" dangerouslySetInnerHTML=${{ __html: prose(event.content) }}></div>
      </details>`}
    `;
  } else if (event.type === "session_command") {
    body = html`<div class="session-marker">— ${event.content.split("\n")[0] || "session command"} —</div>`;
  } else {
    body = html`<div class="event-content" dangerouslySetInnerHTML=${{ __html: prose(event.content, event.parsed?.diceRolls) }}></div>`;
  }

  const tintable = ["player_to_gm", "player_to_player", "player_to_party"].includes(event.type);
  return html`
    <div
      class="event ${event.type}"
      data-seq=${event.seq}
      key=${event.seq}
      style=${tintable ? `background:${tint(event.from)}` : ""}
    >
      ${event.type !== "session_command" && header} ${body}
    </div>
  `;
}

function tint(id) {
  const color = agentColor(id);
  if (color.startsWith("var(")) return "rgba(255,255,255,0.02)";
  const r = parseInt(color.slice(1, 3), 16);
  const g = parseInt(color.slice(3, 5), 16);
  const b = parseInt(color.slice(5, 7), 16);
  return `rgba(${r},${g},${b},0.05)`;
}

function PlayScript() {
  const events = store.state?.events ?? [];
  return html`
    <section id="play-script">
      <div id="events-container">
        ${events.filter(shouldShow).map((e) => EventBlock(e))}
        <div id="sentinel"></div>
      </div>
      ${!store.follow &&
      html`<button class="scroll-fab" onClick=${jumpToLatest} title="Jump to latest">⬇</button>`}
    </section>
  `;
}

function FlowPanel() {
  const events = store.state?.events ?? [];
  const entries = events.slice(-200);
  return html`
    <aside id="flow-panel">
      <h2>Message Flow</h2>
      <div>
        ${entries.map(
          (e) => html`
            <div class="flow-entry" key=${e.seq} onClick=${() => revealEvent(e.seq)}>
              <span class="flow-from" style="color:${agentColor(e.from)}">${shortName(e.from)}</span>
              <span class="flow-arrow">→</span>
              <span class="flow-to" style="color:${agentColor(e.to)}">${shortName(e.to)}</span>
              <span class="flow-type">${e.type.replace(/_/g, " ")}</span>
            </div>
          `
        )}
      </div>
    </aside>
  `;
}

function revealEvent(seq) {
  const el = document.querySelector(`[data-seq="${seq}"]`);
  if (!el) return;
  el.scrollIntoView({ behavior: "smooth", block: "center" });
  el.classList.remove("flash");
  void el.offsetWidth; // restart the animation
  el.classList.add("flash");
}

function PromptBar() {
  const pending = Object.keys(store.input.prompts).filter((c) => !store.responded[c]);
  const char = store.activePromptChar;
  const prompt = char ? store.input.prompts[char] : null;

  return html`
    <footer id="player-bar">
      ${prompt && PromptContainer(prompt, pending)}
      ${store.interruptOpen &&
      html`
        <div id="interrupt-container">
          <div id="interrupt-input-row">
            <input
              type="text"
              id="interrupt-input"
              placeholder="What do you want to say to the GM?"
              value=${store.interruptDraft}
              onInput=${(e) => (store.interruptDraft = e.target.value)}
              onKeyDown=${(e) => e.key === "Enter" && sendInterrupt()}
              autocomplete="off"
            />
            <button class="player-btn primary" onClick=${sendInterrupt}>Send</button>
            <button class="player-btn" onClick=${() => update((s) => (s.interruptOpen = false))}>Cancel</button>
          </div>
        </div>
      `}
      <div id="player-controls">
        <button class="player-btn" onClick=${() => update((s) => (s.interruptOpen = !s.interruptOpen))}>Interrupt</button>
        <button class="player-btn ${store.input.isPaused ? "active" : ""}" onClick=${togglePause}>
          ${store.input.isPaused ? "Resume" : "Pause"}
        </button>
      </div>
    </footer>
  `;
}

function PromptContainer(prompt, pending) {
  const char = prompt.character;
  const draft = store.drafts[char] ?? "";

  // The UI deadline runs 15s ahead of the CLI's so a response sent at the
  // buzzer still lands before the agent gives up.
  const uiDeadline = prompt.deadline ? prompt.deadline - 15000 : null;
  const remaining = uiDeadline ? Math.max(0, Math.floor((uiDeadline - store.now) / 1000)) : null;
  const countdownClass = remaining === null ? "" : remaining <= 10 ? "critical" : remaining <= 30 ? "warning" : "";

  return html`
    <div id="prompt-container">
      <div id="prompt-header">
        <span id="prompt-label">
          ${pending.length > 1
            ? pending.map(
                (c) => html`
                  <span
                    class="prompt-tab ${c === char ? "active" : ""}"
                    style="color:${agentColor(c)}"
                    onClick=${() => update((s) => (s.activePromptChar = c))}
                    key=${c}
                  >
                    ${fullName(c)}
                  </span>
                `
              )
            : html`${fullName(char)}`}
          <span class="prompt-label-role">your move</span>
        </span>
        ${remaining !== null && html`<span id="prompt-countdown" class=${countdownClass}>${remaining}s</span>`}
      </div>
      <div id="prompt-text">${prompt.prompt}</div>
      ${prompt.choices?.length &&
      html`
        <div id="prompt-choices">
          ${prompt.choices.map(
            (c) => html`
              <button
                class="prompt-choice ${draft === c.title ? "selected" : ""}"
                onClick=${() => update((s) => (s.drafts[char] = c.title))}
                title=${c.description ?? ""}
                key=${c.title}
              >
                <span>${c.title}</span>
                ${c.description && html`<span class="prompt-choice-desc">${c.description}</span>`}
              </button>
            `
          )}
        </div>
      `}
      <div id="prompt-input-row">
        <textarea
          id="prompt-input"
          placeholder="Type your response (choices populate, you can edit before sending)…"
          rows="1"
          value=${draft}
          onInput=${(e) => update((s) => (s.drafts[char] = e.target.value))}
          onKeyDown=${(e) => {
            if (e.key === "Enter" && !e.shiftKey && draft.trim()) {
              e.preventDefault();
              sendResponse(char, draft.trim());
            }
          }}
        ></textarea>
        <button class="player-btn primary" disabled=${!draft.trim()} onClick=${() => sendResponse(char, draft.trim())}>
          Send
        </button>
        <button class="player-btn" onClick=${() => sendResponse(char, "", true)}>Skip</button>
      </div>
    </div>
  `;
}

function App() {
  return html`
    ${Header()} ${Banners()}
    <main>${AgentCards()} ${PlayScript()} ${FlowPanel()}</main>
    ${PromptBar()}
  `;
}

// === Autoscroll (sentinel + IntersectionObserver) ===

let observer = null;
let lastEventCount = -1;

function afterRender() {
  const sentinel = document.getElementById("sentinel");
  if (!sentinel) return;

  if (!observer) {
    observer = new IntersectionObserver(
      (entries) => {
        const visible = entries[0]?.isIntersecting ?? false;
        if (visible !== store.follow) update((s) => (s.follow = visible));
      },
      { root: document.getElementById("play-script"), threshold: 0 }
    );
    observer.observe(sentinel);
  }

  const count = store.state?.events.length ?? 0;
  if (count !== lastEventCount) {
    if (store.follow) sentinel.scrollIntoView({ block: "end" });
    lastEventCount = count;
  }
}

function jumpToLatest() {
  document.getElementById("sentinel")?.scrollIntoView({ behavior: "smooth", block: "end" });
}

// === Boot ===

connect();
update();
