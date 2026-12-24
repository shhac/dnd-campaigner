// The instruments for a campaign's music, and what they play. Nothing is
// recorded: each bar is made up as it comes from the campaign's key, scale and
// pace, and from how things stand at the table.

export const scales = {
  major: [0, 2, 4, 5, 7, 9, 11],
  lydian: [0, 2, 4, 6, 7, 9, 11],
  dorian: [0, 2, 3, 5, 7, 9, 10],
  minor: [0, 2, 3, 5, 7, 8, 10],
  harmonic: [0, 2, 3, 5, 7, 8, 11],
  phrygian: [0, 1, 3, 5, 7, 8, 10],
}
const keys = ['C', 'C#', 'D', 'D#', 'E', 'F', 'F#', 'G', 'G#', 'A', 'A#', 'B']

const hertz = note => 440 * 2 ** ((note - 69) / 12)
const between = (a, b) => a + Math.random() * (b - a)
const chance = odds => Math.random() < odds
const among = all => all[Math.floor(Math.random() * all.length)]

// ---- sounds ----

const buffers = {}
const hiss = c => (buffers.hiss ??= noise(c, 3, 1, () => 1))
const hall = c => (buffers.hall ??= noise(c, 3.2, 2, at => (1 - at) ** 4))

function noise(c, seconds, sides, shape) {
  const b = c.createBuffer(sides, c.sampleRate * seconds, c.sampleRate)
  for (const side of Array(sides).keys()) {
    const d = b.getChannelData(side)
    for (const i of d.keys()) d[i] = (Math.random() * 2 - 1) * shape(i / d.length)
  }
  return b
}

// held is a note that swells, stays and dies away. Struck is one that is loudest
// as it starts.
function held(c, out, at, { rise, last, fall, level }) {
  const g = c.createGain()
  g.gain.setValueAtTime(0, at)
  g.gain.linearRampToValueAtTime(level, at + rise)
  g.gain.setValueAtTime(level, at + Math.max(rise, last))
  g.gain.linearRampToValueAtTime(0, at + Math.max(rise, last) + fall)
  g.connect(out)
  return [g, at + Math.max(rise, last) + fall]
}
function struck(c, out, at, { rise = .006, last, level }) {
  const g = c.createGain()
  g.gain.setValueAtTime(0, at)
  g.gain.linearRampToValueAtTime(level, at + rise)
  g.gain.exponentialRampToValueAtTime(.0001, at + last)
  g.connect(out)
  return [g, at + last]
}

function wave(c, [out, end], at, { shape = 'sine', from, to = from, off = 0 }) {
  const o = c.createOscillator()
  o.type = shape
  o.detune.value = off
  o.frequency.setValueAtTime(from, at)
  if (to !== from) o.frequency.exponentialRampToValueAtTime(to, at + .09)
  o.connect(out)
  o.start(at)
  o.stop(end + .05)
}

function dulled(c, out, at, top) {
  const f = c.createBiquadFilter()
  f.type = 'lowpass'
  f.frequency.setValueAtTime(top, at)
  f.connect(out)
  return f
}

function gust(c, [out, end], at, { pass = 'bandpass', from, to = from, narrow = .8 }) {
  const s = c.createBufferSource(), f = c.createBiquadFilter()
  s.buffer = hiss(c)
  s.loop = true
  f.type = pass
  f.Q.value = narrow
  f.frequency.setValueAtTime(from, at)
  f.frequency.linearRampToValueAtTime(to, end)
  s.connect(f).connect(out)
  s.start(at, Math.random() * 2)
  s.stop(end + .05)
}

// Pads hold the chords. Each is given one note of one.
export const pads = {
  reed(c, out, at, hz, how) {
    const env = held(c, dulled(c, out, at, how.bright * 900), at, { ...how, level: how.level * .36 })
    for (const off of [-5, 6]) wave(c, env, at, { shape: 'square', from: hz, off })
  },
  strings(c, out, at, hz, how) {
    const env = held(c, dulled(c, out, at, how.bright * 1100), at, { ...how, level: how.level * .46 })
    for (const off of [-9, 0, 8]) wave(c, env, at, { shape: 'sawtooth', from: hz, off })
  },
  glass(c, out, at, hz, how) {
    const env = held(c, out, at, { ...how, level: how.level * .42 })
    for (const off of [-4, 4]) wave(c, env, at, { from: hz, off })
    wave(c, held(c, out, at, { ...how, level: how.level * .13 * how.bright }), at, { from: hz * 2, off: 3 })
  },
  choir(c, out, at, hz, how) {
    const env = held(c, dulled(c, out, at, how.bright * 700), at, { ...how, level: how.level * .38 })
    for (const off of [-12, 0, 11]) wave(c, env, at, { shape: 'triangle', from: hz, off })
  },
}

// Leads play the tune, a note at a time. Parts are [multiple of the note, how
// loud, how long].
const ringing = parts => (c, out, at, hz, level) => {
  for (const [times, loud, last] of parts) wave(c, struck(c, out, at, { last, level: level * loud }), at, { from: hz * times })
}
export const leads = {
  musicbox: ringing([[1, 1, 1.7], [4, .3, .5], [6.2, .1, .2]]),
  bell: ringing([[1, .8, 3.2], [2.76, .3, 1.3], [5.4, .1, .5]]),
  harp: ringing([[1, 1, 2], [2, .4, 1.1], [3, .2, .6], [4, .1, .4]]),
  kantele: ringing([[1, .8, 2.8], [2, .5, 2], [3, .3, 1.4], [5, .12, .6]]),
  plucked(c, out, at, hz, level) {
    wave(c, struck(c, dulled(c, out, at, hz * 4), at, { last: .55, level: level * 1.2 }), at, { shape: 'triangle', from: hz })
    wave(c, struck(c, dulled(c, out, at, hz * 5), at, { last: .2, level: level * .25 }), at, { shape: 'sawtooth', from: hz })
  },
  flute(c, out, at, hz, level) {
    const env = held(c, out, at, { rise: .12, last: .5, fall: .7, level: level * .8 })
    wave(c, env, at, { from: hz })
    wave(c, held(c, out, at, { rise: .16, last: .4, fall: .5, level: level * .16 }), at, { from: hz * 2 })
    gust(c, held(c, out, at, { rise: .05, last: .2, fall: .5, level: level * .1 }), at, { from: hz * 2, narrow: 4 })
  },
}

// Airs are the place itself, under the music. Each fills one bar.
export const airs = {
  still() {},
  wind(c, out, at, bar) {
    gust(c, held(c, out, at, { rise: bar * .6, last: bar * .7, fall: bar * .9, level: between(.08, .2) }), at, { from: between(280, 520), to: between(380, 850), narrow: 2.2 })
  },
  sea(c, out, at, bar) {
    gust(c, held(c, out, at, { rise: bar * .7, last: bar * .75, fall: bar * 1.1, level: between(.07, .14) }), at, { pass: 'lowpass', from: 350, to: between(700, 1100) })
  },
  steam(c, out, at, bar, beats) {
    for (const i of Array(beats).keys()) gust(c, struck(c, out, at + (i * bar) / beats, { rise: .05, last: .4, level: i ? .09 : .18 }), at + (i * bar) / beats, { from: 1500, to: 900 })
    if (chance(.12)) gust(c, held(c, out, at, { rise: .4, last: .8, fall: 1.8, level: .05 }), at, { from: 3200, to: 4600 })
  },
  embers(c, out, at, bar) {
    gust(c, held(c, out, at, { rise: bar * .5, last: bar * .6, fall: bar * .7, level: .16 }), at, { pass: 'lowpass', from: 240, to: 380 })
    for (let n = Math.floor(between(2, 8)); n > 0; n--) {
      const when = at + Math.random() * bar
      gust(c, struck(c, out, when, { rise: .001, last: .03, level: between(.08, .3) }), when, { from: between(1400, 4200), narrow: 3 })
    }
  },
  drips(c, out, at, bar) {
    gust(c, held(c, out, at, { rise: bar * .5, last: bar * .6, fall: bar * .7, level: .06 }), at, { pass: 'lowpass', from: 260 })
    if (!chance(.55)) return
    const when = at + Math.random() * bar, from = between(900, 1700)
    wave(c, struck(c, out, when, { rise: .002, last: .16, level: .09 }), when, { from, to: from * 1.5 })
  },
  clockwork(c, out, at, bar, beats) {
    for (const i of Array(beats * 2).keys()) {
      const when = at + (i * bar) / beats / 2
      gust(c, struck(c, out, when, { rise: .001, last: .035, level: i % 2 ? .2 : .42 }), when, { from: i % 2 ? 2400 : 3100, narrow: 7 })
    }
  },
}

function thud(c, out, at, hz, level) {
  wave(c, struck(c, out, at, { last: .5, level }), at, { from: hz * 1.6, to: hz })
  wave(c, struck(c, dulled(c, out, at, 700), at, { last: .3, level: level * .5 }), at, { shape: 'triangle', from: hz * 2 })
}

// ---- what they play ----

// fold brings a note into the octave that starts at low.
const fold = (note, low) => low + (((note - low) % 12) + 12) % 12

// tuning is a campaign's notes. A chord whose fifth is flat sounds like a
// mistake when it's held, so those are left out.
export function tuning({ key, scale }) {
  const steps = scales[scale], root = keys.indexOf(key)
  const note = degree => root + steps[degree % 7] + 12 * Math.floor(degree / 7)
  const chords = [0, 1, 2, 3, 4, 5, 6].map(d => [note(d), note(d + 2), note(d + 4)])
    .filter(([a, , fifth]) => fifth - a === 7)
    .map(notes => ({ notes, sad: notes[1] - notes[0] === 3 }))
  return { chords, steps: steps.map(s => (root + s) % 12) }
}

function nextChord({ chords }, before, n, feel) {
  if (n % 8 === 0) return chords[0]
  const others = chords.filter(x => x !== before)
  const fitting = others.filter(x => (feel.sorrow > .4 ? x.sad : feel.warmth > .4 ? !x.sad : true))
  return among(fitting.length ? fitting : others)
}

// singable are the notes the tune may use over a chord: any of the scale's but
// those that grate against it.
const singable = ({ steps }, chord, low, high) => Array.from({ length: high - low }, (_, i) => low + i)
  .filter(n => steps.includes(n % 12) && !chord.notes.some(t => [1, 11].includes((((n - t) % 12) + 12) % 12)))

// tune picks a bar's notes. They come in phrases, with room left between them,
// and each is near the last.
function tune(band, beats, feel) {
  if (band.n % 4 > (feel.tension > .5 ? 0 : 1)) return []
  const low = feel.tension > .5 || feel.sorrow > .5 ? 64 : 69
  const may = singable(band.tuning, band.chord, low, low + 15), out = []
  const odds = .62 - feel.tension * .25 - feel.sorrow * .2 + feel.warmth * .2 - (feel.dark ? .1 : 0)
  for (let beat = 0; beat < beats; beat += feel.warmth > .4 && chance(.4) ? .5 : 1) {
    if (!chance(beat ? odds : odds + .25)) continue
    const near = may.filter(n => n !== band.sung && Math.abs(n - (band.sung ?? low + 7)) <= (chance(.2) ? 8 : 4))
    const falling = near.filter(n => n < band.sung)
    band.sung = among(feel.sorrow > .4 && falling.length ? falling : near.length ? near : may)
    out.push([beat, band.sung])
  }
  return out
}

// form is a band for one campaign, whose bars are played one after another.
export function form(c, out, music) {
  const dry = c.createGain(), echo = c.createConvolver(), wet = c.createGain()
  echo.buffer = hall(c)
  wet.gain.value = .55
  dry.connect(out)
  dry.connect(echo).connect(wet).connect(out)
  return { c, out: dry, music, tuning: tuning(music), n: 0, chord: null, sung: null }
}

export const calm = { tension: 0, sorrow: 0, warmth: 0, dark: false }

// bar plays one, and says when the next should start.
export function bar(band, at, feel = calm) {
  const { c, out, music } = band, { beats } = music
  const beat = 60 / (music.pace * (1 + feel.tension * .12)), length = beat * beats
  if (band.n % 2 === 0) {
    band.chord = nextChord(band.tuning, band.chord, band.n, feel)
    const how = { rise: 1.6, last: length * 2 - .4, fall: 2.2, level: .034, bright: (feel.dark ? .7 : 1) * (1 - feel.sorrow * .25) }
    for (const n of band.chord.notes) pads[music.pad](c, out, at, hertz(fold(n, 55)), how)
    pads[music.pad](c, out, at, hertz(fold(band.chord.notes[0], 43)), { ...how, level: how.level * 1.1 })
  }
  for (const [when, n] of tune(band, beats, feel)) leads[music.lead](c, out, at + when * beat + between(0, .02), hertz(n), between(.07, .12))
  airs[music.air](c, out, at, length, beats)
  const dread = Math.max(0, feel.tension - .3) / .7
  if (dread) for (let i = 0; i < beats * 2; i++) {
    const strong = i === 0 || (beats === 4 && i === 4)
    if (strong || i === 1 || (dread > .5 && i % 2 === 0)) thud(c, out, at + (i * beat) / 2, hertz(fold(band.chord.notes[0], 36)), (strong ? .22 : .11) * (.4 + dread * .6))
  }
  band.n++
  return at + length
}
