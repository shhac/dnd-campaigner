// The page draws what the server sends for one viewer and reports how far they
// have read. It decides nothing about who may know what.
import { $, el } from './dom.js'
import { now, forget, current, shown, finished, lastPart, isPlate, wordsShown } from './reading.js'
import { backdrop, drawPeople, drawThinking, say, thread, dice } from './stage.js'
import { where, party, status, story, sheet } from './panels.js'
import { controls, menu, toggle, faster } from './options.js'
import { sound, play, mute, turn, wake } from './sound.js'

const typefaces = {
  poster: '"Avenir Next Condensed","DIN Condensed","Arial Narrow",sans-serif',
  plain: '"Avenir Next","Segoe UI",system-ui,sans-serif',
  serif: '"Iowan Old Style",Charter,Georgia,serif',
  typewriter: '"American Typewriter","Courier Prime",Courier,monospace',
}
const perMinute = { slow: 150, normal: 215, fast: 320, free: 215 }

let source, timer
let told = 0 // the last line the server has been told is read

function render() {
  const l = current()
  if (l) { where(); backdrop(); drawPeople(l); say(l); thread(l); dice(l); party(l); story() }
  carryOn()
}

// carryOn sets the reading clock going, without drawing the line again: that
// would replay its movement, and look as if something had happened.
function carryOn() {
  clearTimeout(timer)
  drawThinking()
  status()
  light(!now.live.paused && !now.lost && !document.hidden && !(now.live.over && finished()))
  if (now.live.paused || now.speed === 'wait' || now.lost || finished() || document.hidden) return
  timer = setTimeout(onward, dwell(current()))
}

function dwell(l) {
  if (l.roll) return 3800
  if (isPlate(l)) return 2200
  return 1100 + (wordsShown(l) / perMinute[now.speed]) * 60000
}

// light keeps a phone from locking itself while the story reads itself out, or
// while the next turn is prepared. A paused one may sleep.
let lamp
function light(on) {
  if (!navigator.wakeLock || on === !!lamp) return
  if (!on) { lamp.then(l => l?.release()); lamp = null; return }
  const lit = lamp = navigator.wakeLock.request('screen').catch(() => null)
  const out = () => { if (lamp === lit) lamp = null }
  lit.then(l => l ? l.addEventListener('release', out) : out())
}

// ---- moving through it ----

function post(what, body) {
  fetch(what, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ page: now.game.page, ...body }) }).catch(() => {})
}

function onward() {
  if (finished()) return
  const l = current()
  if (now.part < lastPart(l)) { now.part++; return render() }
  if (l.n > told) post('read', { n: (told = l.n) })
  now.at++
  if (finished()) return carryOn() // the last line stays until there is another
  now.part = 0
  render()
  play(current())
}

function backward() {
  const i = shown()
  if (now.part > 0) { now.at = i; now.part-- }
  else if (i > 0) { now.at = i - 1; now.part = lastPart(now.lines[i - 1]) }
  render()
}

function pause(on) {
  now.live.paused = on
  post('pace', { paused: on })
  carryOn()
}

function pace(speed) {
  now.speed = localStorage.speed = speed
  controls()
  runFree()
  carryOn()
}
function runFree() {
  const free = now.speed === 'free'
  if (now.live.free !== free) post('pace', { free })
}

// open looks through someone's eyes, or everyone's. Private is left out the
// first time, when the owner's own choice decides.
function open(as, secrets) {
  const before = source, query = new URLSearchParams()
  if (as) query.set('as', as)
  if (secrets !== undefined) query.set('private', secrets)
  if (current()) { query.set('was', now.game.page); query.set('line', current().n) }
  const opened = (source = new EventSource('events?' + query))
  let again = false // the browser has lost this view and found it again
  opened.addEventListener('hello', e => {
    before?.close()
    const game = JSON.parse(e.data)
    if (now.game && now.game.run !== game.run) return location.reload() // another game is on at this address
    now.game = game; now.live = game.live; now.lines = game.lines; now.lost = false
    if (!again) now.at = game.at
    now.at = Math.min(now.at, now.lines.length)
    if (!again) now.part = finished() && current() ? lastPart(current()) : 0
    again = true
    told = 0
    forget()
    $('#people').replaceChildren()
    dress()
    runFree()
    render()
  })
  opened.addEventListener('lines', e => {
    const waiting = finished()
    now.lines.push(...JSON.parse(e.data))
    if (!waiting) { drawThinking(); return status() }
    now.part = 0
    render()
    play(current())
  })
  opened.addEventListener('live', e => {
    const { paused } = now.live
    now.live = JSON.parse(e.data)
    if (paused !== now.live.paused) return carryOn()
    drawThinking()
    status()
  })
  opened.onerror = () => {
    if (opened !== source) return
    now.lost = true
    carryOn()
    if (opened.readyState === EventSource.CLOSED) setTimeout(() => opened === source && find(as), 3000)
  }
}

// find looks for a game that the browser has given up on, as it does when a
// proxy answers for it.
async function find(as) {
  const [status, run] = await fetch('run').then(async r => [r.status, await r.text()], () => [0, ''])
  if (status === 401 || (status === 200 && run !== now.game?.run)) return location.reload()
  if (status === 200) return open(as, now.game.private)
  setTimeout(find, 3000, as)
}

function dress() {
  const { style: s, title, as, eyes, private: secrets } = now.game, root = document.documentElement.style
  for (const [k, v] of Object.entries({ sky: s.sky, ground: s.ground, ink: s.ink, paper: s.paper, hush: s.hush, slant: s.slant, ragged: s.ragged, move: s.movement, dots: s.dots, head: typefaces[s.heading], read: typefaces[s.reading] })) root.setProperty('--' + k, v)
  document.title = title
  const choice = (name, pressed, css = {}) => {
    const b = el('button', { css }, el('i', {}, name))
    b.setAttribute('aria-pressed', pressed)
    return b
  }
  const eye = (id, name, css) => { const b = choice(name, id === as, css); b.dataset.eyes = id; return b }
  const secret = choice('Secrets', secrets)
  secret.id = 'secret'
  $('#eyes').replaceChildren(eye('', 'Everyone'), ...eyes.map(p => eye(p.id, p.name, { '--c': p.colour })), as ? '' : secret)
}

// ---- hands ----

function close() {
  document.querySelectorAll('.side.open').forEach(x => x.classList.remove('open'))
  toggle(false)
}

function silence(off) {
  mute(off)
  controls()
  status()
}

function jump(line) {
  now.at = line
  now.part = 0
  render()
  if (!now.live.paused) pause(true)
}

function pressed(b) {
  if (b.classList.contains('x')) return close()
  if (b.classList.contains('who') || b.classList.contains('card')) return sheet(b.dataset.id)
  if ('eyes' in b.dataset) return open(b.dataset.eyes, false)
  if (b.dataset.line) return jump(+b.dataset.line)
  if (b.id === 'secret') return open('', !now.game.private)
  if (b.id === 'next') return onward()
  if (b.id === 'cog') return toggle()
  if (b.id === 'mute') return silence(sound.on)
  if (b.id === 'speed') return pace(faster(now.speed))
  if (b.dataset.speed) return pace(b.dataset.speed)
  if (b.id === 'play') return pause(!now.live.paused)
  if (b.id === 'story') { $('#log').classList.toggle('open'); return story() }
  if (b.id !== 'back') return
  backward()
  if (!now.live.paused && now.speed !== 'wait') pause(true)
}

document.addEventListener('click', e => {
  const b = e.target.closest('button')
  if (!e.target.closest('#options,#cog')) toggle(false)
  if (e.detail) e.target.closest('button,input')?.blur() // or space would press it again
  if (b && now.game) pressed(b)
})
$('#options').addEventListener('input', e => turn(+e.target.value))
$('#options').addEventListener('change', () => play({ kind: 'speech' })) // so the new volume can be judged
for (const touch of ['pointerdown', 'keydown']) addEventListener(touch, () => wake()?.then(status), { capture: true })
addEventListener('keydown', e => {
  if (e.key === 'Escape') return close()
  if (!now.game || e.target.matches('input,textarea,select') || e.metaKey || e.ctrlKey || e.altKey) return
  if (e.key === 'ArrowRight') onward()
  else if (e.key === 'ArrowLeft') pressed($('#back'))
  else if (e.key === 'm' || e.key === 'M') silence(sound.on)
  else if (e.key === ' ' && e.target.tagName !== 'BUTTON') { e.preventDefault(); pressed($('#play')) }
  else if (/^[1-9]$/.test(e.key)) $('#party').children[e.key - 1]?.click()
})
addEventListener('resize', () => {
  if (!current()) return
  now.part = Math.min(now.part, lastPart(current())) // a turned phone breaks lines elsewhere
  render()
})
document.addEventListener('visibilitychange', () => now.game && carryOn())
menu()
wake()
open('')
