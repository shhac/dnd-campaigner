// The menu: a title, the campaigns, one campaign with its saved games, and how a
// new one should be played. The address says which is on show, so that a phone's
// back button works.
import { $, el } from './dom.js'
import { icon, label } from './icons.js'
import { dress, portrait } from './dress.js'
import { sound, mute, wake } from './sound.js'
import { score } from './music.js'
import { card, latest } from './saves.js'
import { choose } from './send.js'
import { form, chosen } from './form.js'

const house = { // for when no campaign has been chosen
  sky: '#0d1b1f', ground: '#ff7a2a', ink: '#070f12', paper: '#f4e6cf', hush: '#1c3a40', slant: 2, ragged: .3, movement: .4, dots: 0, heading: 'poster', reading: 'serif',
  music: { key: 'D', scale: 'dorian', pace: 52, beats: 4, pad: 'strings', lead: 'harp', air: 'embers' },
}

const silent = 'The game isn’t answering. It may have been stopped in the terminal.'

let all // everything there is to choose from
let busy = false

const shelf = id => all.shelves.find(s => s.id === id)
const title = (tag, says) => el(tag, { className: 'name' }, says)
const go = (hash, ...says) => el('a', { className: 'button', href: hash }, ...says)
const back = (hash, says) => label(el('a', { className: 'button back', href: hash }), 'back', says)

// art is a picture that fills the screen, in the shape that suits it.
function art(of) {
  const wide = el('source', { srcset: of('wide'), media: '(min-aspect-ratio:1/1)' })
  return el('picture', { className: 'art' }, wide, el('img', { src: of('tall'), alt: '' }))
}
const cover = s => (s.cover ? art(shape => `menu/picture/cover/${s.id}/${shape}`) : '')

// ---- the screens ----

function opening() {
  const last = latest(all.shelves)
  return ['opening', house, art(shape => `splash/${shape}.webp`),
    el('div', { className: 'foot' }, title('h1', 'Campaigner'),
      last ? el('button', { className: 'button main', 'data-resume': last.game.id }, icon('play'), el('span', {}, el('b', {}, 'Continue'), el('small', {}, [last.shelf.title, where(last.game)].filter(Boolean).join(' · ')))) : '',
      go('#campaigns', icon('story'), last ? 'Campaigns' : 'Choose a campaign'))]
}

const where = g => [g.place, g.hour].filter(Boolean).join(', ')

function campaigns() {
  const one = s => el('a', { className: 'cover', href: '#c/' + s.id },
    s.cover ? el('img', { src: `menu/picture/cover/${s.id}/tall`, alt: '' }) : '', title('h2', s.title), el('p', {}, s.pitch, going(s)))
  return ['campaigns', house, el('header', {}, back('#', 'Back to the title'), title('h1', 'Campaigns')), el('div', { className: 'row' }, ...all.shelves.map(one))]
}

function going(s) {
  const n = s.games?.filter(g => !g.away).length
  return n ? el('small', {}, n > 1 ? `${n} games going` : '1 game going') : ''
}

function campaign(id) {
  const s = shelf(id)
  if (!s) return campaigns()
  const kept = s.games?.filter(g => !g.away) || [], away = s.games?.filter(g => g.away) || []
  return ['campaign', s.style, cover(s), back('#campaigns', 'All campaigns'),
    el('div', { className: 'page' }, title('h1', s.title),
      ...(kept.length ? [el('h2', {}, 'Saved games'), ...kept.map(card)] : []),
      go(`#c/${id}/new`, icon('play'), 'Start new'),
      el('div', { className: 'about' }, ...s.text.split('\n\n').map(p => el('p', {}, p))),
      el('ul', { className: 'party' }, ...s.party.map((p, i) => el('li', { css: { '--c': p.colour } }, portrait(p.name, p.head, `menu/picture/face/${id}/${i}`), el('span', {}, el('b', {}, p.name), p.line || '')))),
      away.length ? el('details', {}, el('summary', {}, `Put away (${away.length})`), ...away.map(card)) : '')]
}

function settings(id, game) {
  const s = shelf(id), g = s?.games?.find(g => g.id === game)
  if (!s) return campaigns()
  return ['settings', s.style, cover(s), back('#c/' + id, 'Back'),
    el('div', { className: 'page' }, title('h1', s.title), el('h2', {}, g ? 'The next session' : 'A new game'),
      form(g?.settings || all.usual, all.models, g ? s.acts : 1),
      el('button', { className: 'button main', ...(g ? { 'data-resume': game } : { 'data-start': id }) }, icon('play'), g ? 'Continue' : 'Begin'))]
}

// ---- showing them ----

function route() {
  const [what, id, then, game] = decodeURIComponent(location.hash.slice(1)).split('/')
  if (what === 'campaigns') return campaigns()
  if (what === 'c' && then) return settings(id, game)
  return what === 'c' ? campaign(id) : opening()
}

function show() {
  if (!all) return
  const [name, style, ...parts] = route()
  dress(style)
  $('#menu').className = name
  $('#menu').replaceChildren(...parts.filter(Boolean))
  for (const c of document.querySelectorAll('.cover')) dress(shelf(c.hash.slice(3)).style, c)
  scrollTo(0, 0)
  document.title = name === 'opening' || name === 'campaigns' ? 'Campaigner' : shelf(location.hash.split('/')[1])?.title
  score(style.music)
  hear()
}

function hear() {
  label($('#hear'), sound.on ? 'loud' : 'silent', sound.on ? 'Sound off' : 'Sound on')
}

function say(says) { $('#says').textContent = says }

async function load() {
  const answer = await fetch('menu').catch(() => null)
  if (!answer) return say(silent)
  if (!answer.ok) return refused(await answer.text())
  all = await answer.json()
  all.shelves.sort((a, b) => played(b) - played(a) || a.title.localeCompare(b.title))
  show()
}
const played = s => Math.max(0, ...(s.games || []).map(g => Date.parse(g.played)))

// refused is for a guest, who can only wait for a game to be put on.
function refused(says) {
  dress(house)
  $('#menu').className = 'opening'
  $('#menu').replaceChildren(art(shape => `splash/${shape}.webp`), el('div', { className: 'foot' }, title('h1', 'Campaigner'), el('p', {}, says)))
}

// ---- doing things ----

async function ask(what, waiting) {
  if (busy) return
  busy = true
  document.body.classList.add('busy')
  say(waiting)
  const { ok, status, says } = await choose('', what)
  busy = false
  document.body.classList.remove('busy')
  if (status === 410) return location.reload()
  say(ok ? '' : says || silent)
  return ok
}

// The game takes this page's place, and leaving it comes back here: to its saved
// games, and not to how a new one should be played.
async function play(what) {
  const id = what.campaign || all.shelves.find(s => s.games?.some(g => g.id === what.game))?.id
  if (!(await ask(what, 'Setting the table…'))) return
  history.replaceState(null, '', '#c/' + id)
  location.reload()
}

const pressing = {
  start: id => play({ do: 'start', campaign: id, how: chosen() }),
  resume: id => play({ do: 'resume', game: id, how: chosen() }),
  session: (n, b) => play({ do: 'back', game: b.dataset.of, session: +n }),
  away: async id => { if (await ask({ do: 'away', game: id }, '')) load() },
  return: async id => { if (await ask({ do: 'return', game: id }, '')) load() },
}

document.addEventListener('click', e => {
  const b = e.target.closest('button')
  if (!b) return
  if (b.id === 'hear') { mute(sound.on); return hear() }
  const what = Object.keys(pressing).find(k => k in b.dataset)
  if (what) pressing[what](b.dataset[what], b)
})
addEventListener('hashchange', () => { say(''); show() })
for (const touch of ['pointerdown', 'keydown']) addEventListener(touch, wake, { capture: true })

// Somebody may put a game on from another device.
setInterval(async () => {
  if (busy || document.hidden) return
  const run = await fetch('run').then(r => (r.ok ? r.text() : ''), () => '')
  if (run && !busy) location.reload()
}, 3000)
wake()
load()
