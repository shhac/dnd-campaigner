// A saved game, as the menu shows it. The server has left out whatever hadn't been
// read yet.
import { el } from './dom.js'
import { icon } from './icons.js'

const day = 86400000

// when is roughly how long ago something was, as people say it.
export function when(at, now = new Date()) {
  const then = new Date(at), midnight = d => new Date(d.getFullYear(), d.getMonth(), d.getDate())
  const days = Math.round((midnight(now) - midnight(then)) / day)
  if (days < 1) return 'today'
  if (days === 1) return 'yesterday'
  return days < 7 ? `${days} days ago` : then.toLocaleDateString(undefined, { day: 'numeric', month: 'long' })
}

// latest is the game that was played last.
export function latest(shelves) {
  return shelves.flatMap(shelf => (shelf.games || []).filter(g => !g.away).map(game => ({ shelf, game })))
    .reduce((a, b) => (a && Date.parse(a.game.played) >= Date.parse(b.game.played) ? a : b), undefined)
}

const who = g => (g.as ? el('span', { className: 'as', css: { '--c': g.colour } }, icon(g.playing ? 'raise' : 'eye'), g.as) : '')
const upTo = g => `Session ${g.sessions}${g.between ? ', finished' : ''}`

export function card(g) {
  return el('article', { className: g.drawn ? 'saved drawn' : 'saved' },
    el('button', { className: 'on', 'data-resume': g.id },
      g.drawn ? el('img', { src: `menu/picture/place/${g.id}`, alt: '' }) : '',
      el('span', {}, el('b', {}, g.place || upTo(g)), el('small', {}, [g.hour, g.place && upTo(g), g.copy && 'a copy', `played ${when(g.played)}`].filter(Boolean).join(' · ')), who(g), g.said ? el('q', {}, g.said) : ''),
      icon('play')),
    el('details', {}, el('summary', {}, 'More'), ...more(g)))
}

function more(g) {
  const campaign = location.hash.split('/')[1]
  return [
    el('a', { className: 'button', href: `#c/${campaign}/next/${g.id}` }, icon('cog'), 'Change the settings, then continue'),
    ...(g.ends || []).map((end, i) => el('button', { className: 'button', 'data-session': i + 1, 'data-of': g.id }, icon('back'), el('span', {}, `Go back to the end of session ${i + 1}`, el('small', {}, ['Plays on from a copy', end.place].filter(Boolean).join(' · '))))),
    g.away ? el('button', { className: 'button', 'data-return': g.id }, icon('fold'), 'Bring it back') : el('button', { className: 'button', 'data-away': g.id }, icon('done'), 'Put it away'),
  ]
}
