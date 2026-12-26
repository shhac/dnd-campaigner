// A throw of the dice: whoever threw them, close up, and the dice tumbling to a
// stop. It says what they needed from the start, and how close it was at the end.
import { $, el, draw } from './dom.js'
import { now, world, route, moodOf, signed } from './reading.js'
import { picture } from './stage.js'

// Each die is an outline, its edges, and where the number goes and how big.
const solids = {
  4: ['M50 5 97 89H3Z', 'M50 5V36M97 89 74 77M3 89 26 77M50 36 74 77H26Z', 72, 27],
  6: ['M50 3 93 26V74L50 97 7 74V26Z', 'M16 30 50 12 84 30V70L50 88 16 70ZM50 3V12M93 26 84 30M93 74 84 70M50 97V88M7 74 16 70M7 26 16 30', 63, 38],
  8: ['M50 3 93 30V70L50 97 7 70V30Z', 'M50 3 93 70H7ZM50 97V70', 62, 30],
  10: ['M50 3 96 42V58L50 97 4 58V42Z', 'M50 3 78 57 50 73 22 57ZM78 57 96 50M22 57 4 50M50 73V97', 57, 32],
  12: ['M50 3 78 12 95 36V64L78 88 50 97 22 88 5 64V36L22 12Z', 'M50 19 80 41 68 76H32L20 41ZM50 19V3M80 41 95 36M68 76 78 88M32 76 22 88M20 41 5 36', 62, 34],
  20: ['M50 3 92 27V73L50 97 8 73V27Z', 'M50 17 81 70H19ZM50 3V17M92 27 50 17 8 27M92 73 81 70 92 27M8 73 19 70 8 27M50 97 19 70M50 97 81 70', 61, 28],
}

const turns = 9, between = 68 // milliseconds, so that they stop with the sound
let rolling, shown

function die(sides, n) {
  const [outline, edges, y, size] = solids[sides] || solids[10]
  const face = draw('text', { x: 50, y, 'font-size': n > 99 ? size * .75 : size, 'text-anchor': 'middle' }, String(n))
  return draw('svg', { viewBox: '0 0 100 100', class: 'die' }, draw('path', { d: outline }), draw('path', { class: 'edges', d: edges }), face)
}

// tumble shows other numbers first. Whoever would rather nothing moved is shown
// the throw as it ended.
function tumble(box, dice, r) {
  const faces = dice.map(d => d.querySelector('text'))
  const land = () => { faces.forEach((f, i) => { f.textContent = r.dice[i] }); box.classList.add('landed') }
  if (matchMedia('(prefers-reduced-motion:reduce)').matches) return land()
  let left = turns
  const turn = () => {
    if (!left--) { clearInterval(rolling); return land() }
    for (const f of faces) f.textContent = 1 + Math.floor(Math.random() * (r.sides || 20))
  }
  turn()
  rolling = setInterval(turn, between)
}

// why is what isn't plain from the dice: that a second one was thrown for luck,
// that something else counted towards it, or
// that the Game Master asked for something other than they'd chosen.
const why = r => [r.mode && `with ${r.mode}`, r.helped, r.asked && `not ${r.asked}: the Game Master’s choice`].filter(Boolean).join(', ')

const stamp = r => (r.sides === 20 && r.kept?.length === 1 ? { 20: 'Natural 20', 1: 'Natural 1' }[r.kept[0]] : '')

// needed is what the throw had to reach, on a scale of all it could have come to.
function needed(r) {
  const came = r.came ? el('p', { className: 'came' }, r.came) : ''
  if (r.untold) return el('div', { className: 'need' }, el('p', {}, 'Needs ???'))
  if (!r.need) return came && el('div', { className: 'need' }, came)
  const by = r.total - r.need
  const most = Math.max((r.sides || 20) + Math.max(r.modifier, 0), r.need, r.total)
  return el('div', { className: 'need ' + (r.made ? 'made' : 'missed'), css: { '--need': r.need / most, '--total': Math.max(r.total, 0) / most } },
    el('p', {}, `Needs ${r.need}`, el('b', {}, verdict(r, by))), el('div', { className: 'scale' }), came)
}

// verdict is how close it was. An attack with a 20 on the die hits whatever it
// needed, and one with a 1 never does.
function verdict({ made, attack }, by) {
  if (by === 0 && made) return attack ? 'Only just hits' : 'Only just!'
  if (!made !== by < 0) return made ? 'Hits anyway' : 'Misses anyway'
  if (attack) return made ? `Hits by ${by}` : `Misses by ${-by}`
  return made ? `Made it by ${by}` : `Missed by ${-by}`
}

export function dice(l) {
  const box = $('#dice'), r = l.roll
  if (r && shown === l) return // a turned phone draws the page again, but nobody threw again
  clearInterval(rolling)
  shown = r && l
  box.className = r ? 'on' : ''
  if (!r) return box.replaceChildren()
  const p = world().people.get(l.from), to = route(l), said = stamp(r)
  const spare = [...(r.kept || r.dice)]
  const thrown = r.dice.map(n => {
    const d = die(r.sides, n), i = spare.indexOf(n)
    if (i < 0) d.classList.add('lost')
    else spare.splice(i, 1)
    return d
  })
  box.style.setProperty('--c', p?.colour || now.game.style.ground)
  box.style.setProperty('--n', thrown.length + (r.modifier ? .8 : 0))
  box.style.setProperty('--longest', Math.max(...r.what.split(/\s+/).map(w => w.length))) // so that no word is split
  box.classList.toggle('faceless', !p?.head)
  box.replaceChildren(el('div', { className: 'band' }, el('div', { className: 'bar' }),
    p?.head ? el('div', { className: 'hero' }, el('img', { src: picture(p, moodOf(p)), alt: '', css: { '--hx': p.head.x, '--hy': p.head.top } })) : '',
    el('div', { className: 'out' },
      el('div', { className: 'what' + (r.what.length > 40 ? ' wordy' : r.what.length > 16 ? ' long' : '') }, r.what, why(r) ? el('small', {}, why(r)) : ''),
      el('div', { className: 'thrown' }, ...thrown, r.modifier ? el('span', {}, signed(r.modifier)) : ''),
      el('div', { className: 'total' }, String(r.total)), needed(r)),
    el('div', { className: 'tag' }, el('b', {}, l.fromName || ''), to ? el('span', {}, to) : ''),
    said ? el('div', { className: 'stamp' }, said) : ''))
  tumble(box, thrown, r)
}
