// Everything around the stage: the party's cards, the state of play, and the
// two panels that slide in.
import { $, el } from './dom.js'
import { about, now, world, colour, kind, shown, finished, words, route, thinker, playing, me, member, signed, range, lastPart } from './reading.js'
import { dots, face } from './stage.js'
import { icon, label } from './icons.js'
import { waiting } from './sound.js'
import { leaning } from './hand.js'
import { prose } from './prose.js'

const short = s => s?.replace(/ \(.*/, '')
const top = title => el('header', {}, el('h2', {}, title), label(el('button', { className: 'x' }), 'close', 'Close'))

const spot = () => {
  const { place } = world().stage
  return place ? place[0].toUpperCase() + place.slice(1) : now.game.title
}

export function where() {
  const { hour, here, aims } = world().stage, { as } = now.game
  $('#spot').replaceChildren(spot(), ...(hour ? [' ', el('small', {}, hour)] : []))
  $('#spot').disabled = !hour && !here && !aims
  $('#spot').title = hour || here || aims ? 'What’s going on, and where' : ''
  const eyes = member(as), back = $('#eyes')
  back.hidden = !eyes
  if (!eyes) return
  back.style.setProperty('--c', eyes.colour)
  delete back.dataset.eyes
  delete back.dataset.id
  if (playing()) {
    back.replaceChildren(icon('raise'), `Playing ${eyes.name}`)
    back.dataset.id = eyes.id
    back.title = 'What you can do'
    return
  }
  back.replaceChildren(icon('eye'), `${eyes.name}’s eyes`, icon('close'))
  back.dataset.eyes = ''
  back.title = 'Watch everyone again'
}

// Somebody elsewhere goes last, and nothing is said about how they are doing,
// because the viewer can't tell.
export function party(l) {
  const { people, order } = world(), box = $('#party')
  const here = order.map(id => people.get(id)).filter(p => p?.party)
  const away = now.live.eyes.map(p => people.get(p.id)).filter(p => p && !order.includes(p.id))
  box.classList.toggle('many', here.length + away.length > 5)
  box.replaceChildren(...here.map(p => present(p, l)), ...away.map(p => card(p, 'away', '???')))
}

function present(p, l) {
  const n = p.numbers, state = p.id === l.from ? 'live' : l.deaf?.includes(p.id) ? 'unseen' : ''
  const low = n && n.hitPoints.left < n.hitPoints.of, unwell = low || ails(p).length > 0
  const facts = unwell ? condition(p) : n ? [`HP ${points(n)}`, `AC ${short(n.armour)}`, short(n.class)].filter(Boolean).join('  ') : ''
  const e = card(p, `${state}${unwell ? ' unwell' : ''}${p.down || p.dead ? ' fallen' : ''}`, facts)
  if (n) e.style.setProperty('--hp', `${(100 * n.hitPoints.left) / n.hitPoints.of}%`)
  return e
}
const points = n => `${n.hitPoints.left}/${n.hitPoints.of}`

const ails = p => [...(p.dead ? [{ name: 'dead' }] : p.down ? [{ name: 'out cold' }] : []), ...(p.conditions || [])]
// condition is how somebody is in a few words, with their hit points if this
// viewer may have them.
export const condition = p => [p.numbers && !p.down && !p.dead ? `HP ${points(p.numbers)}` : '', ...ails(p).map(c => c.name)].filter(Boolean).join(' · ')

function card(p, state, facts) {
  return el('button', { className: 'card ' + state, 'data-id': p.id, css: { '--c': p.colour, '--letters': [...p.name].length } }, state === 'away' ? '' : face(p),
    el('span', { className: 'is' }, el('b', {}, p.name), facts ? el('small', {}, facts) : ''), dots())
}

function message() {
  const { live, lines, lost, speed } = now, who = thinker()
  if (lost) return 'The game isn’t answering. It may have been stopped in the terminal.'
  if (live.paused) return live.over ? '' : 'Paused. The table waits for you.'
  if (live.over && shown() === lines.length - 1) return 'That’s all of it, for now.'
  if (live.choosing) return ''
  if (playing() && me()?.dead) return 'You have died. You can still watch, or play somebody else.'
  if (playing() && me()?.down) return 'You’re out cold. The table rolls to see whether you hold on.'
  if (!lines.length) return 'The table is being set'
  const left = lines.length - 1 - shown()
  if (live.yours && !now.acting) return `Your turn is next, ${left > 0 ? `after ${left} more to read` : 'once you’ve read this'}.`
  if (now.notice) return now.notice
  if (who === 'gm' && lines.at(-1).kind === 'attempt') return 'The Game Master is deciding how that goes'
  if (who) return `${who === 'gm' ? 'The Game Master' : world().people.get(who)?.name || 'Someone'} is thinking`
  if (live.held && speed === 'wait' && !finished()) return 'Go on when you’re ready.'
  if (waiting()) return `${matchMedia('(pointer:coarse)').matches ? 'Tap' : 'Click'} anywhere to hear the sound.`
  return ''
}

export function status() {
  $('#status').textContent = message()
  $('#status').classList.toggle('stop', !!now.live.paused || now.lost)
  label($('#play'), now.live.paused ? 'play' : 'pause', now.live.paused ? 'Play' : 'Pause')
}

export function story() {
  const box = $('#log')
  if (!box.classList.contains('open')) return
  const eyes = member(now.game.as)
  box.replaceChildren(top('Story so far'), eyes ? `Only what ${eyes.name} knows` : '', ...now.lines.slice(0, shown() + 1).map(entry))
  box.scrollTop = box.scrollHeight
}

function entry(l, i) {
  const beat = l.kind === 'beat', { quoted, done } = kind(l)
  const cutShort = i === shown() && now.part < lastPart(l) // the rest hasn't been told yet
  const end = cutShort ? ' …' : !quoted ? '' : l.sung ? ' ♪' : '”'
  const text = l.roll ? [`${l.roll.what}: ${l.roll.dice.join(', ')}, total ${l.roll.total}${l.roll.need ? `, needing ${l.roll.need}` : ''}`] : words(l, 0, cutShort ? range(l)[1] : undefined)
  return el('button', { className: 'entry' + (i === shown() ? ' now' : ''), 'data-line': i, css: { '--c': colour(l.from) } },
    el('h3', {}, el('b', {}, beat ? '' : l.fromName || ''), ` ${beat ? 'The scene ends' : route(l) || ''}${l.skill ? ' · ' : ''}`, l.skill ? el('span', { className: 'skill' }, l.skill) : ''),
    el('span', { className: done ? 'did' : '' }, quoted ? (l.sung ? '♪ ' : '“') : '', ...text, end))
}

// choices is what can be done with one of the party, beside whatever was touched.
export function choices(id, touched) {
  const box = $('#choices'), p = member(id), again = box.classList.contains('open') && box.dataset.of === id
  box.classList.toggle('open', !!p && !again)
  if (!p) return sheet(id)
  if (again) return
  const choice = (name, says, data) => el('button', data, icon(name), says)
  box.dataset.of = id
  box.style.setProperty('--c', p.colour)
  const { open, played } = now.live, theirs = played?.includes(id), through = now.game.as === id
  box.replaceChildren(el('h3', {}, p.name), choice('sheet', theirs && through ? 'Your character' : 'Character sheet', { 'data-sheet': id }),
    through ? choice('everyone', 'Watch everyone', { 'data-eyes': '' }) : choice('eye', theirs ? 'Go back to playing them' : 'See through their eyes', { 'data-eyes': id }),
    open && !theirs ? choice('nudge', 'Nudge them', { 'data-nudge': id }) : '',
    open && !theirs && leaning(id) ? choice('close', 'Take back the nudge', { 'data-relent': id }) : '',
    open && !theirs ? choice('raise', `Play as ${p.name}`, { 'data-sit': id }) : '',
    open && theirs ? choice('out', 'Hand them back', { 'data-rise': id }) : '')
  const at = touched.getBoundingClientRect(), above = Math.max(8, Math.min(at.top, innerHeight * .8) - box.offsetHeight - 8)
  box.style.setProperty('left', Math.max(8, Math.min(at.left, innerWidth - box.offsetWidth - 8)) + 'px')
  box.style.setProperty('top', above + 'px')
  box.querySelector('button').focus()
}

export function sheet(id) {
  const p = world().people.get(id) || member(id), box = $('#sheet'), own = id === now.game.as && now.game.self
  if (!p) return
  box.style.setProperty('--c', p.colour)
  const looks = p.looks ? [el('h3', {}, 'What people see'), el('p', {}, p.looks)] : []
  const line = about(p) || member(id)?.line, who = line && !own ? [el('h3', {}, 'Who they are'), el('p', {}, line)] : []
  const page = ({ title, text }, i) => el('details', { open: !i }, el('summary', {}, title), ...prose(text))
  // Whoever plays them needs to know who they are before what they're good at.
  const pages = own ? own.pages.map(page) : []
  box.replaceChildren(top(p.name), ...who, ...conditions(p), ...pages.slice(0, 1), ...numbers(p.numbers), ...looks, ...pages.slice(1))
  box.classList.add('open')
  box.scrollTop = 0
}

// ahead is what they're trying to do, what the place is like, the time, and what
// this viewer knows to be coming.
export function ahead() {
  const { here, known, hour, coming = [], aims = [] } = world().stage, box = $('#sheet')
  if (!hour && !here && !aims.length) return
  box.style.removeProperty('--c')
  const one = ({ what, by, late }) => el('li', {}, el('b', {}, what), late ? `It was to be by ${by}` : `By ${by}`)
  const time = hour ? [el('h3', {}, hour), coming.length ? el('ul', { className: 'how' }, ...coming.map(one)) : el('p', {}, 'Nothing’s coming that you know of.')] : []
  const what = aims.length ? [el('h3', {}, now.game.as ? 'What you’re trying to do' : 'What they’re trying to do'), ...aims.map(a => el('p', {}, a.who ? el('b', {}, a.who + ': ') : '', a.what))] : []
  const began = (now.game.began || []).map(({ title, text }) => el('details', {}, el('summary', {}, title), ...prose(text)))
  box.replaceChildren(top(spot()), ...what, ...(here ? [el('h3', {}, 'What it’s like here'), el('p', {}, here)] : []), ...(known ? [el('h3', {}, 'Only you know'), el('p', {}, known)] : []), ...time, ...began)
  box.classList.add('open')
  box.scrollTop = 0
}

function conditions(p) {
  const one = ({ name, notes, lasts }) => el('li', {}, el('b', {}, name), [lasts, notes].filter(Boolean).join('. '))
  const how = ails(p)
  return how.length ? [el('h3', {}, 'How they are'), el('ul', { className: 'how' }, ...how.map(one))] : []
}

// belongings is money, and whatever has changed since their sheet was written.
function belongings({ money, things = [], gone = [] }) {
  if (!money && !things.length && !gone.length) return []
  const one = ({ name, notes }) => el('li', {}, el('b', {}, name), notes || '')
  return [el('h3', {}, 'Belongings'), el('ul', { className: 'how' }, ...[money && { name: money }, ...things, ...gone.map(name => ({ name, notes: 'Gone' }))].filter(Boolean).map(one))]
}

function numbers(n) {
  if (!n) return []
  const fact = (v, name) => (v ? el('span', {}, el('b', {}, v), name) : '')
  const skills = Object.entries(n.skills || {}).sort((a, b) => b[1] - a[1])
  return [
    el('div', { className: 'big' }, fact(n.class, 'class'), fact(n.level, 'level'), fact(points(n), 'hit points'), fact(n.armour, 'armour class')),
    el('dl', {}, ...['STR', 'DEX', 'CON', 'INT', 'WIS', 'CHA'].map(a => el('div', {}, el('dt', {}, a), el('dd', {}, signed(n.abilities[a] ?? 0))))),
    n.counts?.length ? el('h3', {}, 'What’s left') : '',
    el('ul', {}, ...(n.counts || []).map(c => el('li', {}, el('span', {}, c.name), el('b', {}, c.of ? `${c.now} of ${c.of}` : c.now)))),
    ...belongings(n),
    skills.length ? el('h3', {}, 'Good at') : '',
    el('ul', {}, ...skills.map(([k, v]) => el('li', {}, el('span', {}, k), el('b', {}, signed(v))))),
  ]
}
