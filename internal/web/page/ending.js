// The end of a session, and leaving one for the menu.
import { $, el } from './dom.js'
import { now, finished } from './reading.js'
import { icon } from './icons.js'

let going = false // the game is being changed for something else

export const leaving = () => going

// ending shows what comes next, once everything has been read.
export function ending() {
  const box = $('#ending'), { over, broke } = now.live, on = over && now.game?.menu && finished()
  box.classList.toggle('open', !!on || going)
  if (going || box.dataset.on === `${on} ${broke}`) return
  box.dataset.on = `${on} ${broke}`
  box.replaceChildren(el('p', { role: 'status' }, broke ? 'Something went wrong, and the game stopped. Everything up to here is saved.' : 'That’s the end of the session.'),
    el('button', { id: 'again' }, icon('play'), broke ? 'Go on from here' : 'Next session'),
    el('button', { id: 'home' }, icon('out'), 'Back to the menu'))
}

export const leave = () => change({ do: 'leave' }, 'Saving…')
export const again = () => change({ do: 'resume' }, 'Setting the table…')

async function change(what, waiting) {
  if (going) return
  going = true
  $('#ending').replaceChildren(el('p', { role: 'status' }, waiting))
  $('#ending').classList.add('open')
  const answer = await fetch('menu', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ run: now.game.run, ...what }) }).catch(() => null)
  if (!answer || answer.ok || answer.status === 410) return location.reload()
  going = false
  delete $('#ending').dataset.on
  ending()
  $('#ending p').textContent = await answer.text()
}
