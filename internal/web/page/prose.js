// Turns a character's own pages, which are Markdown, into elements. It knows only
// what those pages use, and builds text, never markup.
import { el } from './dom.js'

const marks = /\*\*(.+?)\*\*|\*(.+?)\*|`(.+?)`/g

function inline(text) {
  const out = []
  let from = 0
  for (const m of text.matchAll(marks)) {
    out.push(text.slice(from, m.index), m[1] ? el('b', {}, m[1]) : el('em', {}, m[2] || m[3]))
    from = m.index + m[0].length
  }
  return [...out, text.slice(from)]
}

const cells = line => line.trim().replace(/^\||\|$/g, '').split('|').map(c => c.trim())
const kindOf = line => (/^#+ /.test(line) ? 'heading' : /^\s*(-{3,}|\*{3,}|_{3,})\s*$/.test(line) ? 'rule' : /^\s*([-*]|\d+\.) /.test(line) ? 'item' : /^\s*\|/.test(line) ? 'row' : line.trim() ? 'words' : '')

const build = {
  rule: () => [el('hr')],
  heading: lines => lines.map(l => el('h3', {}, ...inline(l.replace(/^#+ /, '')))),
  item: lines => [el('ul', { className: 'points' }, ...lines.map(l => el('li', {}, ...inline(l.replace(/^\s*([-*]|\d+\.) /, '')))))],
  row: lines => [el('table', {}, ...lines.filter(l => !/^[\s|:-]+$/.test(l)).map(l => el('tr', {}, ...cells(l).map(c => el('td', {}, ...inline(c))))))],
  words: lines => [el('p', {}, ...inline(lines.map(l => l.replace(/^> ?/, '')).join(' ')))],
}

export function prose(text) {
  const out = []
  let kind = '', lines = []
  const close = () => { if (kind) out.push(...build[kind](lines)); lines = [] }
  for (const line of text.split('\n')) {
    const next = kindOf(line)
    if (next !== kind) { close(); kind = next }
    lines.push(line)
  }
  close()
  return out
}
