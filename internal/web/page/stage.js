// The people, and what they say and do.
import { portrait, initial } from './dress.js'
import { $, el, draw } from './dom.js'
import { icon } from './icons.js'
import { soak } from './weather.js'
import { late } from './moment.js'
import { now, world, current, colour, moodOf, kind, isPlate, pairs, risen, parts, range, words, route, thinker, answered, introduced } from './reading.js'

// Whoever has no picture is a plain shape with their initial.
const shapes = [
  { h: 1, d: 'M100 12c25 0 40 19 40 45 0 20-8 35-18 44 4 12 14 17 30 23 24 9 34 26 36 60l4 116H8l4-116c2-34 12-51 36-60 16-6 26-11 30-23-10-9-18-24-18-44 0-26 15-45 40-45Z' },
  { h: .93, d: 'M100 8c34 0 50 24 48 58-1 22 4 34 12 46 22 8 32 28 34 58l6 130H0l6-130c2-30 12-50 34-58 8-12 13-24 12-46-2-34 14-58 48-58Z' },
  { h: 1.04, d: 'M100 14c21 0 35 17 35 42 0 21-8 37-18 45 2 11 12 14 32 19 30 7 42 28 44 62l5 118H2l5-118c2-34 14-55 44-62 20-5 30-8 32-19-10-8-18-24-18-45 0-25 14-42 35-42Z' },
]
const pick = id => [...id].reduce((n, c) => (n * 31 + c.charCodeAt(0)) >>> 0, 7) % shapes.length
export const picture = (p, mood = 'neutral') => `art/${now.game.page}/${p.id}/${p.look}/${mood}`
export const dots = () => el('span', { className: 'dots' }, el('i'), el('i'), el('i'))

// face is a small square of someone's face.
export const face = p => portrait(p.name, p.head, p.head && picture(p))

function figure(p) {
  const s = p.head ? { h: 1 } : shapes[pick(p.id)]
  const art = p.head ? el('img', { src: picture(p, moodOf(p)), alt: '' }) : draw('svg', { viewBox: '0 0 200 300', preserveAspectRatio: 'xMidYMax meet' }, draw('path', { class: 'coat', d: s.d }), draw('text', { x: 100, y: 226 }, initial(p.name)))
  return el('button', { className: 'who', 'data-id': p.id, 'aria-label': p.name, css: { '--c': p.colour, '--h': s.h } }, el('span', { className: 'body' }, art), dots())
}

const figureOf = id => (id ? $('#people').querySelector(`[data-id="${id}"]`) : null)
const middle = e => (parseFloat(e.style.getPropertyValue('--x')) / 100) * innerWidth

// cast is who there is room for, those concerned first, and who is only named.
function cast(l) {
  const { order, people } = world(), most = Math.max(2, Math.min(6, Math.floor(innerWidth / 250)))
  const weight = id => (id === l.from ? 0 : l.aimed?.includes(id) ? 1 : people.get(id)?.party ? 2 : 3)
  const here = order.filter(id => people.has(id))
  const standing = new Set([...here].sort((a, b) => weight(a) - weight(b)).slice(0, most))
  return { standing: here.filter(id => standing.has(id)), rest: here.filter(id => !standing.has(id)) }
}

// ready is a picture that can be shown at once, or nothing if it can't be had.
async function ready(src) {
  const img = el('img', { src, alt: '' })
  return img.decode().then(() => img, () => null)
}

// backdrop shows where they are. The last place stays until the next is ready,
// and one fades into the other, so that nothing flashes.
export async function backdrop() {
  $('#stage').classList.toggle('past', current()?.kind === 'recap')
  const box = $('#place'), picture = world().stage.picture || ''
  if (box.dataset.picture === picture) return
  box.dataset.picture = picture
  const next = picture && (await ready(`place/${now.game.page}/${picture}`))
  if (box.dataset.picture !== picture) return // they have moved on since
  $('#stage').classList.toggle('drawn', !!next)
  const before = [...box.children]
  if (next) box.append(next)
  setTimeout(() => before.forEach(e => e.remove()), 1300)
}

// outdated is whether somebody is called something else now, or has only just
// been drawn.
const outdated = (e, p) => e.getAttribute('aria-label') !== p.name || !e.querySelector('img') !== !p.head

export function drawPeople(l) {
  const { people } = world(), { standing, rest } = cast(l), box = $('#people')
  for (const e of [...box.children]) if (!standing.includes(e.dataset.id) || outdated(e, people.get(e.dataset.id))) e.remove()
  const edge = innerWidth < 600 ? 28 : [50, 50, 32, 22, 15][standing.length] ?? 11
  standing.forEach((id, i) => {
    let e = figureOf(id)
    if (!e) box.append((e = figure(people.get(id))))
    const p = people.get(id), src = p.head && picture(p, moodOf(p)), img = e.querySelector('img')
    if (src && img.getAttribute('src') !== src) img.src = src
    soak(e, src, world().stage.wet?.[id])
    const x = standing.length === 1 ? 50 : edge + ((100 - 2 * edge) * i) / (standing.length - 1)
    e.style.setProperty('--x', x + '%')
    e.className = 'who'
    void e.offsetWidth // so the same movement can play again
    if (id === l.from && !l.roll && now.part === 0) e.classList.add(l.quiet ? 'quiet' : l.good ? 'healed' : l.kind)
    if (p.down || p.dead) e.classList.add('fallen')
    if (id === l.from) e.classList.add('on')
    else if (l.aimed?.includes(id)) e.classList.add('to')
    else if (l.deaf?.includes(id)) e.classList.add('deaf')
    if (l.aimed?.length) e.style.setProperty('--d', standing.indexOf(l.aimed[0]) < i ? -1 : 1)
  })
  $('#crowd').textContent = rest.length ? 'Also here: ' + rest.map(id => people.get(id).name).join(', ') : ''
}

export function drawThinking() {
  const who = thinker()
  for (const e of $('#people').children) e.classList.toggle('thinking', e.dataset.id === who)
  for (const e of $('#party').children) e.classList.toggle('thinking', e.dataset.id === who && !figureOf(who))
}

const caption = l => (l.kind === 'beat' ? 'The scene ends' : [l.fromName, l.how].filter(Boolean).join(l.kind === 'time' ? '\n' : ' '))
const because = l => (l.why ? el('small', {}, l.why) : '')

// alarm darkens the edges of everything for a moment, and is kept for somebody
// falling or dying.
export function alarm(l) {
  const stage = $('#stage')
  stage.classList.remove('alarm')
  if (!l.falls && !(l.kind === 'dying' && world().people.get(l.from)?.dead)) return
  void stage.offsetWidth
  stage.classList.add('alarm')
}

// song has notes at both ends in place of quotation marks.
function song(l) {
  const said = words(l, ...range(l))
  said.filter(w => w.className === 'sway').forEach((w, i) => w.style.setProperty('--i', i))
  return el('div', { className: 'body' }, icon('note'), ' ', ...said, ' ', icon('music'))
}
// reminder is what somebody's replying to, when others have spoken since.
const reminder = ({ from, fromName, text }) => el('div', { className: 'reminder', css: { '--w': colour(from) } }, el('span', {}, el('b', {}, fromName), ` “${text}”`))
const rising = () => el('div', { className: 'notes' }, ...['note', 'music', 'note'].map(n => icon(n)))

function bubble(l) {
  if (isPlate(l)) return el('div', { className: 'body' }, caption(l), because(l))
  if (l.changes) return el('div', { className: 'body' }, ...changed(pairs(l)))
  if (l.grown) return el('div', { className: 'body' }, ...become({ ...risen(l), name: '' }))
  const last = parts(l).length - 1, { quoted } = kind(l)
  if (l.sung) return song(l)
  const to = answered(l), who = introduced(l)
  const first = who ? el('div', { className: 'reminder whole', css: { '--w': colour(l.from) } }, el('span', {}, who)) : to ? reminder(to) : ''
  return el('div', { className: 'body' }, first, quoted && now.part === 0 ? '“' : '', ...words(l, ...range(l)), quoted && now.part === last ? '”' : '')
}

// withLate has a picture that wasn't ready in time go under a pause.
function withLate(l) {
  const body = bubble(l), picture = late(l)
  if (picture) body.append(picture)
  return body
}

// changed is each choice and what came of it. Its words go on to the next line
// like any others, so only the arrows lead back to where it happened.
export function changed(all) {
  const half = (text, n, className) => el('p', { className }, el('span', {}, ...words({ text })), n ? el('button', { 'data-reread': n, 'aria-label': 'Read it again', title: 'Read it again' }, '›') : '')
  return all.map(c => el('section', { className: 'pair' }, half(c.did, c.n, 'choice'), half(c.after, c.later, 'came')))
}

// become is what somebody has turned into: the numbers that matter most, how many
// others have gone up with them, and whatever they can do now.
const telling = 5
export function become({ name, changes, gains = [] }, most = telling) {
  const few = changes.length > most + 1 ? changes.slice(0, most) : changes, rest = changes.slice(few.length)
  const one = ({ what, from, to }) => el('li', {}, el('span', {}, what), el('b', {}, ...(from ? [el('small', {}, from), ' → '] : ['New: ']), to))
  return [
    few.length ? el('ul', { className: 'rises' }, ...few.map(one)) : '',
    rest.length ? el('p', { className: 'rest' }, `${rest.length} more numbers go up with ${few.length > 1 ? 'these' : 'this'}.`) : '',
    ...gains.map(g => el('p', { className: 'gain' }, g.name === name ? '' : el('b', {}, g.name + ' '), g.text)),
  ].filter(Boolean)
}

// settle puts the same bubble right again when the people under it have moved.
export function settle() {
  const l = current(), who = l && figureOf(l.from)
  $('#say').style.setProperty('--below', below() + 'px')
  if (l && !l.roll && isPlate(l)) level($('#say'))
  if (who && !l.roll && !isPlate(l) && !kind(l).boxed) place($('#say'), l, who)
}

const tail = 32
// below is where words that aren't over anybody's head go. The cog is in the way
// at the top of a small screen when the name of the place isn't there.
const below = () => Math.max(56, under($('#where')))
const under = e => e.offsetTop + e.offsetHeight + Math.min(34, innerHeight * .06)

export function say(l) {
  const box = $('#say'), count = parts(l).length, who = figureOf(l.from)
  $('#people').style.removeProperty('--tall')
  if (l.roll) return box.replaceChildren()
  const plate = isPlate(l), told = !plate && (kind(l).boxed || !who), how = route(l, true)
  box.className = [l.kind, l.quiet ? 'quiet' : '', l.sung ? 'sung' : '', plate ? 'plate' : told ? 'told' : ''].join(' ')
  box.style.setProperty('--c', colour(l.from))
  box.style.setProperty('--below', below() + 'px')
  box.replaceChildren(el('div', { className: now.part ? '' : told || l.quiet ? 'seep' : 'pop' },
    el('div', { className: 'tag' }, el('b', {}, l.fromName || ''), how ? el('span', {}, how) : ''), withLate(l), l.sung ? rising() : '', el('div', { className: 'tail' }),
    el('div', { className: 'under' }, l.skill ? el('b', {}, icon('try'), el('span', {}, l.skill)) : '', count > 1 ? el('span', {}, `${now.part + 1} of ${count}`) : '',
      l.kind === 'recap' ? el('button', { id: 'skip' }, 'Skip', icon('next')) : '')))
  if (plate) level(box)
  else if (!told) place(box, l, who)
}

// level keeps a caption between the name of the place and what's at the foot of
// the page, in smaller letters if it's a long one.
const longCaption = 60
function level(box) {
  box.classList.toggle('wordy', caption(current()).length > longCaption)
  const foot = innerHeight - parseFloat($('#stage').style.getPropertyValue('--floor')) || $('#foot').offsetTop
  const most = foot - 48 - below()
  box.style.setProperty('--at', Math.max(below(), Math.min(innerHeight * .36, below() + most - box.offsetHeight)) + 'px')
}

const smallest = 110
// clear is how high up a bubble has to be not to cover the face of whoever is
// under it. While the form for a turn takes up the page, people stand smaller if
// they have to.
function clear(who, highest) {
  const people = $('#people'), h = parseFloat(who.style.getPropertyValue('--h'))
  people.style.removeProperty('--tall')
  const over = () => { const tall = who.offsetHeight * h; return parseFloat(getComputedStyle(who).bottom) + Math.max(tall * 1.08, tall * 1.02 + tail) }
  const wanted = over()
  if (wanted <= highest || !$('#stage').style.getPropertyValue('--floor')) return wanted
  people.style.setProperty('--tall', Math.max(smallest, who.offsetHeight - (wanted - highest) / h) + 'px')
  return over()
}

// place puts a bubble over whoever it comes from, clear of what is at the top. A
// journal goes to one side where there's room, so that its writer's face can be seen.
function place(box, l, who) {
  const half = box.offsetWidth / 2, x = middle(who), aside = l.kind === 'journal' && innerWidth > 860
  const centre = aside ? x + (half + innerWidth * .11) * (x > innerWidth * .45 ? -1 : 1) : x
  const left = Math.min(innerWidth - half - 20, Math.max(half + 20, centre))
  const top = left - half < $('#where').offsetWidth ? under($('#where')) : left + half > innerWidth - 60 ? 70 : 40
  const highest = innerHeight - box.offsetHeight - top
  const bottom = aside ? innerHeight * .27 : Math.min(clear(who, highest), highest)
  box.style.setProperty('--bx', left + 'px')
  box.style.setProperty('--by', bottom + 'px')
  const point = Math.max(-half + 30, Math.min(half - 80, x - left - 20))
  box.style.setProperty('--t', point + 'px')
  box.classList.toggle('flip', point > 0) // so that the tail and what hangs beside it stay apart
}

// thread joins a whisper to whoever it was for.
export function thread(l) {
  const from = figureOf(l.from), to = l.quiet && from ? (l.aimed || []).map(figureOf).filter(e => e && e !== from) : []
  $('#thread').replaceChildren(...to.map(e => {
    const y = innerHeight - parseFloat(getComputedStyle(from).bottom) - from.offsetHeight * .6, a = middle(from), b = middle(e)
    return draw('path', { d: `M${a} ${y}Q${(a + b) / 2} ${y - 70} ${b} ${y}` })
  }))
}
