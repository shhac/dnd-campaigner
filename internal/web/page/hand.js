// Where somebody plays a character, or nudges one that a model is playing. The
// table decides whether a move is allowed, and says why when it isn't.
import { $, el } from './dom.js'
import { settle } from './stage.js'
import { post } from './post.js'
import { now, world, current, caughtUp, playing, calledOn, me, member } from './reading.js'
import { icon, label } from './icons.js'
import { moves, draft, once, afresh, reply, how, have, wearing, ways_out } from './moves.js'

// Each thing that can be done here. The character's own moves are only for whoever
// plays them, and the last two for anybody.
const ways = {
  ...moves,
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

// What has been written stays until it's sent, whatever happens on the page.
let nudged = '' // whoever is being nudged, if anybody is
let amending = false // whether they had yet to hear another when it was opened
let heard = false // and whether they've heard it since
let asking = false // whether they've stopped to ask about the game
let pondering = '' // a question that hasn't been answered yet
const answers = [] // what they've asked, and through whose eyes
const written = new Map() // words not sent yet, by what they're for
const purpose = () => (nudged ? 'nudge ' + nudged : asking ? 'question' : now.game.as)
let folded = false
let telling = '' // what came of the last thing they tried, until they try another
let drawn = '' // what is on show, so that it's built only when that changes
// It opens over the bar at the foot of the page, so a press just then was meant for that.
const tooSoon = 600 // milliseconds
let opened = -tooSoon
let acted = false // whether they've done anything with this turn
let sure = false // and have been asked if they mean to let it go by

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
    telling = ''
    opened = performance.now()
    acted = sure = false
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
    asks ? el('textarea', { rows: 2, className: chosen, placeholder: asks(p), maxLength: 2000, value: written.get(purpose()) ?? now.live.nudged?.[nudged] ?? '', enterKeyHint: keys.matches ? 'send' : 'enter', 'aria-label': asks(p) }) : '',
    el('div', { className: 'how ' + chosen }, ...(details?.(now.game.self || { checks: [], conflicts: [] }) || [])),
    el('p', { className: 'no', role: 'alert' }),
    el('div', { className: 'last' }, worded('send', picture, send()), asking && !nudged ? '' : nudged ? (leaning(nudged) ? worded('unsay', 'close', 'Take it back') : '') : worded('done', leave, done)))
  tell(aside(p) || telling)
  const text = typing && box.querySelector(words)
  if (!text) return
  text.focus()
  text.setSelectionRange(...at)
}

const button = (does, picture, says) => label(el('button', { 'data-does': does }), picture, says)
const worded = (does, picture, says) => el('button', { className: does, 'data-does': does }, icon(picture), says)

function tabs(chosen) {
  const offered = Object.entries(ways).filter(([, w]) => w.tab?.()), open = draft.more || ways[chosen].more
  const row = some => el('div', { className: 'ways' }, ...some.map(([id, { name }]) => el('button', { 'data-way': id, 'aria-pressed': id === chosen }, icon(id), name)))
  const first = row(offered.filter(([, w]) => !w.more))
  first.append(el('button', { 'data-does': 'more', 'aria-expanded': open }, icon('fold'), 'More'))
  return el('div', { className: 'tabs' }, first, open ? row(offered.filter(([, w]) => w.more)) : '')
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
  const missing = ways[doing].missing?.()
  if (missing) return tell(missing)
  if (doing === 'say' && draft.whisper && !draft.to.length) return tell('Pick who hears it, or say it aloud.')
  if (ways[doing].waits) tell(ways[doing].waits)
  const answer = await (who ? post('seat', { who, do: 'nudge', text: text.value }) : post('move', { tool: ways[doing].tool || doing, with: ways[doing].args(text?.value.trim() || '') }))
  if (!answer.ok) return refused(answer.says)
  if (!who) acted = true
  written.delete(sent)
  if (text) text.value = ''
  const { sent: told = '' } = ways[doing], says = typeof told === 'function' ? told(answer.says) : told
  Object.assign(draft, once(), reply())
  if (who) return drop(`${member(who).name} will lean that way when it fits. Until their turn comes, you can change it or take it back.`)
  build()
  tell(doing === 'torn' ? answer.says : says)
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

// unsure is why somebody might not mean to be done, which they're asked only once.
function unsure() {
  if (sure || ways[now.live.yours]) return ''
  if (box.querySelector(words)?.value.trim()) return 'You haven’t sent what you’ve written. Press again to leave it.'
  return acted ? '' : 'You haven’t done anything yet. Press again to let your turn go by.'
}

async function done() {
  const sent = purpose(), why = unsure()
  if (why) {
    sure = true
    return tell(why)
  }
  const answer = await post('move', { tool: 'pass' })
  if (!answer.ok) return refused(answer.says)
  written.delete(sent)
  const text = box.querySelector(words)
  if (text) text.value = ''
  telling = ''
  afresh()
}

const tell = says => { box.querySelector('.no').textContent = telling = says }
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
  more: () => { const open = draft.more || ways[draft.way].more; draft.more = !open; if (open && ways[draft.way].more) draft.way = 'say'; build() },
  along: () => { draft.asking = !draft.asking; draft.along = []; build() },
  quietly: () => { draft.unmet = !draft.unmet; build() },
  offer: () => { draft.offer = !draft.offer; build() },
  welcome: () => { draft.welcome = !draft.welcome; build() },
  seek: () => { draft.seek = !draft.seek; build() },
  make: () => { draft.make = !draft.make; build() },
  vow: () => { draft.vow = !draft.vow; build() },
  itsme: () => { draft.itsme = !draft.itsme; build() },
  sing: () => { draft.sung = !draft.sung; build() },
}

function use(name) {
  const n = (draft.using[name] || 0) + 1
  if (n > have().find(c => c.name === name).now) delete draft.using[name]
  else draft.using[name] = n
  build()
}

function pressed({ dataset: { does: what, way: chosen, to, use: one, offer, along, grow, react } }) {
  if (along) { draft.along = draft.along.includes(along) ? draft.along.filter(id => id !== along) : [...draft.along, along]; return build() }
  if (react) { draft.react = react; return build() }
  if (grow) { draft.grow = grow; return build() }
  if (chosen) { draft.way = chosen; telling = ''; return hand() }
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
  box.addEventListener('click', e => { const b = e.target.closest('button'); if (b && performance.now() - opened >= tooSoon) pressed(b) })
  box.addEventListener('input', e => {
    if (e.target.name) draft[e.target.name] = e.target.value
    if (e.target.matches('input')) tell('')
    if (['heal', 'place', 'outfit'].includes(e.target.name)) build() // which asks whom, where or what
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
