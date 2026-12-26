// How a session should be played.
import { $, el } from './dom.js'

const names = { 'claude:opus': 'Opus, the best', 'claude:sonnet': 'Sonnet, quicker', 'claude:haiku': 'Haiku, quickest' }

function tick(id, on, says, more) {
  return el('label', { className: 'tick' }, el('input', { id, type: 'checkbox', checked: on }), el('span', {}, el('b', {}, says), el('small', {}, more)))
}

function pick(id, on, says, models) {
  const all = models.includes(on) ? models : [on, ...models]
  return el('label', { className: 'pick' }, says, el('select', { id }, ...all.map(m => el('option', { value: m, selected: m === on }, names[m] || m))))
}

function numbers(name, says, all, on, more) {
  const one = n => el('label', {}, el('input', { type: 'radio', name, value: n, checked: n === on }), el('span', {}, n))
  return el('fieldset', {}, el('legend', {}, says), el('div', { className: 'lengths' }, ...all.map(one)), more ? el('small', {}, more) : '')
}

const lengths = [2, 4, 6, 8]

// form has the act a story has got to only for a game that's been started.
export function form(s, models, acts = 1) {
  return el('div', { id: 'how' },
    numbers('beats', 'How many scenes', lengths.includes(s.beats) ? lengths : [...lengths, s.beats].sort((a, b) => a - b), s.beats),
    acts > 1 ? numbers('act', 'Which act the story is in', Array.from({ length: acts }, (_, i) => i + 1), s.act, 'The Game Master knows the story’s secrets only as far as this. Move it on when an act feels finished.') : '',
    tick('fade', s.fade_to_black, 'Fade to black', 'Cut away as an intimate scene begins'),
    tick('draw', !!s.draw, 'Draw new pictures', 'Of people, places and big moments, as they come up'),
    tick('outfits', !!s.draw_outfits, 'Draw new outfits', 'When somebody puts on something they haven’t been drawn in'),
    el('details', {}, el('summary', {}, 'Which AI plays whom'), pick('gm', s.gm, 'Game Master', models), pick('players', s.players, 'The party', models), pick('npcs', s.npcs, 'Everybody else', models)))
}

// chosen is what the form says, if it's on show.
export function chosen() {
  if (!$('#how')) return
  return { act: +($('#how [name=act]:checked')?.value || 0), beats: +$('#how [name=beats]:checked').value, fade_to_black: $('#fade').checked, draw: $('#draw').checked, draw_outfits: $('#outfits').checked, gm: $('#gm').value, players: $('#players').value, npcs: $('#npcs').value }
}
