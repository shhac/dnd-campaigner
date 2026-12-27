// The page draws what the server sends for one viewer and reports how far they
// have read. It decides nothing about who may know what.
import { $ } from './dom.js'
import { now, world, forget, current, shown, finished, caughtUp, lastPart, isPlate, wordsShown, playing, member } from './reading.js'
import { backdrop, drawPeople, drawThinking, say, thread, alarm } from './stage.js'
import { dice } from './dice.js'
import { fall, patter, show, weather } from './weather.js'
import { ahead, where, party, status, sheet, choices, raising, going } from './panels.js'
import { book, openBook, reread, unfold } from './book.js'
import { label } from './icons.js'
import { controls, menu, toggle } from './options.js'
import { sound, play, mute, turn, wake } from './sound.js'
import { music, score, feeling, hush, turnMusic } from './music.js'
import { post } from './post.js'
import { hand, nudge, relent, drop, take, question, stopped } from './hand.js'
import { start, ask, refused } from './start.js'
import { ending, leave as leaveGame, again as playOn, leaving } from './ending.js'
import { dress } from './dress.js'
import { begin as unseen, fetchPictures, due, reveal, picture, late, onShow, leave } from './moment.js'

const perMinute = { slow: 150, normal: 215, fast: 320, free: 215 }

let source // the view being opened, or the one on show once it has answered
let showing // the one whose lines are on the page
let timer
const tooSoon = 400 // milliseconds in which a press was meant for the words before
let turned = -tooSoon // when the page last moved on without being pressed
let told = 0 // the last line the server has been told is read

function render() {
  const l = current()
  if (l) { where(); backdrop(); outside(); drawPeople(l); say(l); alarm(l); thread(l); dice(l); party(l); book(); accompany() }
  carryOn()
}

// carryOn sets the reading clock going, without drawing the line again: that
// would replay its movement, and look as if something had happened.
function carryOn() {
  clearTimeout(timer)
  drawThinking()
  hand()
  start()
  ending()
  status()
  light(!now.live.paused && !now.lost && !document.hidden && !(now.live.over && finished()))
  if (now.live.paused || now.speed === 'wait' || now.lost || document.hidden) return
  if (onShow() ? onShow() === 'asked' : finished()) return
  timer = setTimeout(byItself, onShow() ? 6500 : dwell(current()))
}

function dwell(l) {
  if (l.roll) return 3800 + (l.roll.came ? 1000 + (l.roll.came.split(' ').length / perMinute[now.speed]) * 60000 : 0)
  if (isPlate(l)) return (l.why || l.falls ? 3200 : 2200) + (late(l) ? 3000 : 0)
  if (playing() && l.from === now.game.as) return 1200 // they wrote it themselves
  return 1100 + (wordsShown(l) / perMinute[now.speed]) * 60000
}

// light keeps a phone from locking itself while the story reads itself out, or
// while the next turn is prepared. A paused one may sleep.
let lamp
function light(on) {
  if (!navigator.wakeLock || on === !!lamp) return
  if (!on) { lamp.then(l => l?.release()); lamp = null; return }
  const lit = lamp = navigator.wakeLock.request('screen').catch(() => null)
  const out = () => { if (lamp === lit) lamp = null }
  lit.then(l => l ? l.addEventListener('release', out) : out())
}

// ---- moving through it ----

function tell(says) { now.notice = says; status() }

// sit has the reader play somebody, which they do through that character's eyes.
async function sit(id) {
  const answer = await post('seat', { who: id, do: 'sit' })
  if (!answer.ok) return tell(answer.says)
  remember(id)
  briefing = id
  open(id, false)
}

// brief shows somebody who their character is, the first time they play them.
let briefing = ''
function brief(id) {
  if (!id || briefing !== id) return
  briefing = ''
  const met = `met ${now.game.title}: ${member(id)?.name}`
  if (localStorage[met]) return
  localStorage[met] = 'yes'
  sheet(id)
}

async function rise(id) {
  const answer = await post('seat', { who: id, do: 'rise' })
  if (!answer.ok) return tell(answer.says)
  remember('')
}

// begin is how they want to play: as somebody, or as nobody, to watch. It can
// change at any time once the game is on.
async function begin(id) {
  if (now.live.choosing) {
    const answer = await post('begin', { who: id })
    if (!answer.ok) return refused(answer.says)
  } else if (playing() && id !== now.game.as) await rise(now.game.as)
  ask(false)
  if (id) return sit(id)
  remember('')
  if (now.game.as) open('')
}

// raise is a hand going up: to go next as whoever they play, or to stop and ask
// about the game. With nobody to speak as, or their turn already here, only the
// second makes sense.
function raise(b) {
  if (playing() && !now.live.yours) return raising(b)
  question()
}

// stay has play go to somebody who's elsewhere, and stay there, or with nobody named
// go where it likes again.
async function stay(id) {
  const answer = await post('stay', { who: id })
  if (!answer.ok) return tell(answer.says)
  if (id) tell('Going there next. Everybody here waits for you to come back.')
}

async function cutIn() {
  const answer = await post('seat', { who: now.game.as, do: 'ask' })
  now.asked = answer.ok
  hand()
  tell(answer.ok ? 'You’re next, after whatever has been said already.' : answer.says)
}

// done is having read all of a line.
function done(l) {
  if (l.n > told) post('read', { n: (told = l.n) })
  now.at = shown() + 1
}

function onward() {
  if (onShow()) return putAway()
  if (finished()) return
  const l = current()
  if (now.part < lastPart(l)) { now.part++; return render() }
  if (due(l)) { reveal(l, 'told'); turned = performance.now(); return carryOn() }
  done(l)
  if (finished()) return carryOn() // the last line stays until there is another
  now.part = 0
  render()
  play(current())
}

// putAway closes a picture. One that came with its words was the last of them.
function putAway() {
  if (leave() === 'told') onward()
  else carryOn()
}

function byItself() {
  if ($('.side.open') || stopped()) return // it covers the words, and closing it starts the clock again
  turned = performance.now()
  onward()
}

// pressOn goes on because somebody asked, unless the page has only just done it
// for them and they'd skip words they haven't seen.
function pressOn() {
  if (performance.now() - turned >= tooSoon) onward()
}

// skipPast leaves out what's left of the reminder of last time.
function skipPast() {
  const last = now.lines.findLastIndex((l, i) => i >= shown() && l.kind === 'recap' && now.lines.slice(shown(), i).every(l => l.kind === 'recap'))
  now.at = last
  now.part = lastPart(now.lines[last])
  onward()
}

function backward() {
  const i = shown()
  if (now.part > 0) { now.at = i; now.part-- }
  else if (i > 0) { now.at = i - 1; now.part = lastPart(now.lines[i - 1]) }
  render()
}

function pause(on) {
  now.live.paused = on
  post('pace', { paused: on })
  carryOn()
}

function pace(speed) {
  now.speed = localStorage.speed = speed
  controls()
  runFree()
  carryOn()
}
function runFree() {
  const free = now.speed === 'free'
  if (now.live.free !== free) post('pace', { free })
}

// remember is whose eyes this device looks through, for when the page is opened
// again. It means nothing once another game is on.
function remember(id) {
  sessionStorage.eyes = JSON.stringify([now.game.run, id])
}
function remembered(run) {
  const [of, id] = JSON.parse(sessionStorage.eyes || '[]')
  return of === run ? id : undefined
}

// open looks through someone's eyes, or everyone's. With neither said, the game
// goes on as it was left, and the owner's own choice decides about secrets.
function open(as, secrets) {
  const query = new URLSearchParams()
  if (as !== undefined) query.set('as', as)
  if (secrets !== undefined) query.set('private', secrets)
  if (current()) { query.set('was', now.game.page); query.set('line', current().n) }
  if (source !== showing) source.close() // it hadn't answered, and isn't wanted now
  const opened = (source = new EventSource('events?' + query))
  const on = (event, then) => opened.addEventListener(event, e => then(JSON.parse(e.data)))
  let again = false // the browser has lost this view and found it again
  on('hello', game => {
    if (showing !== opened) showing?.close()
    showing = opened
    if (now.game && now.game.run !== game.run) return location.reload() // another game is on at this address
    greeted(game, again)
    again = true
    brief(as)
    render()
  })
  on('lines', heard)
  on('again', renamed)
  on('live', live => changed(live, opened === source))
  opened.addEventListener('gone', () => { opened.close(); if (!leaving()) location.reload() })
  opened.onerror = () => {
    if (opened !== source || leaving()) return
    now.lost = true
    carryOn()
    if (opened.readyState === EventSource.CLOSED) setTimeout(() => opened === source && find(as ?? now.game?.as), 3000)
  }
}

// greeted takes in a whole view: the game as these eyes have seen it so far. One
// that was lost and found again carries on from where the reader is.
function greeted(game, again) {
  now.game = game; now.live = game.live; now.lines = game.lines; now.lost = false
  if (!again) now.at = game.at
  now.at = Math.min(now.at, now.lines.length)
  if (!again) now.part = finished() && current() ? lastPart(current()) : 0
  told = 0
  forget()
  unseen(again)
  fetchPictures(render)
  $('#people').replaceChildren()
  dress(now.game.style)
  document.title = now.game.title
  controls()
  runFree()
}

// heard takes in what has just happened.
function heard(more) {
  const acted = now.acting && caughtUp()
  if (acted) done(current()) // what comes of their own move is shown at once
  const waiting = finished()
  now.lines.push(...more)
  if (more.some(l => l.met?.some(p => p.head))) forget() // they may have been on the page undrawn
  now.notice = ''
  fetchPictures(render)
  if (!waiting) { drawThinking(); return status() }
  now.part = 0
  turned = performance.now()
  render()
  play(current())
}

// renamed takes in lines again, because what some names are names of can take a
// moment to find out.
function renamed(lines) {
  const before = current()?.text
  for (const { n, text, picture } of lines) Object.assign(now.lines[n - 1], { text, picture })
  fetchPictures(render)
  if (before?.length !== current()?.text?.length) render()
}

// changed takes in how things stand at the table, which isn't part of the story.
function changed(live, wanted) {
  const { paused, past, begun, level, open: seats } = now.live
  now.live = live
  if (wanted && (past !== live.past || begun !== live.begun || level !== live.level)) return open(now.game.as, now.game.private) // their own pages say more now
  if (seats !== live.open) controls()
  if (paused !== live.paused) return carryOn()
  where()
  drawThinking()
  hand()
  start()
  ending()
  status()
}

// find looks for a game that the browser has given up on, as it does when a
// proxy answers for it.
async function find(as) {
  const [status, run] = await fetch('run').then(async r => [r.status, await r.text()], () => [0, ''])
  if (status === 401 || (status === 200 && run !== now.game?.run)) return location.reload()
  if (status === 200) return open(as, now.game?.private)
  setTimeout(find, 3000, as)
}

// ---- hands ----

function close() {
  drop()
  ask(false)
  document.querySelectorAll('.side.open,#choices.open').forEach(x => x.classList.remove('open'))
  toggle(false)
  if (now.game) carryOn()
}

const outside = () => { fall(world().stage); patter(world().stage) }

// accompany keeps the music to the line being read.
const accompany = () => score(now.game.style.music, feeling(now.lines.slice(0, shown() + 1), world().stage.night))

function silence(off) {
  mute(off)
  controls()
  status()
}

function jump(line) {
  now.at = line
  now.part = 0
  render()
  if (!now.live.paused) pause(true)
}

function back() {
  backward()
  if (!now.live.paused && now.speed !== 'wait') pause(true)
}

// What a button does is by what it carries, or else by what it is. The first is
// looked at first, because the button for whose eyes these are does one thing for
// a player and another for somebody watching.
const carrying = {
  picture: n => { picture(+n); carryOn() },
  play: begin,
  sheet,
  eyes: id => { remember(id); open(id, false) },
  nudge, relent, sit, rise, stay,
  line: at => jump(+at),
  page: openBook,
  person: unfold,
  reread: n => reread(+n),
  to: id => $('#' + id).scrollIntoView({ behavior: 'smooth' }),
  speed: pace,
}
const named = {
  how: () => { toggle(false); ask(true) },
  eyes: b => choices(b.dataset.id, b),
  others: going,
  raise, back, question,
  speak: cutIn,
  leave: () => { close(); leaveGame() },
  home: leaveGame,
  again: playOn,
  spot: ahead,
  secret: () => open('', !now.game.private),
  next: pressOn,
  skip: skipPast,
  cog: () => toggle(),
  mute: () => silence(sound.on),
  music: () => { hush(music.on); controls() },
  weather: () => { show(!weather.on); controls(); if (current()) { drawPeople(current()); outside() } },
  play: () => pause(!now.live.paused),
  story: () => { $('#log').classList.contains('open') ? $('#log').classList.remove('open') : openBook(); carryOn() },
}

function pressed(b) {
  if (b.classList.contains('x')) return close()
  if (b.matches('.who,.card')) return choices(b.dataset.id, b)
  const what = Object.keys(carrying).find(k => k in b.dataset)
  if (what) return carrying[what](b.dataset[what])
  named[b.id]?.(b)
}

// A press on the words goes on to the next ones, unless it was to put away a
// menu or to pick some of them out.
const pressedOn = e => e.target.closest('#say,#dice .band') && !e.target.closest('button') && !$('#options.open,#choices.open') && getSelection().isCollapsed

document.addEventListener('click', e => {
  if (onShow()) return pressOn()
  const b = e.target.closest('button'), on = pressedOn(e)
  if (!e.target.closest('#options,#cog')) toggle(false)
  if (!e.target.closest('#choices,.card,.who,#eyes,#others,#raise')) $('#choices').classList.remove('open')
  if (e.detail) e.target.closest('button,input')?.blur() // or space would press it again
  if (on && now.game) return pressOn()
  if (!b || !now.game || b.closest('#hand,#turn') || !b.isConnected) return // hand.js has those, and may have drawn it again by now
  if (b.closest('#choices')) $('#choices').classList.remove('open')
  pressed(b)
})
$('#options').addEventListener('input', e => (e.target.id === 'volume' ? turn : turnMusic)(+e.target.value))
$('#options').addEventListener('change', e => e.target.id === 'volume' && play({ kind: 'speech' })) // so the new volume can be judged
for (const touch of ['pointerdown', 'keydown']) addEventListener(touch, () => wake()?.then(status), { capture: true })
addEventListener('keydown', e => {
  if (onShow()) {
    if (['Escape', 'ArrowRight', ' ', 'Enter'].includes(e.key)) { e.preventDefault(); pressOn() }
    return
  }
  if (e.key === 'Escape') return close()
  if (!now.game || now.live.choosing || e.target.matches('input,textarea,select') || e.metaKey || e.ctrlKey || e.altKey) return
  if (e.key === 'ArrowRight') pressOn()
  else if (e.key === 'ArrowLeft') pressed($('#back'))
  else if (e.key === 'm' || e.key === 'M') silence(sound.on)
  else if (e.key === ' ' && e.target.tagName !== 'BUTTON') { e.preventDefault(); pressed($('#play')) }
  else if (/^[1-9]$/.test(e.key)) $('#party').children[e.key - 1]?.click()
})
addEventListener('resize', () => {
  if (!current()) return
  now.part = Math.min(now.part, lastPart(current())) // a turned phone breaks lines elsewhere
  render()
})
document.addEventListener('visibilitychange', () => now.game && carryOn())
menu()
for (const [id, says] of [['back', 'Back'], ['next', 'Next'], ['story', 'Story so far']]) label($('#' + id), id, says)
document.fonts.addEventListener('loadingdone', () => current() && say(current())) // bubbles are placed by their size
take(carryOn)
wake()
fetch('run').then(r => r.text(), () => '').then(run => open(remembered(run)))
