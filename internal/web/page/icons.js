// Every picture that isn't of a person or a place.
import { draw } from './dom.js'

const dial = needle => ['M4.2 19.5a9 9 0 1 1 15.6 0', 'M12 14a1 1 0 1 0 0 2a1 1 0 1 0 0-2Z', needle]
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
  slow: dial('M11 14.4 7.8 12.6'),
  normal: dial('M12 13.800V10.2'),
  fast: dial('M13 14.400l3.2-1.8'),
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
