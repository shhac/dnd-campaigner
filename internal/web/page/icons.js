// Every picture that isn't of a person or a place.
import { draw } from './dom.js'

const dial = needle => ['M4.2 19.5a9 9 0 1 1 15.6 0', 'M12 14a1 1 0 1 0 0 2a1 1 0 1 0 0-2Z', needle]
const notes = ['M9 17.500V5.500l10-2v12', 'M9 17.500a2.7 2.3 0 1 1-5.400 0a2.7 2.3 0 1 1 5.400 0Z', 'M19 15.500a2.7 2.3 0 1 1-5.400 0a2.7 2.3 0 1 1 5.400 0Z']
const speaker = ['M4 9.5v5h3.5L12 18.5v-13L7.5 9.5Z']

function teeth(count) {
  const at = (turn, r) => `${(12 + Math.sin(turn) * r).toFixed(2)} ${(12 - Math.cos(turn) * r).toFixed(2)}`
  const step = (2 * Math.PI) / count
  return 'M' + Array.from({ length: count }, (_, i) => [[-.3, 7.4], [-.19, 10.3], [.19, 10.3], [.3, 7.4]].map(([part, r]) => at((i + part) * step, r)).join('L')).join('L') + 'Z'
}

const icons = {
  back: ['M15.5 5 7.5 12l8 7Z'],
  next: ['M8.5 5l8 7-8 7Z'],
  play: ['M7 4.5v15l12-7.5Z'],
  pause: ['M8 5v14', 'M16 5v14'],
  story: ['M12 6.5C10 4.8 7 4.3 3.5 4.5v13.6c3.5-.2 6.5.3 8.5 1.9 2-1.6 5-2.1 8.5-1.900V4.500C17 4.3 14 4.8 12 6.500Z', 'M12 6.500V20'],
  cog: ['M12 9a3 3 0 1 0 0 6a3 3 0 1 0 0-6Z', teeth(8)],
  close: ['M5.5 5.500l13 13', 'M18.5 5.500l-13 13'],
  eye: ['M2.5 12C5 7.5 8.3 5.5 12 5.500s7 2 9.5 6.500C19 16.5 15.7 18.5 12 18.500S5 16.5 2.5 12Z', 'M12 9a3 3 0 1 0 0 6a3 3 0 1 0 0-6Z'],
  everyone: ['M8.5 5a3.2 3.2 0 1 0 0 6.400a3.2 3.2 0 1 0 0-6.400Z', 'M2.5 19.500c0-3.8 2.4-5.8 6-5.800s6 2 6 5.8', 'M15.5 5.300a3.2 3.2 0 0 1 0 5.9', 'M17.3 14c2.6.6 4.2 2.5 4.2 5.5'],
  sheet: ['M5 3.500h14v17H5Z', 'M12 6.800a2.3 2.3 0 1 0 0 4.600a2.3 2.3 0 1 0 0-4.600Z', 'M8.5 17c0-2.3 1.4-3.5 3.5-3.500s3.5 1.2 3.5 3.5'],
  secrets: ['M6 10.500h12v9.500H6Z', 'M8.5 10.500V8a3.5 3.5 0 0 1 7 0v2.5', 'M12 14v2.5'],
  loud: [...speaker, 'M15.5 9a4.2 4.2 0 0 1 0 6', 'M18 6.500a8 8 0 0 1 0 11'],
  silent: [...speaker, 'M16 9.500l5 5', 'M21 9.500l-5 5'],
  music: notes,
  note: ['M9.5 18V4c.6 3.200 5.500 3.600 5.500 8', 'M9.500 18a3 2.500 0 1 1-6 0a3 2.500 0 1 1 6 0Z'],
  nomusic: [...notes, 'M3 3l18 18'],
  slow: dial('M11 14.4 7.8 12.6'),
  normal: dial('M12 13.800V10.2'),
  fast: dial('M13 14.400l3.2-1.8'),
  say: ['M4 5h16v11h-9l-4.5 4V16H4Z'],
  act: ['M13 3 5.500 13.500H11L10 21l8-11h-6Z'],
  try: ['M12 2.800l8 4.600v9.200l-8 4.600-8-4.600V7.400Z', 'M12 7.500l4.500 7.500h-9Z'],
  torn: ['M12 21v-7', 'M12 14C12 9.500 5.500 10 5.500 4.500', 'M12 14c0-4.500 6.500-4 6.500-9.500', 'M3 7l2.500-2.700L8 7', 'M16 7l2.500-2.700L21 7'],
  wear: ['M9 4 3.500 7l1.700 4L8 10v10h8V10l2.800 1 1.700-4L15 4a3 3 0 0 1-6 0Z'],
  nudge: ['M4 12h12', 'M11 6.500l5.500 5.500-5.500 5.500', 'M20 5v14'],
  raise: ['M8 12.500V6a1.500 1.500 0 0 1 3 0v5V4.500a1.500 1.500 0 0 1 3 0V11V6a1.500 1.500 0 0 1 3 0v8.500a6 6 0 0 1-6 6c-3 0-4.500-1.500-6-4l-2-3.500a1.500 1.500 0 0 1 2.600-1.500Z'],
  out: ['M13 4H5v16h8', 'M10 12h10.500', 'M16.500 8l4 4-4 4'],
  send: ['M4 12 20 4.500 15.500 20l-4-6.500Z', 'M11.500 13.500 20 4.500'],
  done: ['M4.500 12.500l5 5L19.500 7'],
  fold: ['M5 9l7 7 7-7'],
  unseen: ['M2.500 12C5 7.500 8.300 5.500 12 5.500s7 2 9.500 6.500C19 16.500 15.700 18.500 12 18.500S5 16.500 2.500 12Z', 'M4.500 19.500l15-15'],
  wait: ['M5 5v14l9-7z', 'M18.5 5v14'],
  free: ['M12 12c-2.2-3-3.8-4-5.6-4a4 4 0 0 0 0 8c1.8 0 3.4-1 5.6-4s3.8-4 5.6-4a4 4 0 0 1 0 8c-1.8 0-3.4-1-5.6-4Z'],
}

export const icon = name => draw('svg', { viewBox: '0 0 24 24', class: 'icon', 'aria-hidden': 'true' }, ...icons[name].map(d => draw('path', { d })))

// label makes a button a picture, and says what it does to anybody who can't see it.
export function label(b, name, says) {
  b.replaceChildren(icon(name))
  b.setAttribute('aria-label', says)
  b.title = says
  return b
}
