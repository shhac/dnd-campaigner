// The weather where the viewer is, drawn in front of people as well as behind
// them, what it has left on them, and what it sounds like.
import { $, el } from './dom.js'
import { hiss, output } from './sound.js'

export const weather = { on: localStorage.weather !== 'off' }

const still = matchMedia('(prefers-reduced-motion:reduce)')
const frame = 1000 / 31 // thirty a second is enough, and half the work

// How many there are behind people and before them for each 100,000 square
// pixels, how fast they fall in heights of the page a second, and how far they
// lean as they do. They're streaks, spots or puffs of a size.
const skies = {
  rain: { many: [22, 9], fast: 1.5, lean: .1, streak: .055 },
  storm: { many: [40, 16], fast: 2, lean: .32, streak: .08 },
  snow: { many: [34, 12], fast: .12, lean: .04, spot: 3.1 },
  blizzard: { many: [70, 26], fast: .42, lean: .8, spot: 3 },
  dripping: { many: [2.5, 1], fast: 1.1, lean: 0, streak: .03 },
  spray: { many: [60, 20], fast: .4, lean: .9, spot: 1.2 },
  dust: { many: [24, 9], fast: .02, lean: 1.4, spot: 1.5, colour: '#f3dfb0' },
  steam: { many: [2.4, .8], fast: -.05, lean: -.3, puff: 95 },
}
const layers = { behind: { near: .6, faint: .7 }, before: { near: 1, faint: .8 } }
const edge = .15 // how far off the page each comes and goes

let falling, last = 0, waiting, cloud

const scatter = count => Array.from({ length: count }, () => ({ x: Math.random(), y: Math.random(), pace: .75 + Math.random() * .5, sway: Math.random() * 7 }))
const wrapped = n => (n > 1 + edge ? n - 1 - 2 * edge : n < -edge ? n + 1 + 2 * edge : n)

function sized(canvas) {
  const scale = Math.min(devicePixelRatio, 1.5), w = Math.round(innerWidth * scale), h = Math.round(innerHeight * scale)
  if (canvas.width !== w || canvas.height !== h) Object.assign(canvas, { width: w, height: h })
  return { c: canvas.getContext('2d'), w, h, scale }
}

function soft() {
  const e = el('canvas', { width: 128, height: 128 }), c = e.getContext('2d'), fade = c.createRadialGradient(64, 64, 0, 64, 64, 64)
  fade.addColorStop(0, '#fff')
  fade.addColorStop(1, 'transparent')
  c.fillStyle = fade
  c.fillRect(0, 0, 128, 128)
  return e
}

// Each of these adds one drop to the shape that a whole layer is drawn as, which
// costs far less than one shape for each.
function streak(c, x, y, sky, long) {
  c.moveTo(x, y)
  c.lineTo(x - long * sky.lean, y - long)
}

function spot(c, x, y, size) {
  c.moveTo(x + size, y)
  c.arc(x, y, size, 0, 7)
}

function paint({ id, near, faint }, { sky, drops }, seconds) {
  const { c, w, h, scale } = sized($('#' + id))
  c.clearRect(0, 0, w, h)
  c.globalAlpha = sky.puff ? .13 : faint
  c.beginPath()
  for (const d of drops[id]) {
    const fell = seconds * sky.fast * d.pace * (.6 + near * .4)
    d.y = wrapped(d.y + fell)
    d.x = wrapped(d.x + fell * sky.lean * h / w)
    const x = d.x * w, y = d.y * h, size = (sky.spot || sky.puff) * scale * near * d.pace
    if (sky.streak) streak(c, x, y, sky, sky.streak * near * d.pace * h)
    else if (sky.puff) c.drawImage(cloud ??= soft(), x - size, y - size, size * 2, size * 2)
    else spot(c, x + Math.sin(d.y * 9 + d.sway) * 9 * scale, y, size)
  }
  c.strokeStyle = '#d5e4ee'
  c.lineWidth = 1.5 * scale * near
  c.fillStyle = sky.colour || '#fff'
  if (sky.streak) c.stroke()
  else c.fill()
}

function step(at) {
  waiting = falling && !document.hidden && !still.matches ? requestAnimationFrame(step) : 0
  if (!falling || at - last < frame) return
  const seconds = Math.min((at - last) / 1000, .1)
  last = at
  for (const [id, l] of Object.entries(layers)) paint({ id, ...l }, falling, seconds)
}

const start = () => { if (!waiting) waiting = requestAnimationFrame(step) }

// fall has whatever comes down here do so until it's told otherwise. Nothing is
// drawn while nothing falls.
export function fall({ falls }) {
  const sky = weather.on ? skies[falls] : undefined
  $('#stage').classList.toggle('falling', !!sky)
  if (sky) $('#stage').dataset.falls = falls // and still, as it fades
  if (sky && falling?.sky === sky) return
  const area = innerWidth * innerHeight / 1e5
  falling = sky && { sky, drops: Object.fromEntries(Object.keys(layers).map((id, i) => [id, scatter(Math.ceil(sky.many[i] * area))])) }
  if (falling) start()
}

// soak shows how wet somebody is, over their own picture and in its shape.
export function soak(figure, src, wet = '') {
  const body = figure.querySelector('.body')
  body.dataset.wet = weather.on ? wet : ''
  if (!src || (!body.dataset.wet && !body.querySelector('.wet'))) return
  const over = body.querySelector('.wet') || body.appendChild(el('span', { className: 'wet' }, el('i', { className: 'drips' }), el('i', { className: 'settled' })))
  over.style.setProperty('--shape', `url("${new URL(src, document.baseURI)}")`)
}

export function show(on) {
  weather.on = on
  localStorage.weather = on ? 'on' : 'off'
}

// ---- what it sounds like ----

// Rain is most of a hiss, and wind a narrow part of one that comes and goes.
// Through a roof, only the lowest of it is left.
const noises = {
  rain: [{ pass: 'bandpass', at: 3200, narrow: .35, level: .05 }],
  storm: [{ pass: 'bandpass', at: 2600, narrow: .35, level: .09 }, { pass: 'bandpass', at: 380, narrow: 1.6, level: .16, gusts: .09 }],
  blizzard: [{ pass: 'bandpass', at: 460, narrow: 2, level: .2, gusts: .12 }],
}
let heard

function noise({ c, input }, { pass, at, narrow, level, gusts }, indoors) {
  const s = c.createBufferSource(), f = c.createBiquadFilter(), g = c.createGain()
  s.buffer = hiss(c)
  s.loop = true
  f.type = indoors ? 'lowpass' : pass
  f.frequency.value = indoors ? 420 : at
  f.Q.value = indoors ? .3 : narrow
  g.gain.setValueAtTime(0, c.currentTime)
  g.gain.linearRampToValueAtTime(level * (indoors ? .7 : 1), c.currentTime + 2)
  s.connect(f).connect(g).connect(input)
  s.start(0, Math.random())
  if (!gusts) return { s, g }
  const blow = c.createOscillator(), far = c.createGain()
  blow.frequency.value = .13
  far.gain.value = gusts * (indoors ? .6 : 1)
  blow.connect(far).connect(g.gain)
  blow.start()
  return { s, g, blow }
}

function silence() {
  for (const { s, g, blow } of heard?.all || []) {
    g.gain.cancelScheduledValues(s.context.currentTime)
    g.gain.setTargetAtTime(0, s.context.currentTime, .5)
    for (const n of [s, blow]) n?.stop(s.context.currentTime + 3)
  }
  heard = undefined
}

// patter has the weather heard, muffled for somebody who has come in out of it.
export function patter({ falls, outside }) {
  const desk = output(), kind = noises[falls] ? falls : outside, wanted = desk && weather.on && !document.hidden && noises[kind] ? `${kind} ${!!outside}` : ''
  if ((heard?.wanted || '') === wanted) return
  silence()
  if (wanted) heard = { wanted, all: noises[kind].map(n => noise(desk, n, !!outside)) }
}

document.addEventListener('visibilitychange', () => {
  if (document.hidden) return silence()
  if (falling) start()
})
