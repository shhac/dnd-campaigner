// How a campaign looks: its colours, its lettering, and how faces are cut from
// its pictures.
import { el } from './dom.js'

const typefaces = {
  poster: '"Barlow Condensed","Arial Narrow",sans-serif',
  plain: 'Figtree,system-ui,sans-serif',
  serif: 'Literata,Georgia,serif',
  typewriter: 'Bitter,Georgia,serif',
}

export function dress(s, on = document.documentElement) {
  const { sky, ground, ink, paper, hush, slant, ragged, dots } = s
  for (const [k, v] of Object.entries({ sky, ground, ink, paper, hush, slant, ragged, dots, move: s.movement, head: typefaces[s.heading], read: typefaces[s.reading] })) on.style.setProperty('--' + k, v)
}

// portrait is a small square of the face in a picture, or a letter without one.
export function portrait(name, head, picture) {
  if (!head) return el('span', { className: 'face' }, initial(name))
  const zoom = 3.1, x = ((.5 - head.x * zoom) / (1 - zoom)) * 100, y = Math.max(0, head.top - .03) * 150
  return el('span', { className: 'face drawn' }, el('i', { css: { 'background-image': `url("${picture}")`, 'background-position': `${x}% ${y}%` } }))
}

export const initial = name => ([...name.replace(/^(the|a|an) /i, '')][0] || '?').toUpperCase()
