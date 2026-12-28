// Where the reader is, and what the viewer knows by then.
import { el } from './dom.js'

export const now = {
  game: null, // what the server said when the page opened
  live: {}, // what is going on at the table
  lines: [],
  at: 0, // the line being read. One past the last means everything has been
  part: 0, // a long line is told a few sentences at a time
  speed: localStorage.speed || 'normal',
  lost: false,
  acting: false, // whether they have been shown that it's their turn
  notice: '', // something to say until the next line comes
  asked: false, // whether they've asked for the next one
}

// How each kind of line is told. Room is how many letters go in one part.
const kinds = {
  recap: { room: 300, boxed: true },
  aside: { room: 300, boxed: true },
  changed: { boxed: true },
  milestone: { room: 300, boxed: true },
  grew: { boxed: true, plate: true },
  narration: { room: 300, boxed: true },
  prompt: { room: 300, boxed: true },
  enter: { room: 300, boxed: true },
  ruling: { room: 300, boxed: true, label: 'ruling' },
  note: { room: 300, boxed: true, label: 'a private note' },
  action: { room: 230, done: true },
  attempt: { room: 230, done: true },
  inner: { room: 230, done: true },
  speech: { room: 175, quoted: true },
  journal: { room: 520, page: true, done: true, label: 'journal' },
  kept: { room: 230, done: true, label: 'a secret' },
  nudge: { room: 230, done: true, label: 'a nudge' },
  beat: { boxed: true, plate: true },
  move: { plate: true },
  dress: { plate: true },
  session: { plate: true },
  prologue: { plate: true },
  exit: { plate: true },
  hurt: { plate: true },
  dying: { plate: true },
  condition: { plate: true },
  rest: { plate: true },
  wish: { plate: true },
  ready: { room: 300, boxed: true, plate: true },
  hand: { plate: true },
  'held out': { plate: true },
  time: { plate: true },
  aim: { room: 300, boxed: true },
}
export const kind = l => kinds[l.kind] || {}
// A plate is a caption with nobody's words on it.
export const isPlate = l => !!kind(l).plate && !l.text?.length && !l.grown

export const shown = () => Math.min(now.at, now.lines.length - 1)
export const current = () => now.lines[shown()]
export const finished = () => now.at >= now.lines.length
// caughtUp is having all of the last line in front of you, read or not.
export const caughtUp = () => { const l = current(); return !!l && shown() === now.lines.length - 1 && now.part === lastPart(l) }
// playing is whether whoever is being looked through is played by a person.
export const playing = () => !!now.game?.as && !!now.live.played?.includes(now.game.as)

const deeds = ['speech', 'action', 'attempt']

// calledOn is whether somebody else is saying the name of whoever is being played.
export function calledOn() {
  const l = current(), { as } = now.game
  return l?.kind === 'speech' && l.from !== as && l.text.some(t => t.p === as)
}

// ---- what the viewer knows by the line being read ----

let known
export function forget() {
  known = { upTo: 0, people: new Map(), moods: new Map(), stage: { place: '', people: [] }, order: [], told: new Map(), fresh: new Set() }
}
forget()

export function world() {
  const last = shown()
  if (known.upTo > last + 1) forget()
  for (; known.upTo <= last; known.upTo++) {
    const l = now.lines[known.upTo]
    for (const p of l.met || []) known.people.set(p.id, drawn(p, known.upTo))
    if (l.stage) {
      if (l.stage.place !== known.stage.place) known.moods.clear()
      const here = l.stage.people
      known.stage = l.stage
      known.order = [...known.order.filter(id => here.includes(id)), ...here.filter(id => !known.order.includes(id))]
    }
    introduce(l)
    if (l.quiet && l.aimed?.length) known.order = beside(known.order, l.from, l.aimed[0])
    if (deeds.includes(l.kind)) known.moods.set(l.from, l.mood)
    if (l.kind === 'hurt') known.moods.set(l.from, l.good ? 'neutral' : 'injured')
    if (l.kind === 'beat') known.moods.clear()
  }
  return known
}

// introduce notes the first thing somebody says or does under a name, which is
// when to say who they are. After that it's there for whoever touches them.
function introduce({ n, from, kind }) {
  const p = known.people.get(from), who = p && about(p)
  if (!who || !deeds.includes(kind) || known.told.get(from) === p.name) return
  known.told.set(from, p.name)
  known.fresh.add(n)
}
export const about = p => [p.known, p.here].filter(Boolean).map(s => s[0].toUpperCase() + s.slice(1).replace(/\.$/, '') + '.').join(' ')
// introduced is who somebody is, while they need introducing.
export const introduced = l => (now.part === 0 && world().fresh.has(l.n) ? about(world().people.get(l.from)) : '')

// drawn is somebody with their picture, even if they weren't drawn until later:
// a reader is often behind, and it's ready by the time they get there.
function drawn(p, from) {
  if (p.head) return p
  const later = now.lines.slice(from + 1).flatMap(l => l.met || []).find(q => q.id === p.id && q.head)
  return later ? { ...p, head: later.head, look: later.look, moods: later.moods } : p
}

// Not everybody has been drawn both hurt and injured yet.
const instead = { hurt: 'sad', injured: 'hurt' }

// A mood lasts until somebody says or does something in another.
export function moodOf(p) {
  const mood = world().moods.get(p.id)
  return [mood, instead[mood]].find(m => p.moods?.includes(m)) || 'neutral'
}

// Nobody has a place of their own. People stand as they turned up, and somebody
// with a quiet word to say goes over to say it.
function beside(order, who, other) {
  const from = order.indexOf(who), to = order.indexOf(other)
  if (from < 0 || to < 0 || Math.abs(from - to) === 1) return order
  const rest = order.filter(id => id !== who)
  rest.splice(rest.indexOf(other) + (from > to ? 1 : 0), 0, who)
  return rest
}

// me is whoever the viewer looks through, once they're about.
export const me = () => world().people.get(now.game.as)
// member is one of the party this viewer could look through or play.
export const member = id => now.live.eyes.find(p => p.id === id)
export const colour = id => world().people.get(id)?.colour || member(id)?.colour || now.game.style.paper

// ---- words ----

export const signed = n => (n < 0 ? '−' + -n : '+' + n)

const plain = l => (l.text || []).map(s => s.t).join('')
const changes = l => pairs(l).flatMap(c => [...c.did, ...c.after]).map(s => s.t).join(' ')
const rises = l => { const { changes: all, gains } = l.grown ? risen(l) : { changes: [], gains: [] }; return [...all.map(c => `${c.what} ${c.to}`), ...gains.map(g => `${g.name} ${g.text}`)].join(' ') }
const sentences = new Intl.Segmenter('en', { granularity: 'sentence' })

// cut is where to break a sentence that is too long: after a comma if there is
// one late enough, or else after a word, or else anywhere.
function cut(text, from, size) {
  const comma = Math.max(text.lastIndexOf(', ', from + size), text.lastIndexOf('; ', from + size)) + 2
  if (comma > from + size / 2) return comma
  const space = text.lastIndexOf(' ', from + size) + 1
  return space > from ? space : from + size
}

// A new paragraph takes up as much of a bubble as a line of words.
const height = text => text.length + 30 * (text.match(/\n+/g) || []).length

function breaks(text, size, most) {
  const ends = [], stops = []
  let from = 0, to = 0
  for (const { segment, index } of sentences.segment(text)) {
    if (to > from && height(text.slice(from, index) + segment.trimEnd()) > size) { ends.push(to); from = to }
    to = index + segment.length
    stops.push(to)
    while (to - from > most) { from = cut(text, from, size); ends.push(from) }
  }
  return evened(text, ends, stops, size)
}

// evened has a few words left over at the end go with what comes before them, or
// share it out.
function evened(text, ends, stops, size) {
  if (!ends.length || text.length - ends.at(-1) >= size / 3) return [...ends, text.length]
  const before = ends.slice(0, -1), last = ends.at(-1), start = before.at(-1) || 0
  if (height(text.slice(start)) <= size * 1.2) return [...before, text.length]
  const longer = at => Math.max(height(text.slice(start, at)), height(text.slice(at)))
  const even = stops.filter(at => at > start && at < text.length).reduce((a, b) => (longer(b) < longer(a) ? b : a), last)
  return [...before, even, text.length]
}

// A small screen has less space above people's heads, and a bubble that is too
// tall hides the face of whoever is talking.
const small = matchMedia('(max-width:860px),(max-height:500px)')
const phone = matchMedia('(max-width:480px)')
export function parts(l) {
  if (l.changes) return small.matches ? l.changes.map(() => 0) : [0]
  if (l.grown) return small.matches && l.grown.gains?.length ? [0, 0] : [0]
  const { room = Infinity, boxed, page } = kind(l)
  if (!small.matches || room === Infinity) return breaks(plain(l), room, room * 1.7)
  const size = page ? 230 : !boxed ? 115 : phone.matches ? 195 : 220
  return breaks(plain(l), size, size * 1.25)
}
// pairs is which of the choices looked back on are being shown: a small screen has
// room for one at a time.
export const pairs = l => (small.matches ? (l.changes || []).slice(now.part, now.part + 1) : l.changes || [])
// risen is what of a level is being shown: on a small screen the numbers come
// first, and then what they can do now.
export function risen({ grown: { changes, gains = [] } }) {
  if (!small.matches || !gains.length) return { changes, gains }
  return now.part ? { changes: [], gains } : { changes, gains: [] }
}
// range is which letters of a line are being shown, without the gap between
// paragraphs when one part ends where the next begins.
export function range(l) {
  const ends = parts(l), from = ends[now.part - 1] || 0, to = ends[now.part], text = plain(l).slice(from, to)
  return [to - text.trimStart().length, from + text.trimEnd().length]
}
export const lastPart = l => parts(l).length - 1
// unread is how many more times they'll press on before they have seen it all.
export const unread = () => now.lines.slice(shown()).reduce((n, l) => n + parts(l).length, -1 - now.part)
export const answered = l => (now.part === 0 && l.answers) || null
export const wordsShown = l => (changes(l) + rises(l) + plain(l).slice(...range(l)) + ' ' + (introduced(l) || answered(l)?.text || '')).trim().split(/\s+/).length

// Every word of a song rises and falls, one after another.
const sway = text => text.split(/(\s+)/).filter(Boolean).map(w => (w.trim() ? el('span', { className: 'sway' }, w) : w))

// Each sort of name always looks the same: one of the party, somebody else, a
// place or a skill.
function named(s, t) {
  if (s.p) return el('span', { className: world().people.get(s.p)?.party ? 'nm' : 'nm other', css: { '--n': colour(s.p) } }, t)
  return s.is ? el('span', { className: { person: 'nm other', place: 'place', skill: 'skill' }[s.is] }, t) : t
}

export function words(l, from = 0, to = Infinity) {
  const out = []
  let i = 0
  for (const s of l.text || []) {
    const t = s.t.slice(Math.max(0, from - i), Math.max(0, to - i))
    i += s.t.length
    if (!t) continue
    if (l.sung && !s.p && !s.is && !s.d) { out.push(...sway(t)); continue }
    const inner = named(s, t)
    out.push(s.d ? el('em', { className: 'amid' }, inner) : s.w ? el('em', { className: 'written' }, inner) : inner)
  }
  return out
}

const you = how => (playing() && now.game.as !== current()?.from ? how.replace(me()?.name || '\0', 'you') : how)
// few names the first two of a list too long to go over somebody's head.
const few = how => {
  const all = how.split(', ')
  return !how.startsWith('to ') || all.length < 4 ? how : `${all.slice(0, 2).join(', ')} and ${all.length - 2} others`
}
export const route = (l, short) => kind(l).label || ((short ? few : how => how)(you(l.how || '')).replace(/^to /, '→ ') + (l.quiet ? ', quietly' : '') + (l.loud ? ', shouting' : '') + (l.sung ? ' ♪' : '')).replace(/^, /, '')

// Whoever is thinking is working on what comes next, so it's shown only to
// somebody who has caught up.
export const thinker = () => (caughtUp() && !now.live.yours ? now.live.thinking : '')
