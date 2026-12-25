// The controls that are pictures, and the menu behind the cog.
import { $, el } from './dom.js'
import { icon, label } from './icons.js'
import { now } from './reading.js'
import { sound } from './sound.js'
import { music } from './music.js'
import { weather } from './weather.js'

const speeds = {
  slow: 'Slow',
  normal: 'Normal',
  fast: 'Fast',
  wait: 'When I go on',
  free: 'Don’t wait for me',
}

export function controls() {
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
  $('#weather').replaceChildren(icon('weather'), weather.on ? 'Weather on' : 'Weather off')
  $('#weather').setAttribute('aria-pressed', weather.on)
  $('#campaign').textContent = now.game?.title || ''
  $('#how').hidden = !now.live.open
  $('#leave').hidden = !now.game?.menu
  $('#showing').hidden = !now.game || !!now.game.as
  $('#secret').setAttribute('aria-pressed', !!now.game?.private)
}

export function menu() {
  const speed = ([id, name]) => el('button', { 'data-speed': id }, icon(id), name)
  const slider = (id, says) => el('input', { id, type: 'range', min: 0, max: 100, step: 5, 'aria-label': says })
  $('#options').replaceChildren(el('h2', { id: 'campaign' }),
    el('button', { id: 'how' }, icon('raise'), 'How you’re playing'),
    el('button', { id: 'leave' }, icon('out'), 'Save and leave'),
    el('h3', {}, 'Sound'), el('div', { className: 'row' }, el('button', { id: 'mute' }), slider('volume', 'Volume')),
    el('div', { className: 'row' }, el('button', { id: 'music' }), slider('musicvolume', 'Music volume')),
    el('h3', {}, 'Picture'), el('button', { id: 'weather' }),
    el('h3', {}, 'Reading speed'), ...Object.entries(speeds).map(speed),
    el('div', { id: 'showing' }, el('h3', {}, 'What to show'), el('button', { id: 'secret' }, icon('secrets'), 'Everybody’s secrets')),
    el('p', {}, 'Space pauses, the arrow keys go back and forward, and M turns the sound off and on.'))
  controls()
}

export function toggle(open = !$('#options').classList.contains('open')) {
  $('#options').classList.toggle('open', open)
  $('#cog').setAttribute('aria-expanded', open)
}
