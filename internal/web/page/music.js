// When the music plays, and how it feels. It follows the line being read, so it
// says nothing that the viewer hasn't been told.
import { output } from './sound.js'
import { form, bar, calm } from './band.js'

const saved = Number(localStorage.musicVolume ?? 60)
export const music = { on: localStorage.music !== 'off', volume: Number.isFinite(saved) ? saved : 60 }

const ahead = 1.5 // seconds of music made before it's heard
const loud = () => 2.6 * (music.volume / 100) ** 2

let wanted, playing

// What each mood adds, as [tension, sorrow, warmth].
const feels = {
  angry: [1, 0, 0],
  hurt: [.35, .9, 0],
  injured: [1, .5, 0],
  worried: [.65, .2, 0],
  determined: [.5, 0, .1],
  surprised: [.55, 0, .1],
  sad: [.1, 1, 0],
  amused: [0, 0, 1],
}

// feeling is how things stand, from the last things people said and did in this
// scene. The latest count for most, and a plain line calms it a little.
export function feeling(lines, dark = false) {
  const sum = [0, 0, 0]
  let weight = 0, share = 1
  for (const l of lines.slice(-30).reverse()) {
    if (l.kind === 'beat' || l.kind === 'session' || weight > 4) break
    if (!['speech', 'action', 'attempt', 'hurt', 'dying'].includes(l.kind)) continue
    const adds = l.kind === 'hurt' || l.kind === 'dying' ? feels[l.good ? 'amused' : 'injured'] : feels[l.mood] || [0, 0, 0]
    for (const i of sum.keys()) sum[i] += adds[i] * share
    weight += share
    share *= .82
  }
  const [tension, sorrow, warmth] = sum.map(n => n / Math.max(weight, 1.5))
  return { tension, sorrow, warmth, dark }
}

function stop() {
  if (!playing) return
  const { gain, c } = playing
  playing = null
  gain.gain.setTargetAtTime(0, c.currentTime, .5)
  setTimeout(() => gain.disconnect(), 5000)
}

function start({ c, volume }, how) {
  const gain = c.createGain()
  gain.gain.value = 0
  gain.gain.setTargetAtTime(loud(), c.currentTime, 1.5)
  gain.connect(volume)
  return { c, gain, band: form(c, gain, how), at: c.currentTime + .2 }
}

function tick() {
  const desk = output()
  if (!desk || !music.on || !wanted?.how || document.hidden) return stop()
  playing ??= start(desk, wanted.how)
  playing.at = Math.max(playing.at, desk.c.currentTime + .05) // a busy phone can fall behind
  while (playing.at < desk.c.currentTime + ahead) playing.at = bar(playing.band, playing.at, wanted.feel)
}

export function score(how, feel = calm) {
  if (JSON.stringify(wanted?.how) !== JSON.stringify(how)) stop() // another campaign
  wanted = { how, feel }
  tick()
}

export function hush(off) {
  music.on = !off
  localStorage.music = off ? 'off' : 'on'
  tick()
}

export function turnMusic(volume) {
  music.volume = localStorage.musicVolume = volume
  playing?.gain.gain.setTargetAtTime(loud(), playing.c.currentTime, .05)
}

setInterval(tick, 400)
document.addEventListener('visibilitychange', tick)
