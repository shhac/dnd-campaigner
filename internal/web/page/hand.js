// Where somebody plays a character, or nudges one that a model is playing. The
// table decides whether a move is allowed, and says why when it isn't.
import { $, el } from './dom.js'
import { settle, become } from './stage.js'
import { condition } from './panels.js'
import { post } from './post.js'
import { now, world, current, caughtUp, playing, calledOn, me, member, signed } from './reading.js'
import { icon, label } from './icons.js'

// Each way of doing something: what it's called, what to write, what else can be
// chosen, and what the table is sent. Those with a tab can be picked during a turn.
const ways = {
  say: {
    name: 'Say', sent: 'Said. Add something more, or you’re done.', tab: () => true, asks: p => `What ${p.name} says`,
    send: () => (draft.whisper ? 'Say it quietly' : 'Say it'),
    details: () => [...quietly(), ...(draft.whisper || !world().stage.earshot ? [] : [toggle('shout', 'shout', 'Shout it', draft.loud)]), label(el('button', { className: 'chip', 'data-does': 'sing', 'aria-pressed': draft.sung }), 'music', 'Sing it'), face()],
    args: text => ({ text, to: draft.to.length ? draft.to.map(id => world().people.get(id).name) : undefined, sung: draft.sung || undefined, shouted: (draft.loud && !draft.whisper) || undefined, mood: draft.mood || undefined }),
  },
  act: {
    name: 'Do', sent: 'Done. Add something more, or you’re done.', tab: () => true, asks: p => `What ${p.name} does, such as: ${p.name} sits down.`, send: () => 'Do it',
    details: () => [...spending(), ...healing(), unseen(), face()],
    args: text => ({ text, using: using(), healing: healed(), hidden: draft.hidden || undefined, mood: draft.mood || undefined }),
  },
  try: {
    name: 'Try', tab: () => true, asks: p => `What ${p.name} attempts, but not how it goes. Then your turn is over.`, send: () => 'Try it',
    details: ({ checks }) => [choose('skill', 'With', checks.map(c => [c.name, `${c.name} ${signed(c.bonus)}`])), ...spending(), ...healing(), unseen(), face()],
    args: text => ({ skill: draft.skill, doing: text, using: using(), healing: healed(), hidden: draft.hidden || undefined, mood: draft.mood || undefined }),
  },
  go: {
    name: 'Go', sent: 'You’re there. Do what you came to do, or you’re done.', tab: () => ways_out().length > 0, asks: p => `How ${p.name} goes, such as: ${p.name} runs across the yard.`, send: () => 'Go',
    details: () => [choose('place', 'To', ways_out().map(w => [w, w])), unseen(), face()],
    args: text => ({ place: draft.place, how: text, hidden: draft.hidden || undefined, mood: draft.mood || undefined }),
  },
  give: {
    name: 'Give', sent: 'It’s out of your hands. Add something more, or you’re done.', tab: () => true, asks: p => `What ${p.name} hands over or pays`, send: () => 'Give it',
    details: () => [...having(), choose('given', 'To', [...near().map(p => [p.name, p.name]), ['', 'Nobody']]), unseen()],
    args: text => ({ what: text, to: draft.given || undefined, hidden: draft.hidden || undefined }),
  },
  torn: {
    name: 'Torn', tab: () => true, send: () => 'Roll for it',
    details: ({ conflicts }) => [choose('over', 'Over', conflicts.map(c => [c, c]))],
    args: () => ({ over: draft.over }),
  },
  wear: {
    name: 'Wear', sent: 'Changed.', tab: () => !!now.game.self?.outfits, send: () => 'Change',
    details: ({ outfits }) => [choose('outfit', 'Into', outfits.filter(o => o.look !== wearing()).map(o => [o.look, o.for ? o.for.replace(/^./, c => c.toUpperCase()) : 'Your usual clothes']))],
    args: () => ({ outfit: draft.outfit }),
  },
  journal: {
    title: p => `The session is over, ${p.name}`, asks: p => `What ${p.name} wants to remember of today. Nobody else reads it.`,
    details: () => [lesson()],
    send: () => 'Write it', done: 'Leave it', args: text => ({ text, learnt: draft.learnt.trim() || undefined }),
  },
  offered: {
    title: p => `${p.name} reaches level ${now.live.offer.all.level}`, tool: 'grow', send: () => 'Become this', done: 'You pick',
    details: growing, args: () => ({ way: draft.grow }),
  },
  struck: {
    title: p => `Quick, ${p.name}!`, tool: 'react', asks: p => `How ${p.name} does it, if you want to say`, may: true, icon: 'done', send: () => 'Do it', done: 'Let it land', leave: 'close',
    details: threat, args: how => ({ with: draft.react, how: how || undefined }),
  },
  nudge: {
    title: p => (leaning(nudged) ? `Change ${p.name}’s nudge` : `Nudge ${p.name}`), asks: p => `What should ${p.name} lean towards? They’ll do it in their own way.`,
    send: () => (leaning(nudged) ? 'Change it' : 'Nudge'), icon: 'nudge',
  },
  question: {
    title: () => 'Ask the Game Master', asks: () => 'What do you want to know? The story waits, and nobody in it hears.',
    details: asked, send: () => 'Ask',
  },
}
// Where there's no mouse, Enter is easily touched by accident, and starts a line.
const keys = matchMedia('(pointer:fine)')
const moods = ['amused', 'angry', 'worried', 'sad', 'surprised', 'determined', 'hurt', 'injured']

// What has been written stays until it's sent, whatever happens on the page.
const fresh = () => ({ way: 'say', whisper: false, to: [], hidden: false, sung: false, loud: false, mood: '', skill: '', over: '', place: '', given: null, outfit: '', spend: false, using: {}, heal: '', whom: '', learnt: '', grow: '', react: '' })
let draft = fresh()
let nudged = '' // whoever is being nudged, if anybody is
let amending = false // whether they had yet to hear another when it was opened
let heard = false // and whether they've heard it since
let asking = false // whether they've stopped to ask about the game
let pondering = '' // a question that hasn't been answered yet
const answers = [] // what they've asked, and through whose eyes
const written = new Map() // words not sent yet, by what they're for
const purpose = () => (nudged ? 'nudge ' + nudged : asking ? 'question' : now.game.as)
let folded = false
let drawn = '' // what is on show, so that it's built only when that changes

const box = $('#hand')
const words = 'textarea:not(.short)' // what they're writing, and not a detail of it
const whose = () => member(nudged || now.game.as)
const way = () => (nudged ? 'nudge' : asking ? 'question' : ways[now.live.yours] ? now.live.yours : draft.way)

// hand shows whatever there is to do just now.
export function hand() {
  // It opens once they've read what they are answering, and then stays, so that
  // what comes of one move doesn't take away the next.
  const before = now.acting
  now.acting = playing() && !!now.live.yours && (before || caughtUp())
  if (now.acting && !before) {
    now.notice = '' // such as that their turn is coming
    Object.assign(draft, reply())
  }
  const open = !!nudged || asking || now.acting
  if (!nudged && !now.live.yours) folded = false
  const away = folded && !nudged && !asking
  box.classList.toggle('open', open && !away)
  $('#turn').hidden = !(open && away)
  offer()
  if (!open) return void (drawn = '')
  const colour = whose()?.colour || 'var(--paper)'
  box.style.setProperty('--c', colour)
  $('#turn').style.setProperty('--c', colour)
  if (amending && !leaning(nudged)) [amending, heard] = [false, true]
  const wanted = [now.live.threat?.text, asking, pondering, answers.length, nudged, nudged && leaning(nudged), now.live.yours, way(), folded, wearing(), how(), ...have().map(c => c.now), me()?.numbers?.money, ...(me()?.numbers?.things || []).map(t => t.name), ...ways_out(), ...world().stage.people].join(' ')
  if (wanted === drawn) return
  const first = !drawn
  drawn = wanted
  build()
  if (first && keys.matches) box.querySelector(words)?.focus()
}

// offer keeps the way in where it always is, and says what it's for when somebody
// has just said their name.
function offer() {
  const b = $('#raise'), { yours } = now.live
  b.hidden = !now.live.open || !current()
  if (b.hidden) return
  if (yours) now.asked = false
  b.classList.toggle('offer', playing() && !yours && !now.asked && calledOn())
  b.style.setProperty('--c', member(now.game.as)?.colour || 'var(--paper)')
  b.setAttribute('aria-pressed', playing() && !yours && now.asked)
}

// stand keeps everybody on top of whatever is at the foot of the page.
let floor = 0
function stand() {
  const height = box.offsetHeight
  if (height === floor) return
  floor = height
  if (floor) $('#stage').style.setProperty('--floor', floor + 'px')
  else $('#stage').style.removeProperty('--floor')
  settle()
}

function build() {
  const p = whose(), chosen = way(), { title, asks, send, icon: picture = 'send', done = 'I’m done', leave = 'done', tab, details } = ways[chosen]
  const typing = box.querySelector(words + ':focus'), at = typing && [typing.selectionStart, typing.selectionEnd]
  box.replaceChildren(
    el('header', {}, el('h2', {}, title ? title(p) : `Your turn, ${p.name}`), tab ? el('span', { className: 'am' }, how()) : '', nudged || asking ? button('drop', 'close', 'Close') : button('fold', 'fold', 'Put this away for now')),
    tab ? tabs(chosen) : '',
    asks ? el('textarea', { rows: chosen === 'journal' ? 4 : 2, placeholder: asks(p), maxLength: 2000, value: written.get(purpose()) ?? now.live.nudged?.[nudged] ?? '', enterKeyHint: keys.matches ? 'send' : 'enter', 'aria-label': asks(p) }) : '',
    el('div', { className: 'how ' + chosen }, ...(details?.(now.game.self || { checks: [], conflicts: [] }) || [])),
    el('p', { className: 'no', role: 'alert' }),
    el('div', { className: 'go' }, worded('send', picture, send()), asking && !nudged ? '' : nudged ? (leaning(nudged) ? worded('unsay', 'close', 'Take it back') : '') : worded('done', leave, done)))
  tell(aside(p))
  const text = typing && box.querySelector(words)
  if (!text) return
  text.focus()
  text.setSelectionRange(...at)
}

const button = (does, picture, says) => label(el('button', { 'data-does': does }), picture, says)
const worded = (does, picture, says) => el('button', { className: does, 'data-does': does }, icon(picture), says)
const toggle = (does, picture, says, on) => el('button', { className: 'chip', 'data-does': does, 'aria-pressed': on }, icon(picture), says)

function tabs(chosen) {
  const offered = Object.entries(ways).filter(([, w]) => w.tab?.())
  return el('div', { className: 'ways' }, ...offered.map(([id, { name }]) => el('button', { 'data-way': id, 'aria-pressed': id === chosen }, icon(id), name)))
}

const how = () => (me() ? [condition(me()), ...counts().filter(c => !c.of && c.now).map(c => `${c.name} ${c.now}`)].filter(Boolean).join(' · ') : '')
const counts = () => me()?.numbers?.counts || []
const have = () => counts().filter(c => c.use)
const wearing = () => me()?.look
const ways_out = () => world().stage.ways || []
// near is always in the same order, so that nobody is where somebody else was when
// they're reached for.
const near = () => world().stage.people.filter(id => id !== now.game.as).map(id => world().people.get(id)).filter(Boolean).sort((a, b) => a.name.localeCompare(b.name))

// quietly is whoever is near enough to say something to alone.
function quietly() {
  const others = near()
  draft.to = draft.to.filter(id => others.some(p => p.id === id))
  draft.whisper &&= others.length > 0
  if (!others.length) return []
  const chip = (data, on, name) => el('button', { className: 'chip', ...data, 'aria-pressed': on }, name)
  const one = others.length === 1 && others[0]
  return [chip({ 'data-to': '' }, !draft.whisper, 'Aloud'),
    one ? chip({ 'data-to': one.id }, draft.to.length > 0, `Quietly to ${one.name}`) : chip({ 'data-does': 'whisper', 'aria-expanded': draft.whisper }, draft.whisper, draft.whisper ? 'Quietly to' : 'Quietly…'),
    ...(draft.whisper && !one ? others.map(p => chip({ 'data-to': p.id }, draft.to.includes(p.id), p.name)) : [])]
}

// reply has a quiet word answered quietly, unless they choose otherwise. It would
// be easy to miss that it was one, and tell everybody.
function reply() {
  const last = now.lines.findLast(l => l.kind === 'speech' && l.from !== now.game.as)
  const quiet = last?.quiet && last.aimed?.includes(now.game.as) && near().some(p => p.id === last.from)
  return quiet ? { whisper: true, to: [last.from] } : { whisper: false, to: [] }
}

// spending is what this could use up. Each touch uses one more, until there are
// no more of it.
function spending() {
  if (!have().length) return []
  const chosen = Object.keys(draft.using).length > 0, open = draft.spend || chosen
  const chip = ({ name, now: left }) => {
    const n = draft.using[name] || 0
    return el('button', { className: 'chip', 'data-use': name, 'aria-pressed': n > 0, disabled: !left }, `${name}${n > 1 ? ` ×${n}` : ''} `, el('small', {}, `${left - n} left`))
  }
  return [el('button', { className: 'chip', 'data-does': 'spend', 'aria-expanded': open, 'aria-pressed': false }, icon('spend'), open ? 'Using' : 'Use up…'), ...(open ? have().map(chip) : [])]
}
const using = () => {
  const all = Object.entries(draft.using).map(([what, how_many]) => ({ what, how_many }))
  return all.length ? all : undefined
}

// healing is what they could mend somebody with. The table does the rest: it takes
// what that costs, rolls, and gives the hit points back.
function healing() {
  const cures = now.game.self?.cures || []
  if (!cures.length) return []
  const left = c => { const n = counts().find(o => o.name === c.uses); return n ? ` (${n.now} left)` : '' }
  const chosen = cures.find(c => c.name === draft.heal)
  return [choose('heal', 'Heal with', [['', 'Nothing'], ...cures.map(c => [c.name, c.name + left(c)])]),
    ...(chosen && !chosen.self ? [choose('whom', 'Who', [...near(), me()].map(p => [p.name, p.id === now.game.as ? 'Yourself' : p.name]))] : [])]
}
const healed = () => (draft.heal ? [{ with: draft.heal, who: now.game.self.cures.find(c => c.name === draft.heal).self ? me().name : draft.whom }] : undefined)

// having is what they've come by, to pick from, and their money.
function having() {
  const { things = [], money } = me()?.numbers || {}
  return [...things.map(({ name }) => el('button', { className: 'chip', 'data-offer': name }, name)), money ? el('small', { className: 'purse' }, `You have ${money}`) : '']
}

const unseen = () => toggle('hide', 'unseen', 'Unnoticed', draft.hidden)
const face = () => choose('mood', '', [['', 'Looking the same'], ...moods.map(m => [m, `Looking ${m}`])], 'How they look')

function choose(what, says, options, about = says) {
  const s = el('select', { name: what, 'aria-label': about }, ...options.map(([value, name]) => el('option', { value, selected: value === draft[what] }, name)))
  draft[what] = s.value
  return el('label', {}, says, s)
}

// lesson is short, and there needn't be one.
const lesson = () => el('textarea', { name: 'learnt', className: 'short', rows: 1, maxLength: 180, value: draft.learnt, placeholder: 'What it taught you, if anything', 'aria-label': 'What it taught you, if anything' })

// growing is what comes with a level whatever they choose, and then the choice.
function growing() {
  const { all, ways: open } = now.live.offer
  const way = w => el('button', { className: 'way', 'data-grow': w.name, 'aria-pressed': draft.grow === w.name }, el('b', {}, w.name), ...become(w, 2))
  return [...become(all, 3), el('h3', {}, 'And choose one:'), ...open.map(way)]
}

// threat is what's coming, and what could be done about it.
function threat() {
  const { text, options } = now.live.threat
  if (!options.some(o => o.name === draft.react)) draft.react = options[0].name
  const way = o => el('button', { className: 'way', 'data-react': o.name, 'aria-pressed': draft.react === o.name }, el('b', {}, o.name), el('span', {}, `It ${o.says}.`), o.cost ? el('small', {}, o.cost) : '')
  return [el('p', { className: 'coming' }, text), ...options.map(way)]
}

// asked is what they've asked while looking through these eyes, the latest last.
function asked() {
  const mine = answers.filter(a => a.as === now.game.as).slice(-3)
  const pair = (q, a) => [el('dt', {}, q), el('dd', {}, a)]
  if (!mine.length && !pondering) return []
  return [el('dl', {}, ...mine.flatMap(({ q, a }) => pair(q, a)), ...(pondering ? pair(pondering, 'Looking back over it…') : []))]
}

// enquire asks about the game as far as they've read, which can be some way
// behind it.
async function enquire(text) {
  if (pondering) return
  const as = now.game.as, q = text.value.trim()
  pondering = q
  written.delete('question')
  text.value = ''
  hand()
  const answer = await post('question', { text: q, n: current().n })
  pondering = ''
  if (answer.ok) answers.push({ as, q, a: answer.says })
  else written.set('question', q)
  if (!asking) return answer.ok && signal('The Game Master has answered you.')
  drawn = ''
  hand()
  if (!answer.ok) refused(answer.says)
  box.querySelector('dl')?.scrollTo(0, 1e6)
}
const signal = says => { now.notice = says; changed() }

async function send() {
  const doing = way(), who = nudged, sent = purpose(), text = box.querySelector(words)
  if (text && !text.value.trim() && !ways[doing].may) return text.focus()
  if (doing === 'question') return enquire(text)
  if (doing === 'offered' && !draft.grow) return tell('Pick one of them first.')
  if (doing === 'say' && draft.whisper && !draft.to.length) return tell('Pick who hears it, or say it aloud.')
  const answer = await (who ? post('seat', { who, do: 'nudge', text: text.value }) : post('move', { tool: ways[doing].tool || doing, with: ways[doing].args(text?.value.trim() || '') }))
  if (!answer.ok) return refused(answer.says)
  written.delete(sent)
  if (text) text.value = ''
  Object.assign(draft, { mood: '', hidden: false, sung: false, loud: false, spend: false, using: {}, heal: '', ...reply() })
  if (who) return drop(`${member(who).name} will lean that way when it fits. Until their turn comes, you can change it or take it back.`)
  build()
  tell(doing === 'torn' ? answer.says : ways[doing].sent || '')
  box.querySelector(words)?.focus()
}

// A nudge waits for a turn to be told in, and until then it can be changed or
// taken back. There's only ever one, so another takes its place.
export const leaning = id => now.live.nudged?.[id] !== undefined
function aside(p) {
  if (asking && !nudged) return ''
  if (heard) return `${p.name} has heard the last one. This would be another.`
  return leaning(nudged) && !now.live.nudged[nudged] ? 'Somebody else’s nudge is waiting. Yours would take its place.' : ''
}
export async function relent(who) {
  if (nudged === who) amending = false // it isn't that they've heard it
  const answer = await post('seat', { who, do: 'relent' })
  const says = answer.ok ? `${member(who).name} never heard it.` : answer.says
  written.delete('nudge ' + who)
  if (nudged === who) return drop(says)
  now.notice = says
  changed()
}

async function done() {
  const sent = purpose()
  const answer = await post('move', { tool: 'pass' })
  if (!answer.ok) return refused(answer.says)
  written.delete(sent)
  const text = box.querySelector(words)
  if (text) text.value = ''
  draft = fresh()
}

const tell = says => { box.querySelector('.no').textContent = says }
const refused = says => tell(says || 'That didn’t reach the table. Try again.')

export function drop(says = '') {
  if (!nudged && !asking) return
  nudged = ''
  asking = false
  amending = heard = false
  drawn = ''
  now.notice = says
  box.replaceChildren()
  changed()
}

// question opens the way to ask about the game, and the story waits meanwhile.
export function question() {
  nudged = ''
  asking = true
  drawn = ''
  box.replaceChildren()
  changed()
  box.querySelector(words).focus()
}
export const stopped = () => asking

export function nudge(id) {
  asking = false
  nudged = id
  amending = leaning(id)
  heard = false
  folded = false
  drawn = ''
  box.replaceChildren()
  hand()
  box.querySelector(words).focus()
}

function fold(away) { folded = away; hand() }

const does = {
  send, done,
  fold: () => fold(true),
  drop: () => drop(),
  unsay: () => relent(nudged),
  hide: () => { draft.hidden = !draft.hidden; build() },
  whisper: () => { draft.whisper = true; build() },
  spend: () => { draft.spend = !draft.spend; draft.using = {}; build() },
  shout: () => { draft.loud = !draft.loud; build() },
  sing: () => { draft.sung = !draft.sung; build() },
}

function use(name) {
  const n = (draft.using[name] || 0) + 1
  if (n > have().find(c => c.name === name).now) delete draft.using[name]
  else draft.using[name] = n
  build()
}

function pressed({ dataset: { does: what, way: chosen, to, use: one, offer, grow, react } }) {
  if (react) { draft.react = react; return build() }
  if (grow) { draft.grow = grow; return build() }
  if (chosen) { draft.way = chosen; return hand() }
  if (one) return use(one)
  if (offer) { const text = box.querySelector(words); text.value = offer; written.set(purpose(), offer); return text.focus() }
  if (to === undefined) return does[what]?.()
  draft.whisper = !!to
  // Only Aloud stops it being quiet, so nothing meant for one person is ever
  // said to everybody by unpicking them.
  const others = draft.to.filter(id => id !== to)
  draft.to = !to ? [] : draft.to.includes(to) && others.length ? others : [...others, to]
  build()
}

let changed = () => {}
// take sets this up, and is told what to do when there's news.
export function take(then) {
  changed = then
  label($('#raise'), 'raise', 'Put up your hand')
  $('#turn').replaceChildren(icon('raise'), 'Your turn')
  $('#turn').addEventListener('click', () => fold(false))
  box.addEventListener('click', e => { const b = e.target.closest('button'); if (b) pressed(b) })
  box.addEventListener('input', e => {
    if (e.target.name) draft[e.target.name] = e.target.value
    if (e.target.name === 'heal') build() // which asks whom
    if (e.target.matches(words)) written.set(purpose(), e.target.value)
  })
  box.addEventListener('keydown', e => {
    if (e.key === 'Enter' && keys.matches && !e.shiftKey && e.target.matches('textarea,input') && !e.isComposing) { e.preventDefault(); send() }
  })
  new ResizeObserver(stand).observe(box)
  // A phone's keyboard covers the page and doesn't shrink it.
  const lift = () => {
    const keys = Math.max(0, innerHeight - visualViewport.height - visualViewport.offsetTop)
    box.style.setProperty('--keys', keys + 'px')
    box.classList.toggle('typing', keys > 120)
  }
  visualViewport?.addEventListener('resize', lift)
  visualViewport?.addEventListener('scroll', lift)
}
