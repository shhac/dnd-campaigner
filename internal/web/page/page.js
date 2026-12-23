// The page draws what the server sends for one viewer and reports how far they
// have read. It decides nothing about who may know what.
const $ = s => document.querySelector(s)
const type = {
  poster: '"Avenir Next Condensed","DIN Condensed","Arial Narrow",sans-serif',
  plain: '"Avenir Next","Segoe UI",system-ui,sans-serif',
  serif: '"Iowan Old Style",Charter,Georgia,serif',
  typewriter: '"American Typewriter","Courier Prime",Courier,monospace',
}
const perMinute = { slow: 150, normal: 215, fast: 320, free: 215 }
// A long line is told a few sentences at a time.
const room = { narration: 300, prompt: 300, enter: 300, ruling: 300, note: 300, action: 230, attempt: 230, inner: 230, speech: 175 }
const boxed = ['narration', 'prompt', 'enter', 'ruling', 'note']
const plates = ['move', 'session', 'beat', 'exit']
const labels = { journal: 'journal', inner: 'a private roll', note: 'a private note', ruling: 'ruling' }

let game, lines = [], live = {}, at = 0, part = 0, waiting = false, speed = localStorage.speed || 'normal'
let source, timer, read = 0

function el(tag, options = {}, ...children) {
  const { css = {}, ...rest } = options
  const e = document.createElement(tag)
  for (const [k, v] of Object.entries(rest)) k in e ? (e[k] = v) : e.setAttribute(k, v)
  for (const [k, v] of Object.entries(css)) e.style.setProperty(k, v)
  e.append(...children.filter(c => c !== undefined && c !== ''))
  return e
}
function draw(tag, attributes, ...children) {
  const e = document.createElementNS('http://www.w3.org/2000/svg', tag)
  for (const [k, v] of Object.entries(attributes)) e.setAttribute(k, v)
  e.append(...children)
  return e
}

// ---- what the viewer knows by a given line ----

let known = { upTo: 0 }
function world() {
  if (!known.people || known.upTo > at + 1) known = { upTo: 0, people: new Map(), stage: { place: '', people: [] }, order: [], scene: 1 }
  for (; known.upTo <= at && known.upTo < lines.length; known.upTo++) {
    const l = lines[known.upTo]
    for (const p of l.met || []) known.people.set(p.id, p)
    if (l.stage) {
      known.stage = l.stage
      const here = l.stage.people
      known.order = [...known.order.filter(id => here.includes(id)), ...here.filter(id => !known.order.includes(id))]
    }
    if (l.quiet && l.aimed?.length) known.order = beside(known.order, l.from, l.aimed[0])
    if (l.kind === 'session') known.scene = 1
    if (l.scene) known.scene = l.scene + 1
  }
  return known
}
// Nobody has a place of their own. People stand as they turned up, and somebody
// with a quiet word to say goes over to say it.
function beside(order, who, other) {
  const from = order.indexOf(who), to = order.indexOf(other)
  if (from < 0 || to < 0 || Math.abs(from - to) === 1) return order
  const rest = order.filter(id => id !== who)
  rest.splice(rest.indexOf(other) + (from > to ? 1 : 0), 0, who)
  return rest
}
const colour = id => world().people.get(id)?.colour || game.eyes.find(p => p.id === id)?.colour || game.theme.paper

// ---- words ----

const plain = l => (l.text || []).map(s => s.t).join('')
const sentences = new Intl.Segmenter('en', { granularity: 'sentence' })
function breaks(text, size) {
  const ends = []
  let from = 0, to = 0
  for (const { segment, index } of sentences.segment(text)) {
    if (to > from && index + segment.trimEnd().length - from > size) { ends.push(to); from = to }
    to = index + segment.length
    while (to - from > size * 1.7) { // one very long sentence
      const cut = Math.max(text.lastIndexOf(', ', from + size), text.lastIndexOf('; ', from + size)) + 2
      from = cut > from + size / 2 ? cut : text.lastIndexOf(' ', from + size) + 1 || from + size
      ends.push(from)
    }
  }
  return [...ends, text.length]
}
const parts = l => (room[l.kind] && plain(l) ? breaks(plain(l), room[l.kind]) : [plain(l).length])
function words(l, from = 0, to = Infinity) {
  const out = []
  let i = 0
  for (const s of l.text || []) {
    const t = s.t.slice(Math.max(0, from - i), Math.max(0, to - i))
    i += s.t.length
    if (!t) continue
    const inner = s.p ? el('span', { className: 'nm', css: { '--n': colour(s.p) } }, t) : t
    out.push(s.w ? el('em', { className: 'written' }, inner) : inner)
  }
  return out
}
function route(l) {
  if (labels[l.kind]) return labels[l.kind]
  return (l.how || '').replace(/^to /, '→ ') + (l.quiet ? ', quietly' : '')
}

// ---- the stage ----

const shapes = [
  { h: 1, d: 'M100 12c25 0 40 19 40 45 0 20-8 35-18 44 4 12 14 17 30 23 24 9 34 26 36 60l4 116H8l4-116c2-34 12-51 36-60 16-6 26-11 30-23-10-9-18-24-18-44 0-26 15-45 40-45Z' },
  { h: .93, d: 'M100 8c34 0 50 24 48 58-1 22 4 34 12 46 22 8 32 28 34 58l6 130H0l6-130c2-30 12-50 34-58 8-12 13-24 12-46-2-34 14-58 48-58Z' },
  { h: 1.04, d: 'M100 14c21 0 35 17 35 42 0 21-8 37-18 45 2 11 12 14 32 19 30 7 42 28 44 62l5 118H2l5-118c2-34 14-55 44-62 20-5 30-8 32-19-10-8-18-24-18-45 0-25 14-42 35-42Z' },
]
const pick = id => [...id].reduce((n, c) => (n * 31 + c.charCodeAt(0)) >>> 0, 7) % shapes.length
const initial = name => ([...name.replace(/^(the|a|an) /i, '')][0] || '?').toUpperCase()
const dots = () => el('span', { className: 'dots' }, el('i'), el('i'), el('i'))

const picture = (p, mood = 'neutral') => `art/${game.page}/${p.id}/${mood}`
// A small square of someone's face, or their initial if nobody has drawn them.
function face(p) {
  if (!p.head) return el('span', { className: 'face' }, initial(p.name))
  const zoom = 3.1, x = ((.5 - p.head.x * zoom) / (1 - zoom)) * 100
  return el('span', { className: 'face drawn' }, el('i', { css: { 'background-image': `url("${picture(p)}")`, 'background-position': `${x}% ${p.head.top * 30}%` } }))
}

function figure(p) {
  const s = p.head ? { h: 1 } : shapes[pick(p.id)]
  const art = p.head ? el('img', { src: picture(p), alt: '' }) : draw('svg', { viewBox: '0 0 200 300', preserveAspectRatio: 'xMidYMax meet' }, draw('path', { class: 'coat', d: s.d }), draw('text', { x: 100, y: 226 }, initial(p.name)))
  const e = el('button', { className: 'who', css: { '--c': p.colour, '--h': s.h } }, el('span', { className: 'body' }, art), dots())
  e.dataset.id = p.id
  e.setAttribute('aria-label', p.name)
  return e
}

function cast(l) {
  const { order, people } = world(), most = Math.max(2, Math.min(6, Math.floor(innerWidth / 260)))
  const weight = id => (id === l.from ? 0 : l.aimed?.includes(id) ? 1 : people.get(id)?.party ? 2 : 3)
  const here = order.filter(id => people.has(id))
  const standing = new Set([...here].sort((a, b) => weight(a) - weight(b)).slice(0, most))
  return { standing: here.filter(id => standing.has(id)), rest: here.filter(id => !standing.has(id)) }
}

function drawPeople(l) {
  const { people } = world(), { standing, rest } = cast(l), box = $('#people')
  for (const e of [...box.children]) if (!standing.includes(e.dataset.id) || e.getAttribute('aria-label') !== people.get(e.dataset.id).name) e.remove()
  const edge = innerWidth < 600 ? 38 : [50, 50, 32, 22, 15][standing.length] ?? 11
  standing.forEach((id, i) => {
    let e = box.querySelector(`[data-id="${id}"]`)
    if (!e) box.append((e = figure(people.get(id))))
    const x = standing.length === 1 ? 50 : edge + ((100 - 2 * edge) * i) / (standing.length - 1)
    e.style.setProperty('--x', x + '%')
    e.className = 'who'
    void e.offsetWidth // so the same movement can play again
    if (id === l.from && !l.roll && part === 0) e.classList.add(l.quiet ? 'quiet' : l.kind)
    if (id === l.from) e.classList.add('on')
    else if (l.aimed?.includes(id)) e.classList.add('to')
    else if (l.deaf?.includes(id)) e.classList.add('deaf')
    if (l.aimed?.length) e.style.setProperty('--d', standing.indexOf(l.aimed[0]) < i ? -1 : 1)
    e.classList.toggle('thinking', thinker() === id)
  })
  $('#crowd').textContent = rest.length ? 'Also here: ' + rest.map(id => people.get(id).name).join(', ') : ''
}
const figureOf = id => (id ? $('#people').querySelector(`[data-id="${id}"]`) : null)
const middle = e => (parseFloat(e.style.getPropertyValue('--x')) / 100) * innerWidth

// Whoever is thinking is working on what comes next, so it's shown only to
// somebody who has caught up.
const caughtUp = () => at === lines.length - 1 && part === parts(lines[at]).length - 1
const thinker = () => (caughtUp() ? live.thinking : '')

function say(l) {
  const box = $('#say'), ends = parts(l), who = figureOf(l.from)
  if (l.roll) return box.replaceChildren()
  const under = e => e.offsetTop + e.offsetHeight + 34, below = Math.max(under($('#where')), under($('#eyes')))
  box.style.setProperty('--below', below + 'px')
  const plate = plates.includes(l.kind) && !l.text?.length, told = boxed.includes(l.kind) || (l.kind === 'beat' && !plate)
  box.className = [l.kind, l.quiet ? 'quiet' : '', plate ? 'plate' : told || !who ? 'told' : ''].join(' ')
  box.style.setProperty('--c', colour(l.from))
  const body = el('div', { className: 'body' })
  if (plate) body.append(l.kind === 'beat' ? 'The scene ends' : [l.fromName, l.how].filter(Boolean).filter((x, i) => l.kind !== 'session' || i || x !== 'Game Master').join(' '))
  else {
    const quote = l.kind === 'speech'
    body.append(...[quote && part === 0 ? '“' : '', ...words(l, ends[part - 1] || 0, ends[part]), quote && part === ends.length - 1 ? '”' : ''].filter(Boolean))
  }
  const how = route(l)
  box.replaceChildren(el('div', { className: part ? '' : told || l.quiet ? 'seep' : 'pop' },
    el('div', { className: 'tag' }, el('b', {}, l.fromName || ''), how ? el('span', {}, how) : ''), body, el('div', { className: 'tail' }),
    ends.length > 1 ? el('div', { className: 'more' }, `${part + 1} of ${ends.length}`) : ''))
  if (!who || told || plate) return
  const half = box.offsetWidth / 2, x = middle(who), wide = innerWidth > 860
  const beside = l.kind === 'journal' && wide ? (x > innerWidth * .45 ? x - half - innerWidth * .11 : x + half + innerWidth * .11) : x
  const left = Math.min(innerWidth - half - 20, Math.max(half + 20, beside))
  const above = parseFloat(getComputedStyle(who).bottom) + who.offsetHeight * 1.08 * parseFloat(who.style.getPropertyValue('--h'))
  box.style.setProperty('--bx', left + 'px')
  box.style.setProperty('--t', Math.max(-half + 30, Math.min(half - 80, x - left - 20)) + 'px')
  box.style.setProperty('--by', (l.kind === 'journal' ? innerHeight * .27 : Math.min(above, innerHeight - box.offsetHeight - (left - half < $('#where').offsetWidth ? below : under($('#eyes'))))) + 'px')
}

function thread(l) {
  const from = figureOf(l.from), to = l.quiet && from ? (l.aimed || []).map(figureOf).filter(e => e && e !== from) : []
  $('#thread').replaceChildren(...to.map(e => {
    const y = innerHeight - parseFloat(getComputedStyle(from).bottom) - from.offsetHeight * .6, a = middle(from), b = middle(e)
    return draw('path', { d: `M${a} ${y}Q${(a + b) / 2} ${y - 70} ${b} ${y}` })
  }))
}

function dice(l) {
  const box = $('#dice'), r = l.roll
  box.classList.toggle('on', !!r)
  if (!r) return box.replaceChildren()
  box.style.setProperty('--c', world().people.get(l.from)?.colour || game.theme.ground)
  const spare = [...(r.kept || r.dice)]
  const thrown = r.dice.map(n => {
    const i = spare.indexOf(n), kept = i >= 0
    if (kept) spare.splice(i, 1)
    return el('span', { className: `die d${r.sides}${kept ? '' : ' lost'}` }, String(n))
  })
  const plus = r.modifier ? el('span', {}, r.modifier > 0 ? '+' + r.modifier : '−' + -r.modifier) : ''
  box.replaceChildren(el('div', { className: 'bar' }), el('div', { className: 'out' },
    el('div', { className: 'sum' }, el('span', {}, `${l.fromName}: ${r.what}`), el('div', {}, ...thrown, plus), route(l) ? el('small', {}, route(l)) : ''),
    el('div', { className: 'total' }, String(r.total))))
}

function party(l) {
  const { people, order } = world(), box = $('#party')
  const here = order.map(id => people.get(id)).filter(p => p?.party)
  const away = game.eyes.map(p => people.get(p.id)).filter(p => p && !order.includes(p.id))
  const shown = [...here, ...away]
  box.classList.toggle('many', shown.length > 5)
  box.replaceChildren(...shown.map(p => {
    const n = p.numbers, facts = n ? [`HP ${n.hitPoints}`, `AC ${n.armour.replace(/ \(.*/, '')}`, n.class?.replace(/ \(.*/, '')].filter(Boolean).join('  ') : ''
    const gone = away.includes(p)
    const e = el('button', { className: 'card', css: { '--c': p.colour } }, gone ? '' : face(p), el('span', { className: 'is' }, el('b', {}, p.name), gone || facts ? el('small', {}, gone ? '???' : facts) : ''), dots())
    e.dataset.id = p.id
    if (p.id === l.from) e.classList.add('live')
    if (l.deaf?.includes(p.id)) e.classList.add('unseen')
    if (gone) e.classList.add('away')
    if (thinker() === p.id && !figureOf(p.id)) e.classList.add('thinking')
    return e
  }))
}

function status() {
  const s = $('#status'), name = id => (id === 'gm' ? 'The Game Master' : world().people.get(id)?.name || 'Someone')
  const last = at === lines.length - 1
  s.classList.toggle('stop', live.paused || source.readyState !== EventSource.OPEN)
  s.textContent = source.readyState === EventSource.CLOSED || lost ? 'The game isn’t answering. It may have been stopped in the terminal.'
    : live.paused ? (live.over ? 'Paused.' : 'Paused. The table waits for you.')
    : last && live.over ? 'That’s all of it, for now.'
    : last && thinker() ? `${name(thinker())} is thinking`
    : last && live.held && !waiting && speed === 'wait' ? 'Press ▶ when you’re ready.' : ''
  $('#play').textContent = live.paused ? 'Play' : 'Pause'
}

function story() {
  const box = $('#log')
  if (!box.classList.contains('open')) return
  const eyes = game.eyes.find(p => p.id === game.as)
  box.replaceChildren(shut(), el('h2', {}, 'Story so far'), eyes ? `Only what ${eyes.name} knows` : '', ...lines.slice(0, at + 1).map((l, i) => {
    const text = l.roll ? `${l.roll.what}: ${l.roll.dice.join(', ')}, total ${l.roll.total}` : words(l), quote = l.kind === 'speech'
    const e = el('button', { className: 'entry' + (i === at ? ' now' : ''), css: { '--c': colour(l.from) } },
      el('h3', {}, el('b', {}, l.kind === 'session' || l.kind === 'beat' ? '' : l.fromName || ''), ' ' + (l.kind === 'beat' ? 'The scene ends' : route(l))),
      el('span', { className: ['action', 'attempt', 'journal', 'inner'].includes(l.kind) ? 'did' : '' }, quote ? '“' : '', ...[text].flat(), quote ? '”' : ''))
    e.dataset.line = i
    return e
  }))
  box.scrollTop = box.scrollHeight
}
const shut = () => el('button', { className: 'x' }, 'Close')

function sheet(id) {
  const p = world().people.get(id), n = p?.numbers, box = $('#sheet'), signed = v => (v < 0 ? '−' + -v : '+' + v)
  if (!p) return
  box.style.setProperty('--c', p.colour)
  const fact = (v, name) => (v ? el('span', {}, el('b', {}, v), name) : '')
  box.replaceChildren(shut(), el('h2', {}, p.name), ...(n ? [
    el('div', { className: 'big' }, fact(n.class, 'class'), fact(n.level, 'level'), fact(n.hitPoints, 'hit points'), fact(n.armour, 'armour class')),
    el('dl', {}, ...['STR', 'DEX', 'CON', 'INT', 'WIS', 'CHA'].map(a => el('div', {}, el('dt', {}, a), el('dd', {}, signed(n.abilities[a] ?? 0))))),
    ...(n.skills ? [el('h3', {}, 'Good at'), el('ul', {}, ...Object.entries(n.skills).sort((a, b) => b[1] - a[1]).map(([k, v]) => el('li', {}, el('span', {}, k), el('b', {}, signed(v)))))] : []),
  ] : []), p.looks ? el('h3', {}, 'What people see') : '', p.looks ? el('p', {}, p.looks) : '')
  box.classList.add('open')
}

function render() {
  clearTimeout(timer)
  const l = lines[at]
  if (!l) { status(); return }
  const w = world(), place = w.stage.place
  $('#spot').textContent = place ? place[0].toUpperCase() + place.slice(1) : game.title
  $('#when').textContent = (place ? game.title : '') + (game.as || !place ? '' : `, scene ${Math.min(w.scene, game.scenes)} of ${game.scenes}`)
  drawPeople(l); say(l); thread(l); dice(l); party(l); status(); story()
  if (!live.paused && speed !== 'wait' && !waiting && !document.hidden) timer = setTimeout(onward, dwell(l))
}
function dwell(l) {
  if (l.roll) return 3800
  if (plates.includes(l.kind) && !l.text?.length) return 2200
  const ends = parts(l), shown = plain(l).slice(ends[part - 1] || 0, ends[part])
  return 1100 + (shown.split(/\s+/).length / perMinute[speed]) * 60000
}

// ---- moving through it ----

function post(what, body) {
  fetch(what, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ page: game.page, ...body }) }).catch(() => {})
}
function onward() {
  const l = lines[at]
  if (!l) return
  if (part < parts(l).length - 1) { part++; return render() }
  if (l.n > read) post('read', { n: (read = l.n) })
  if (at < lines.length - 1) { at++; part = 0; waiting = false } else waiting = true
  render()
}
function backward() {
  waiting = false
  if (part > 0) part--
  else if (at > 0) { at--; part = parts(lines[at]).length - 1 }
  render()
}
function pause(on) { live.paused = on; waiting &&= at === lines.length - 1; post('pace', { paused: on }); render() }
function pace(v) {
  speed = localStorage.speed = v
  if (live.free !== (v === 'free')) post('pace', { free: v === 'free' })
  render()
}

let lost = false
function open(as, secret) {
  const before = source, query = new URLSearchParams()
  if (as) query.set('as', as)
  else if (secret) query.set('private', '')
  if (game && lines[at]) { query.set('was', game.page); query.set('line', lines[at].n) }
  source = new EventSource('events?' + query)
  source.addEventListener('hello', e => {
    before?.close()
    const again = game && game.as === as && lines.length
    game = JSON.parse(e.data); live = game.live; lost = false; known = { upTo: 0 }
    const was = again ? at : -1
    lines = game.lines
    at = Math.max(0, was >= 0 ? Math.min(was, lines.length - 1) : Math.min(game.at, lines.length - 1))
    waiting = game.at >= lines.length && !live.over
    part = 0; read = 0
    $('#people').replaceChildren()
    dress(); render()
    if ((speed === 'free') !== live.free) post('pace', { free: speed === 'free' })
  })
  source.addEventListener('lines', e => {
    const none = !lines.length
    lines.push(...JSON.parse(e.data))
    if (waiting && !none) { waiting = false; at++; part = 0 }
    if (none) { at = 0; part = 0; waiting = false }
    known.upTo > lines.length && (known = { upTo: 0 })
    render()
  })
  source.addEventListener('live', e => {
    const before = live
    live = JSON.parse(e.data)
    if (before.paused !== live.paused) return render()
    drawThinking(); status()
  })
  source.onerror = () => { lost = true; clearTimeout(timer); status() }
}
function drawThinking() {
  for (const e of $('#people').children) e.classList.toggle('thinking', e.dataset.id === thinker())
  for (const e of $('#party').children) e.classList.toggle('thinking', e.dataset.id === thinker() && !figureOf(e.dataset.id))
}

function dress() {
  const t = game.theme, root = document.documentElement.style
  for (const [k, v] of Object.entries({ sky: t.sky, ground: t.ground, ink: t.ink, paper: t.paper, hush: t.hush, slant: t.slant, ragged: t.ragged, move: t.movement, dots: t.dots, head: type[t.heading], read: type[t.reading] })) root.setProperty('--' + k, v)
  document.title = game.title
  $('#speed select').value = speed
  const eye = (id, name, c, on) => { const b = el('button', { css: c ? { '--c': c } : {} }, el('i', {}, name)); b.setAttribute('aria-pressed', on); b.dataset.eyes = id; return b }
  const secret = el('button', {}, el('i', {}, 'Secrets'))
  secret.id = 'secret'; secret.setAttribute('aria-pressed', game.private)
  $('#eyes').replaceChildren(eye('', 'Everyone', '', !game.as), ...game.eyes.map(p => eye(p.id, p.name, p.colour, p.id === game.as)), ...(game.as ? [] : [secret]))
}

// ---- hands ----

const close = () => document.querySelectorAll('.open').forEach(x => x.classList.remove('open'))
document.addEventListener('click', e => {
  const b = e.target.closest('button')
  if (!b) return
  if (b.classList.contains('x')) return close()
  if (b.classList.contains('who') || b.classList.contains('card')) return sheet(b.dataset.id)
  if ('eyes' in b.dataset) return open(b.dataset.eyes)
  if (b.dataset.line) { at = +b.dataset.line; part = 0; waiting = false; return live.paused ? render() : pause(true) }
  if (b.id === 'secret') return open('', !game.private)
  if (b.id === 'next') return onward()
  if (b.id === 'back') { backward(); return live.paused || speed === 'wait' ? undefined : pause(true) }
  if (b.id === 'play') return pause(!live.paused)
  if (b.id === 'story') { $('#log').classList.toggle('open'); story() }
})
$('#speed select').addEventListener('change', e => { pace(e.target.value); e.target.blur() })
addEventListener('keydown', e => {
  if (e.key === 'Escape') return close()
  if (e.target.matches('input,textarea,select') || e.metaKey || e.ctrlKey || e.altKey) return
  if (e.key === 'ArrowRight') onward()
  else if (e.key === 'ArrowLeft') $('#back').click()
  else if (e.key === ' ' && e.target.tagName !== 'BUTTON') { e.preventDefault(); $('#play').click() }
  else if (/^[1-9]$/.test(e.key)) $('#party').children[e.key - 1]?.click()
})
addEventListener('resize', () => lines.length && render())
document.addEventListener('visibilitychange', () => lines.length && render())
open('', false)
