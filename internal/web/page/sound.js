// Sounds for what happens, made here rather than played from files. They follow
// the lines a viewer is sent, so nobody hears what they couldn't have seen.
const saved = Number(localStorage.volume ?? 70)
export const sound = { on: localStorage.sound !== 'off', volume: Number.isFinite(saved) ? saved : 70 }

const levels = {}
let desk, playing

// ---- what they're made of ----

export const hiss = c => (levels.hiss ??= fill(c, 2, () => 1))
const room = c => (levels.room ??= fill(c, 1.1, at => (1 - at) ** 3))

function fill(c, seconds, shape) {
  const b = c.createBuffer(1, c.sampleRate * seconds, c.sampleRate), d = b.getChannelData(0)
  for (const i of d.keys()) d[i] = (Math.random() * 2 - 1) * shape(i / d.length)
  return b
}

// swell opens and closes a sound, so that it never clicks.
function swell(c, out, at, { last, rise = .005, level }) {
  const g = c.createGain()
  g.gain.setValueAtTime(0, at)
  g.gain.linearRampToValueAtTime(level, at + rise)
  g.gain.exponentialRampToValueAtTime(.0001, at + last)
  g.connect(out)
  return g
}

function tone(c, out, at, { from, to = from, shape = 'sine', ...how }) {
  const o = c.createOscillator()
  o.type = shape
  o.frequency.setValueAtTime(from, at)
  o.frequency.exponentialRampToValueAtTime(to, at + how.last)
  o.connect(swell(c, out, at, how))
  o.start(at)
  o.stop(at + how.last + .02)
}

function breath(c, out, at, { from, to = from, pass = 'bandpass', narrow = 1, ...how }) {
  const s = c.createBufferSource(), f = c.createBiquadFilter()
  s.buffer = hiss(c)
  f.type = pass
  f.Q.value = narrow
  f.frequency.setValueAtTime(from, at)
  f.frequency.exponentialRampToValueAtTime(to, at + how.last)
  s.connect(f).connect(swell(c, out, at, how))
  s.start(at, Math.random())
  s.stop(at + how.last + .02)
}

// ---- what each one is ----

const chord = (c, out, at, notes, gap, how) => notes.forEach((from, i) => tone(c, out, at + i * gap, { from, ...how }))

function clack(c, out, at, level) {
  const from = 1500 + Math.random() * 1300
  breath(c, out, at, { from, narrow: 5, last: .05, rise: .001, level: level * 3 })
  tone(c, out, at, { from: from / 5, to: from / 9, last: .06, rise: .001, level })
}

// Everybody speaks at a pitch of their own, taken from the name the viewer sees.
const pitch = name => 230 * 2 ** (([...(name || '')].reduce((n, ch) => (n * 31 + ch.charCodeAt(0)) >>> 0, 7) % 9) / 12)

const sounds = {
  dice(c, out, at, { roll }) {
    const thrown = Math.min(roll?.dice.length || 1, 5)
    for (const i of Array(3 + thrown * 2).keys()) clack(c, out, at + (i / (3 + thrown * 2)) ** .75 * .55 + Math.random() * .02, .26 * (1 - i * .04))
    const face = roll?.sides === 20 ? (roll.kept || roll.dice)[0] : 0
    if (face === 20) chord(c, out, at + .62, [523, 659, 784, 1047], .07, { shape: 'triangle', last: .8, level: .15 })
    else if (face === 1) chord(c, out, at + .62, [196, 139], .16, { to: 70, shape: 'triangle', last: .7, level: .3 })
    else tone(c, out, at + .62, { from: 150, to: 88, last: .25, level: .4 })
  },
  speech(c, out, at, { fromName }) {
    const from = pitch(fromName)
    tone(c, out, at, { from, to: from * 1.3, shape: 'triangle', last: .09, level: .36 })
    tone(c, out, at + .055, { from: from * 1.5, shape: 'triangle', last: .1, level: .21 })
  },
  song(c, out, at, { fromName }) {
    const from = pitch(fromName)
    for (const [i, step] of [0, 4, 7, 5].entries()) tone(c, out, at + i * .17, { from: from * 2 ** (step / 12), shape: 'triangle', last: i === 3 ? .5 : .24, rise: .03, level: .28 })
  },
  whisper(c, out, at) {
    breath(c, out, at, { from: 2600, to: 4200, last: .22, rise: .06, level: .24 })
    breath(c, out, at + .17, { from: 3800, to: 2300, last: .3, rise: .06, level: .20 })
  },
  deed(c, out, at) {
    breath(c, out, at, { from: 500, to: 1900, last: .22, rise: .07, level: .66 })
  },
  attempt(c, out, at) {
    breath(c, out, at, { from: 350, to: 2400, last: .42, rise: .28, level: .32 })
    tone(c, out, at, { from: 130, to: 260, shape: 'triangle', last: .42, rise: .25, level: .13 })
  },
  hurt(c, out, at) {
    tone(c, out, at, { from: 170, to: 48, last: .28, rise: .002, level: .6 })
    breath(c, out, at, { from: 900, to: 240, pass: 'lowpass', last: .12, rise: .002, level: .4 })
  },
  heal: (c, out, at) => chord(c, out, at, [392, 494, 587], .09, { shape: 'triangle', last: .7, rise: .02, level: .15 }),
  fall(c, out, at) {
    tone(c, out, at, { from: 210, to: 38, last: .7, rise: .002, level: .7 })
    tone(c, out, at + .5, { from: 92, to: 60, shape: 'triangle', last: 1.4, rise: .05, level: .35 })
  },
  dying: (c, out, at) => [0, .28].forEach(later => tone(c, out, at + later, { from: 72, to: 46, last: .22, rise: .004, level: .6 })),
  condition: (c, out, at) => chord(c, out, at, [233, 277, 330], .07, { shape: 'triangle', last: .6, rise: .03, level: .12 }),
  enter: (c, out, at) => chord(c, out, at, [294, 440], .11, { shape: 'triangle', last: .4, level: .17 }),
  exit: (c, out, at) => chord(c, out, at, [440, 294], .11, { shape: 'triangle', last: .4, level: .15 }),
  move(c, out, at) {
    breath(c, out, at, { from: 260, to: 1300, last: .8, rise: .35, level: .52 })
    breath(c, out, at + .4, { from: 1100, to: 220, last: .8, rise: .25, level: .40 })
  },
  journal(c, out, at) {
    for (const i of [0, 1, 2, 3, 4]) breath(c, out, at + i * .1 + Math.random() * .03, { from: 3200 + (i % 2) * 1500, narrow: 2.5, last: .09, rise: .03, level: .44 })
  },
  note(c, out, at) {
    breath(c, out, at, { from: 2200, to: 5200, narrow: .7, last: .2, rise: .03, level: .28 })
    breath(c, out, at + .15, { from: 4800, to: 1600, narrow: .7, last: .22, rise: .03, level: .22 })
  },
  beat: (c, out, at) => chord(c, out, at, [147, 220, 294], .04, { last: 1.9, rise: .02, level: .12 }),
  milestone: (c, out, at) => chord(c, out, at, [262, 330, 392, 523, 659], .1, { shape: 'triangle', last: 1.1, rise: .01, level: .14 }),
  session: (c, out, at) => chord(c, out, at, [196, 294, 392, 494], .13, { shape: 'triangle', last: 1.3, rise: .02, level: .13 }),
}
export const names = Object.keys(sounds)

// soundOf is which sound a line has. Narration has none: it comes too often, and
// quiet is what lets the rest be heard.
export function soundOf(l) {
  if (l.roll) return 'dice'
  if (l.kind === 'hurt') return l.falls ? 'fall' : l.good ? 'heal' : 'hurt'
  const spoken = l.kind === 'speech', done = l.kind === 'action' || l.kind === 'attempt'
  if ((spoken || done) && l.mood === 'injured') return 'hurt'
  if ((spoken || done) && l.quiet) return 'whisper'
  if (l.sung) return 'song'
  if (l.kind === 'action') return 'deed'
  return names.includes(l.kind) ? l.kind : ''
}

export const make = (name, c, out, at, l = {}) => sounds[name](c, out, at, l)

// ---- playing them ----

// setUp puts a small room behind every sound, and stops two at once from
// being too loud.
export function setUp(c) {
  const input = c.createGain(), echo = c.createConvolver(), wet = c.createGain(), limit = c.createDynamicsCompressor(), volume = c.createGain()
  echo.buffer = room(c)
  wet.gain.value = .22
  limit.threshold.value = -14
  limit.ratio.value = 8
  input.connect(limit)
  input.connect(echo).connect(wet).connect(limit)
  limit.connect(volume).connect(c.destination)
  return { c, input, volume }
}

// Loudness is heard in steps nearer the square of the level.
const heard = () => (sound.on ? (sound.volume / 100) ** 2 : 0)

function follow() {
  if (desk) desk.volume.gain.setTargetAtTime(heard(), desk.c.currentTime, .02)
}

// A browser may keep a page silent until somebody touches it.
export const waiting = () => sound.on && desk?.c.state === 'suspended'

// output is where music joins in, once there is somewhere to hear it.
export const output = () => (sound.on && desk?.c.state === 'running' ? desk : null)

export function wake() {
  if (!sound.on) return
  if (!desk) { desk = setUp(new AudioContext()); desk.volume.gain.value = heard() }
  if (desk.c.state === 'suspended') return desk.c.resume().catch(() => {})
}

export function play(l) {
  const name = soundOf(l)
  if (!name || !sound.on || document.hidden || desk?.c.state !== 'running') return
  const { c, input } = desk, own = c.createGain()
  playing?.gain.setTargetAtTime(0, c.currentTime, .03) // one at a time, however fast they come
  own.connect(input)
  make(name, c, own, c.currentTime + .02, l)
  playing = own
  setTimeout(() => own.disconnect(), 4000)
}

export function mute(off) {
  sound.on = !off
  localStorage.sound = off ? 'off' : 'on'
  wake()
  follow()
}

export function turn(volume) {
  sound.volume = localStorage.volume = volume
  follow()
}
