// The controls that are pictures, and the menu behind the cog.
import { $, el } from './dom.js'
import { icon, label } from './icons.js'
import { now } from './reading.js'
import { sound } from './sound.js'
import { music } from './music.js'

const speeds = {
  slow: 'Slow',
  normal: 'Normal',
  fast: 'Fast',
  wait: 'When I go on',
  free: 'Don’t wait for me',
}

// The dial on the bar goes round the three speeds. The other two change how the
// game runs, so they're chosen from the menu.
export const faster = speed => ({ slow: 'normal', normal: 'fast', fast: 'slow' })[speed] || 'normal'

export function controls() {
  const speed = speeds[now.speed] ? now.speed : 'normal'
  label($('#speed'), speed, `Reading speed: ${speeds[speed]}`)
  label($('#cog'), 'cog', 'Options')
  for (const b of document.querySelectorAll('[data-speed]')) b.setAttribute('aria-pressed', b.dataset.speed === now.speed)
  const m = $('#mute')
  m.replaceChildren(icon(sound.on ? 'loud' : 'silent'), sound.on ? 'Sound on' : 'Sound off')
  m.setAttribute('aria-pressed', sound.on)
  $('#volume').value = sound.volume
  $('#volume').disabled = !sound.on
  $('#music').replaceChildren(icon(music.on ? 'music' : 'nomusic'), music.on ? 'Music on' : 'Music off')
  $('#music').setAttribute('aria-pressed', music.on)
  $('#music').disabled = !sound.on
  $('#musicvolume').value = music.volume
  $('#musicvolume').disabled = !sound.on || !music.on
  $('#showing').hidden = !now.game || !!now.game.as
  $('#secret').setAttribute('aria-pressed', !!now.game?.private)
}

export function menu() {
  const speed = ([id, name]) => {
    const b = el('button', {}, icon(id), name)
    b.dataset.speed = id
    return b
  }
  const slider = (id, says) => {
    const s = el('input', { id, type: 'range', min: 0, max: 100, step: 5 })
    s.setAttribute('aria-label', says)
    return s
  }
  $('#options').replaceChildren(
    el('h3', {}, 'Sound'), el('div', { className: 'row' }, el('button', { id: 'mute' }), slider('volume', 'Volume')),
    el('div', { className: 'row' }, el('button', { id: 'music' }), slider('musicvolume', 'Music volume')),
    el('h3', {}, 'Reading speed'), ...Object.entries(speeds).map(speed),
    el('div', { id: 'showing' }, el('h3', {}, 'What to show'), el('button', { id: 'secret' }, icon('secrets'), 'Everybody’s secrets')),
    el('p', {}, 'Space pauses, the arrow keys go back and forward, and M turns the sound off and on.'))
  controls()
}

export function toggle(open = !$('#options').classList.contains('open')) {
  $('#options').classList.toggle('open', open)
  $('#cog').setAttribute('aria-expanded', open)
}
