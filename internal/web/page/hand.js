// Where somebody plays a character, or nudges one that a model is playing. The
// table decides whether a move is allowed, and says why when it isn't.
import { $, el } from './dom.js'
import { settle } from './stage.js'
import { now, world, caughtUp, playing } from './reading.js'
import { icon, label } from './icons.js'

const ways = {
  say: { name: 'Say', asks: p => `What ${p.name} says`, send: 'Say it' },
  act: { name: 'Do', asks: p => `What ${p.name} does, such as: ${p.name} sits down.`, send: 'Do it' },
  try: { name: 'Try', asks: p => `What ${p.name} attempts, but not how it goes. Then your turn is over.`, send: 'Try it' },
  torn: { name: 'Torn', asks: () => '', send: 'Roll for it' },
  wear: { name: 'Wear', asks: () => '', send: 'Change' },
  journal: { name: 'Journal', asks: p => `What ${p.name} wants to remember of today. Nobody else reads it.`, send: 'Write it' },
  nudge: { name: 'Nudge', asks: p => `What should ${p.name} lean towards? They’ll do it in their own way.`, send: 'Nudge' },
}
const moods = ['amused', 'angry', 'worried', 'sad', 'surprised', 'determined', 'hurt']

// What has been written stays until it's sent, whatever happens on the page.
const fresh = () => ({ way: 'say', to: [], hidden: false, sung: false, mood: '', skill: '', over: '', outfit: '' })
let draft = fresh()
let nudged = '' // whoever is being nudged, if anybody is
let folded = false
let drawn = '' // what is on show, so that it's built only when that changes
let post = async () => ({ ok: false, says: '' })

const box = $('#hand')
const person = id => now.live.eyes.find(p => p.id === id)
const whose = () => person(nudged || now.game.as)
const way = () => (nudged ? 'nudge' : now.live.yours === 'journal' ? 'journal' : draft.way)

// hand shows whatever there is to do just now.
export function hand() {
  // It opens once they've read what they are answering, and then stays, so that
  // what comes of one move doesn't take away the next.
  now.acting = playing() && !!now.live.yours && (now.acting || caughtUp())
  const open = !!nudged || now.acting
  if (!nudged && !now.live.yours) folded = false
  box.classList.toggle('open', open && !folded)
  $('#turn').hidden = !(open && folded)
  $('#raise').hidden = !playing()
  if (!open) return void (drawn = '')
  box.style.setProperty('--c', whose().colour)
  $('#turn').style.setProperty('--c', whose().colour)
  const wanted = [nudged, now.live.yours, way(), folded, wearing(), ...world().stage.people].join(' ')
  if (wanted === drawn) return
  const first = !drawn
  drawn = wanted
  build()
  if (first && matchMedia('(pointer:fine)').matches) box.querySelector('textarea')?.focus()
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
  const p = whose(), doing = way(), { asks, send } = ways[doing]
  const words = box.querySelector('textarea')?.value || ''
  const title = nudged ? `Nudge ${p.name}` : doing === 'journal' ? `The session is over, ${p.name}` : `Your turn, ${p.name}`
  const text = el('textarea', { rows: 2, placeholder: asks(p), maxLength: 2000, value: words, enterKeyHint: 'send' })
  text.setAttribute('aria-label', asks(p))
  box.replaceChildren(
    el('header', {}, el('h2', {}, title), nudged ? button('drop', 'close', 'Close') : button('fold', 'fold', 'Put this away for now')),
    nudged || doing === 'journal' ? '' : tabs(doing),
    ['torn', 'wear'].includes(doing) ? '' : text,
    el('div', { className: 'how' }, ...details(doing)),
    el('p', { className: 'no', role: 'alert' }),
    el('div', { className: 'go' }, worded('send', doing === 'nudge' ? 'nudge' : 'send', doing === 'say' && draft.to.length ? 'Say it quietly' : send), nudged ? '' : worded('done', 'done', doing === 'journal' ? 'Leave it' : 'I’m done')))
}

const button = (does, picture, says) => { const b = label(el('button', {}), picture, says); b.dataset.does = does; return b }
const worded = (does, picture, says) => { const b = el('button', { className: does }, icon(picture), says); b.dataset.does = does; return b }

function tabs(doing) {
  return el('div', { className: 'ways' }, ...['say', 'act', 'try', 'torn', ...(now.game.self?.outfits ? ['wear'] : [])].map(id => {
    const b = el('button', {}, icon(id), ways[id].name)
    b.dataset.way = id
    b.setAttribute('aria-pressed', id === doing)
    return b
  }))
}

const wearing = () => world().people.get(now.game.as)?.look

function details(doing) {
  const { checks, conflicts } = now.game.self || { checks: [], conflicts: [] }
  const signed = n => (n < 0 ? '−' + -n : '+' + n)
  if (doing === 'say') return [...quietly(), singing(), face()]
  if (doing === 'act') return [unseen(), face()]
  if (doing === 'try') return [choose('skill', 'With', checks.map(c => [c.name, `${c.name} ${signed(c.bonus)}`])), unseen(), face()]
  if (doing === 'torn') return [choose('over', 'Over', conflicts.map(c => [c, c]))]
  if (doing === 'wear') return [choose('outfit', 'Into', now.game.self.outfits.filter(o => o.look !== wearing()).map(o => [o.look, o.for ? o.for.replace(/^./, c => c.toUpperCase()) : 'Your usual clothes']))]
  return []
}

// quietly is whoever is near enough to say something to alone.
function quietly() {
  const near = world().stage.people.filter(id => id !== now.game.as).map(id => world().people.get(id)).filter(Boolean)
  draft.to = draft.to.filter(id => near.some(p => p.id === id))
  if (!near.length) return []
  const chip = (id, name, on) => {
    const b = el('button', { className: 'chip' }, name)
    b.dataset.to = id
    b.setAttribute('aria-pressed', on)
    return b
  }
  return [chip('', 'Aloud', !draft.to.length), ...near.map(p => chip(p.id, `Quietly to ${p.name}`, draft.to.includes(p.id)))]
}

function singing() {
  const b = el('button', { className: 'chip' }, icon('music'), 'Sing it')
  b.dataset.does = 'sing'
  b.setAttribute('aria-pressed', draft.sung)
  return b
}

function unseen() {
  const b = el('button', { className: 'chip' }, icon('unseen'), 'Unnoticed')
  b.dataset.does = 'hide'
  b.setAttribute('aria-pressed', draft.hidden)
  return b
}

const face = () => choose('mood', 'Looking', [['', 'the same as before'], ...moods.map(m => [m, m])])

function choose(what, says, options) {
  const s = el('select', { name: what }, ...options.map(([value, name]) => el('option', { value, selected: value === draft[what] }, name)))
  draft[what] = s.value
  return el('label', {}, says, s)
}

function move() {
  const text = box.querySelector('textarea')?.value.trim() || '', mood = draft.mood || undefined
  const names = draft.to.map(id => world().people.get(id).name)
  return {
    say: { text, to: names.length ? names : undefined, sung: draft.sung || undefined, mood },
    act: { text, hidden: draft.hidden || undefined, mood },
    try: { skill: draft.skill, doing: text, hidden: draft.hidden || undefined, mood },
    torn: { over: draft.over },
    wear: { outfit: draft.outfit },
    journal: { text },
  }[way()]
}

async function send() {
  const doing = way(), who = nudged, text = box.querySelector('textarea')
  if (text && !text.value.trim()) return text.focus()
  const answer = await (who ? post('seat', { who, do: 'nudge', text: text.value }) : post('move', { tool: doing, with: move() }))
  if (!answer.ok) return refused(answer.says)
  if (text) text.value = ''
  Object.assign(draft, { mood: '', hidden: false, sung: false, to: [] })
  if (who) return drop(`${person(who).name} will lean that way when their turn comes.`)
  build()
  if (doing === 'torn') refused(answer.says)
  box.querySelector('textarea')?.focus()
}

async function done() {
  const answer = await post('move', { tool: 'pass' })
  if (!answer.ok) return refused(answer.says)
  const text = box.querySelector('textarea')
  if (text) text.value = ''
  draft = fresh()
}

function refused(says) { box.querySelector('.no').textContent = says || 'That didn’t reach the table. Try again.' }

export function drop(says = '') {
  if (!nudged) return
  nudged = ''
  now.notice = says
  box.replaceChildren()
  changed()
}

export function nudge(id) {
  nudged = id
  folded = false
  drawn = ''
  box.replaceChildren()
  hand()
  box.querySelector('textarea').focus()
}

function fold(away) { folded = away; hand() }

function pressed(b) {
  const { does, way: chosen, to } = b.dataset
  if (chosen) { draft.way = chosen; return hand() }
  if (to !== undefined) {
    draft.to = to && !draft.to.includes(to) ? [...draft.to, to] : to ? draft.to.filter(id => id !== to) : []
    return build()
  }
  return { send, done, fold: () => fold(true), drop: () => drop(), hide: () => { draft.hidden = !draft.hidden; build() }, sing: () => { draft.sung = !draft.sung; build() } }[does]?.()
}

let changed = () => {}
// take is how this reaches the table, and what to do when there's news.
export function take(how, then) {
  post = how
  changed = then
  label($('#raise'), 'raise', 'Speak next')
  $('#turn').replaceChildren(icon('raise'), 'Your turn')
  $('#turn').addEventListener('click', () => fold(false))
  box.addEventListener('click', e => { const b = e.target.closest('button'); if (b) pressed(b) })
  box.addEventListener('change', e => { if (e.target.name) draft[e.target.name] = e.target.value })
  box.addEventListener('keydown', e => {
    if (e.key === 'Enter' && !e.shiftKey && e.target.matches('textarea') && !e.isComposing) { e.preventDefault(); send() }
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
