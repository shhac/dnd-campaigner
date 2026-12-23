// The controls that are pictures, and the menu behind the cog.
import { $, el, draw } from './dom.js'
import { now } from './reading.js'
import { sound } from './sound.js'

const icon = (...lines) => draw('svg', { viewBox: '0 0 24 24', class: 'icon', 'aria-hidden': 'true' }, ...lines.map(d => draw('path', { d })))
const dial = needle => ['M4.2 19.5a9 9 0 1 1 15.6 0', 'M12 14a1 1 0 1 0 0 2a1 1 0 1 0 0-2Z', needle]

const speeds = {
  slow: { name: 'Slow', icon: dial('M11 14.4 7.8 12.6') },
  normal: { name: 'Normal', icon: dial('M12 13.8V10.2') },
  fast: { name: 'Fast', icon: dial('M13 14.4l3.2-1.8') },
  wait: { name: 'When I press ▶', icon: ['M5 5v14l9-7z', 'M18.5 5v14'] },
  free: { name: 'Don’t wait for me', icon: ['M12 12c-2.2-3-3.8-4-5.6-4a4 4 0 0 0 0 8c1.8 0 3.4-1 5.6-4s3.8-4 5.6-4a4 4 0 0 1 0 8c-1.8 0-3.4-1-5.6-4Z'] },
}
const cog = ['M12 9a3 3 0 1 0 0 6a3 3 0 1 0 0-6Z', teeth(8)]
const speaker = ['M4 9.5v5h3.5L12 18.5v-13L7.5 9.5Z']
const waves = [...speaker, 'M15.5 9a4.2 4.2 0 0 1 0 6', 'M18 6.5a8 8 0 0 1 0 11']
const crossed = [...speaker, 'M16 9.5l5 5', 'M21 9.5l-5 5']

function teeth(count) {
  const at = (turn, r) => `${(12 + Math.sin(turn) * r).toFixed(2)} ${(12 - Math.cos(turn) * r).toFixed(2)}`
  const step = (2 * Math.PI) / count
  return 'M' + Array.from({ length: count }, (_, i) => [[-.3, 7.4], [-.19, 10.3], [.19, 10.3], [.3, 7.4]].map(([part, r]) => at((i + part) * step, r)).join('L')).join('L') + 'Z'
}

// The dial on the bar goes round the three speeds. The other two change how the
// game runs, so they're chosen from the menu.
export const faster = speed => ({ slow: 'normal', normal: 'fast', fast: 'slow' })[speed] || 'normal'

function label(b, name, ...lines) {
  b.replaceChildren(icon(...lines))
  b.setAttribute('aria-label', name)
  b.title = name
}

export function controls() {
  const s = speeds[now.speed] || speeds.normal
  label($('#speed'), `Reading speed: ${s.name}`, ...s.icon)
  label($('#cog'), 'Options', ...cog)
  for (const b of document.querySelectorAll('[data-speed]')) b.setAttribute('aria-pressed', b.dataset.speed === now.speed)
  const m = $('#mute')
  m.replaceChildren(icon(...(sound.on ? waves : crossed)), sound.on ? 'Sound on' : 'Sound off')
  m.setAttribute('aria-pressed', sound.on)
  $('#volume').value = sound.volume
  $('#volume').disabled = !sound.on
}

export function menu() {
  const speed = ([id, s]) => {
    const b = el('button', {}, icon(...s.icon), s.name)
    b.dataset.speed = id
    return b
  }
  const volume = el('input', { id: 'volume', type: 'range', min: 0, max: 100, step: 5 })
  volume.setAttribute('aria-label', 'Volume')
  $('#options').replaceChildren(
    el('h3', {}, 'Sound'), el('div', { className: 'row' }, el('button', { id: 'mute' }), volume),
    el('h3', {}, 'Reading speed'), ...Object.entries(speeds).map(speed),
    el('p', {}, 'Space pauses, the arrow keys go back and forward, and M turns the sound off and on.'))
  controls()
}

export function toggle(open = !$('#options').classList.contains('open')) {
  $('#options').classList.toggle('open', open)
  $('#cog').setAttribute('aria-expanded', open)
}
