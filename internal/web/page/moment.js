// Pictures of the biggest moments. Nobody waits for one: it's shown after its
// words if it's ready by then, offered once at the next pause if it isn't, and is
// in the story either way.
import { $, el } from './dom.js'
import { now, shown, current, colour } from './reading.js'
import { label } from './icons.js'

const pauses = ['beat', 'move', 'session', 'changed', 'rest', 'prologue']
const isPause = l => pauses.includes(l?.kind)

let loaded = new Map() // the pictures, by the lines they're of
let seen = new Set() // the lines whose pictures have been shown or offered
let offered = new Map() // which was offered at which pause
let open = '' // whether one is on show, and what for: 'told' with its words, or 'asked'

const file = l => `moment/${now.game.page}/${l.picture.id}`
const ready = l => !!l.picture && !!loaded.get(l.n)?.naturalWidth
const caption = l => { const says = l.picture.says.map(s => s.t).join(''); return l.kind === 'speech' ? `“${says}”` : says }

// fetchPictures gets them before they're wanted, so that one is there at once or
// not at all. One that comes while the reader is at a pause is offered there.
export function fetchPictures(redraw) {
  for (const l of now.lines) {
    if (!l.picture || loaded.has(l.n)) continue
    const im = new Image()
    im.onload = () => { if (loaded.get(l.n) === im && isPause(current()) && !offered.has(current().n) && offer(current())) redraw() }
    im.src = file(l)
    loaded.set(l.n, im)
  }
}

// begin starts over for a page that has just opened. What was read before it did
// isn't offered again, unless the page had only lost its place.
export function begin(again) {
  loaded = new Map()
  leave()
  if (again) return
  offered = new Map()
  seen = new Set(now.lines.slice(0, now.at).map(l => l.n))
}

// due is whether a line that has just been read has a picture to go with it.
export const due = l => ready(l) && !seen.has(l.n) && !now.live.yours

function offer(l) {
  if (!offered.has(l.n) && isPause(l)) {
    const late = now.lines.slice(0, shown()).findLast(e => ready(e) && !seen.has(e.n))
    if (late) { offered.set(l.n, late); seen.add(late.n) }
  }
  return offered.get(l.n)
}

const thumb = (l, ...says) => el('button', { className: 'plate-of', 'data-picture': l.n, 'aria-label': `See the picture: ${caption(l)}` }, el('img', { src: file(l), alt: '' }), ...says)

// late is a picture that wasn't ready for its own moment, to go with a pause.
export function late(l) {
  const of = offer(l)
  return of ? thumb(of, el('span', {}, el('b', {}, 'Now drawn'), el('span', {}, caption(of)))) : ''
}

// kept is the picture of a line that has been read, for the story.
export const kept = (l, i) => (ready(l) && (i < shown() || seen.has(l.n)) ? thumb(l) : '')

export function reveal(l, why) {
  open = why
  seen.add(l.n)
  const box = $('#moment')
  box.style.setProperty('--c', colour(l.from))
  box.replaceChildren(el('figure', {}, el('img', { src: file(l), alt: '' }), el('figcaption', {}, l.fromName ? el('b', {}, l.fromName) : '', el('span', {}, caption(l)))),
    label(el('button', { className: 'x' }), 'close', 'Close'))
  box.classList.add('open')
}
export const picture = n => { const l = now.lines.find(l => l.n === n); if (l?.picture) reveal(l, 'asked') }

export const onShow = () => open
export function leave() {
  const was = open
  open = ''
  $('#moment').classList.remove('open')
  return was
}
