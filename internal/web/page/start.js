// How somebody wants to play: asked before a new game begins, and there in the
// options from then on.
import { $, el } from './dom.js'
import { now, playing } from './reading.js'
import { face } from './stage.js'
import { icon, label } from './icons.js'

let wanted = false // they have asked to change it
let drawn = '' // what is on show, so that it's built only when that changes

export const ask = on => { wanted = on; start() }

export function start() {
  const box = $('#start'), { choosing, eyes = [], open } = now.live, asked = !!choosing || (wanted && open)
  box.classList.toggle('open', asked)
  $('#stage').classList.toggle('starting', !!choosing)
  if (!asked) return void (drawn = '')
  const showing = JSON.stringify([choosing, eyes, now.game.as, now.live.played])
  if (showing === drawn) return
  drawn = showing
  const mine = playing() ? now.game.as : ''
  box.replaceChildren(el('div', { className: 'page' },
    el('header', {}, el('h1', {}, choosing ? now.game.title : 'How you’re playing'), choosing ? '' : label(el('button', { className: 'x' }), 'close', 'Close')),
    choosing && now.game.cover ? el('div', { className: 'cover' }, ...now.game.cover.split('\n\n').map(said => el('p', {}, said))) : '',
    choosing ? el('h2', {}, 'How do you want to play?') : '',
    way('', el('span', { className: 'face' }, icon('everyone')), 'Watch them all', 'You see everybody’s side of the story.', !choosing && !mine),
    ...eyes.map(p => way(p.id, face(p), `Play as ${p.name}`, p.line, p.id === mine, p.colour)),
    el('p', { className: 'no', role: 'alert' }),
    choosing ? el('p', {}, 'You can change this whenever you like.') : ''))
}

function way(id, art, name, says, chosen, colour) {
  const b = el('button', { className: 'way', css: colour ? { '--c': colour } : {} }, art, el('span', {}, el('b', {}, name), says ? el('small', {}, says) : ''))
  b.dataset.play = id
  b.setAttribute('aria-pressed', chosen)
  return b
}

export function refused(says) { $('#start .no').textContent = says || 'That didn’t reach the table. Try again.' }
