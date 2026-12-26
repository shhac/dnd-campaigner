// The open book: the story so far, and everybody met in it.
import { $, el } from './dom.js'
import { now, world, colour, kind, shown, words, route, me, member, range, lastPart } from './reading.js'
import { become, changed, face } from './stage.js'
import { conditions, top } from './panels.js'
import { kept } from './moment.js'

let page = 'story', who = '' // whose entry is open

const tab = (name, says) => el('button', { 'data-page': name, 'aria-pressed': page === name }, says)

// book draws whichever page is open, if the book is.
export function book() {
  const box = $('#log')
  if (!box.classList.contains('open')) return
  const eyes = member(now.game.as)
  box.replaceChildren(top(page === 'story' ? 'Story so far' : 'People'), el('nav', {}, tab('story', 'Story'), tab('people', 'People')),
    ...(page === 'story' ? [eyes ? `Only what ${eyes.name} knows` : '', ...now.lines.slice(0, shown() + 1).flatMap((l, i) => [entry(l, i), kept(l, i)])] : everybody()))
  if (page === 'story') box.scrollTop = box.scrollHeight
}

export function openBook(at = 'story') {
  page = at
  $('#log').classList.add('open')
  book()
  $('#log').scrollTop = at === 'story' ? $('#log').scrollHeight : 0
}

// somebody opens the book at one person.
export function somebody(id) {
  who = id
  openBook('people')
  $('#log .who-is.open')?.scrollIntoView({ block: 'nearest' })
}

export function unfold(id) {
  const at = $('#log').scrollTop
  who = who === id ? '' : id
  book()
  $('#log').scrollTop = at
}

// reread shows where something was said, and leaves the reader where they were.
export function reread(n) {
  const i = now.lines.findIndex(l => l.n === n)
  openBook('story')
  const e = $(`#log [data-line="${i}"]`)
  e?.classList.add('found')
  e?.scrollIntoView({ block: 'center' })
}

function entry(l, i) {
  if (l.changes) return el('section', { className: 'entry closing', 'data-line': i }, el('h3', {}, el('b', {}, l.fromName)), ...changed(i === shown() && now.part < lastPart(l) ? l.changes.slice(0, now.part + 1) : l.changes))
  if (l.grown) return el('section', { className: 'entry closing', 'data-line': i }, el('h3', {}, el('b', {}, l.fromName), ` ${route(l)}`), ...become(l.grown, Infinity))
  const beat = l.kind === 'beat', { quoted, done } = kind(l)
  const cutShort = i === shown() && now.part < lastPart(l) // the rest hasn't been told yet
  const end = cutShort ? ' …' : !quoted ? '' : l.sung ? ' ♪' : '”'
  const text = l.roll ? [`${l.roll.what}: ${l.roll.dice.join(', ')}, total ${l.roll.total}${l.roll.need ? `, needing ${l.roll.need}` : ''}${l.roll.came ? `. ${l.roll.came}` : ''}`] : words(l, 0, cutShort ? range(l)[1] : undefined)
  return el('button', { className: 'entry' + (i === shown() ? ' now' : ''), 'data-line': i, css: { '--c': colour(l.from) } },
    el('h3', {}, el('b', {}, beat ? '' : l.fromName || ''), ` ${beat ? 'The scene ends' : route(l) || ''}${l.skill ? ' · ' : ''}`, l.skill ? el('span', { className: 'skill' }, l.skill) : ''),
    l.why ? el('span', {}, l.why) : '',
    el('span', { className: done ? 'did' : '' }, quoted ? (l.sung ? '♪ ' : '“') : '', ...text, end))
}

// ---- people ----

const waiting = p => (p.promises || []).filter(v => !v.how)
const sentence = s => s[0].toUpperCase() + s.slice(1).replace(/([^.!?…])$/, '$1.')

// Whoever has a promise waiting comes first, and then whoever was heard from last.
function everybody() {
  const heard = new Map(now.lines.slice(0, shown() + 1).map((l, i) => [l.from, i]))
  const last = p => heard.get(p.id) ?? -1
  const all = [...world().people.values()].filter(p => p.id !== now.game.as)
    .sort((a, b) => !!waiting(b).length - !!waiting(a).length || last(b) - last(a))
  if (!all.length) return [el('p', {}, now.game.as ? 'You haven’t met anyone yet.' : 'Nobody has been met yet.')]
  return all.map(person)
}

function person(p) {
  const open = who === p.id, n = waiting(p).length
  return el('section', { className: 'who-is' + (open ? ' open' : ''), css: { '--c': p.colour } },
    el('button', { 'data-person': p.id, 'aria-expanded': open }, face(p), el('span', {}, el('b', {}, p.name), p.known ? el('small', {}, sentence(p.known)) : '', n && !open ? el('small', { className: 'due' }, n > 1 ? `${n} promises waiting` : 'A promise waiting') : '')),
    ...(open ? known(p) : []))
}

function known(p) {
  const settled = (p.promises || []).filter(v => v.how), groups = Map.groupBy(waiting(p), between)
  const more = [
    p.here ? el('p', {}, sentence(p.here)) : '',
    p.seems ? el('p', {}, sentence(p.seems)) : '',
    p.clad ? el('p', {}, `Wearing ${p.clad}.`) : '',
    p.guise ? el('p', {}, `In disguise, as ${p.guise}.`) : '',
    ...conditions(p),
    ...notes(p),
    ...deeds(p),
    ...[...groups].flatMap(([says, all]) => [el('h3', {}, says), ...all.map(v => promise(v))]),
    ...asks(p),
    settled.length ? el('details', {}, el('summary', {}, `Settled promises (${settled.length})`), ...settled.map(v => promise(v, `${between(v)}. ${sentence(v.how)}`))) : '',
  ].filter(Boolean)
  return more.length ? more : p.known ? [] : [el('p', {}, 'You know nothing more about them.')]
}

const promise = (v, says) => el('button', { className: 'vow', 'data-reread': v.n }, says ? el('small', {}, says) : '', `“${v.words}”`)

const mine = name => !!now.game.as && name === me()?.name
function between({ from, to }) {
  const others = to.map(name => (mine(name) ? 'you' : name)).join(' and ')
  return mine(from) ? (to.length > 1 || !to.length ? `You promised ${others}` : 'You promised') : `${from} promised ${others}`
}

// notes are what the reader's character makes of them, or what everybody does.
function notes({ notes = [] }) {
  if (!notes.length) return []
  const one = n => [el('p', {}, n.by ? el('b', {}, n.by + ': ') : '', n.text),
    n.before ? el('details', {}, el('summary', {}, `Before that (${n.before.length})`), ...n.before.map(was => el('p', {}, was))) : '']
  return [el('h3', {}, now.game.as ? 'What you make of them' : 'What others make of them'), ...notes.flatMap(one)]
}

// deeds are how often things have happened, with the rarer ones folded away.
function deeds({ deeds: all = [] }) {
  if (!all.length) return []
  const line = d => el('p', {}, sentence(d)), rest = all.slice(6)
  return [el('h3', {}, 'So far'), ...all.slice(0, 6).map(line), rest.length ? el('details', {}, el('summary', {}, `And ${rest.length} more`), ...rest.map(line)) : '']
}

function asks({ wondering = [] }) {
  if (!wondering.length) return []
  return [el('h3', {}, 'Still wondering'), ...wondering.map(w => el('p', {}, w.by ? el('b', {}, w.by + ': ') : '', w.what))]
}
