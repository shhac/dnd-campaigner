// What somebody playing a character can do in the story, and how each is put to the
// table. It's hand.js that shows it and sends it.
import { el } from './dom.js'
import { become } from './stage.js'
import { condition } from './panels.js'
import { now, world, me, signed } from './reading.js'
import { icon, label } from './icons.js'

// Each way of doing something: what it's called, what to write, what else can be
// chosen, and what the table is sent. Those with a tab can be picked during a turn, and
// those that are more are behind one of their own.
export const moves = {
  say: {
    name: 'Say', sent: says => (says.includes('Nobody heard') ? says : /remembered/.test(says) ? 'Said, and it’ll be remembered.' : 'Said.') + ' Add something more, or you’re done.', tab: () => true, asks: p => `What ${p.name} says`,
    send: () => (draft.whisper ? 'Say it quietly' : 'Say it'),
    details: () => [...quietly(), ...(draft.whisper || !world().stage.earshot ? [] : [toggle('shout', 'shout', 'Shout it', draft.loud)]), label(el('button', { className: 'chip', 'data-does': 'sing', 'aria-pressed': draft.sung }), 'music', 'Sing it'), ...(me()?.guise ? [toggle('itsme', 'eye', 'Say who you are', draft.itsme)] : []), ...promising(), face()],
    args: text => ({ text, to: draft.to.length ? draft.to.map(id => world().people.get(id).name) : undefined, promising: draft.vow ? draft.vowed.trim() || text : undefined, promised_to: draft.vow ? vowedTo() : undefined, sung: draft.sung || undefined, shouted: (draft.loud && !draft.whisper) || undefined, its_me: (me()?.guise && draft.itsme) || undefined, mood: draft.mood || undefined }),
  },
  act: {
    name: 'Do', sent: 'Done. Add something more, or you’re done.', tab: () => true, asks: p => `What ${p.name} does, such as: ${p.name} sits down.`, send: () => 'Do it',
    details: () => [...spending(), ...healing(), unseen(), face(), ...seeking(), ...making()],
    args: text => ({ text, to_find_out: (draft.seek && draft.sought.trim()) || undefined, makes: (draft.make && draft.made.trim()) || undefined, using: using(), healing: healed(), hidden: draft.hidden || undefined, mood: draft.mood || undefined }),
  },
  try: {
    name: 'Try', tab: () => true, asks: p => `What ${p.name} attempts, but not how it goes. Then your turn is over.`, send: () => 'Try it',
    details: ({ checks }) => [choose('skill', 'With', checks.map(c => [c.name, `${c.name} ${signed(c.bonus)}`])), el('input', { name: 'hope', value: draft.hope, maxLength: 160, placeholder: 'What for? Only the Game Master knows', 'aria-label': 'What for? Only the Game Master knows' }), ...spending(), ...healing(), unseen(), face()],
    args: text => ({ skill: draft.skill, doing: text, hoping: draft.hope.trim() || undefined, using: using(), healing: healed(), hidden: draft.hidden || undefined, mood: draft.mood || undefined }),
  },
  go: {
    name: 'Go', sent: says => (/haven.t got to/.test(says) ? says.split('\n')[0] : 'You’re there. Do what you came to do, or you’re done.'), tab: () => true, asks: p => `How ${p.name} goes, such as: ${p.name} runs across the yard.`, send: () => 'Go',
    details: () => [choose('place', 'To', [...ways_out().map(w => [w, w]), ['', 'Somewhere else…']]), ...(draft.place ? [] : [elsewhere()]), ...along(), toggle('hide', 'unseen', 'Slip away', draft.hidden), toggle('quietly', 'unseen', 'Arrive unnoticed', draft.unmet), face()],
    missing: () => (draft.place || draft.far.trim() ? '' : 'Say where you’re going.'),
    args: text => ({ place: draft.place || draft.far.trim(), how: text, along: draft.along.length ? draft.along.map(id => world().people.get(id).name) : undefined, hidden: draft.hidden || undefined, unnoticed_there: draft.unmet || undefined, mood: draft.mood || undefined }),
  },
  give: {
    name: 'Give', sent: () => (draft.offer ? 'It’s there for the taking. Add something more, or you’re done.' : 'It’s out of your hands. Add something more, or you’re done.'), tab: () => true, more: true, asks: p => `What ${p.name} hands over or pays`, send: () => 'Give it',
    details: () => [...having(), choose('given', 'To', [...near().map(p => [p.name, p.name]), ['', draft.offer ? 'Anybody' : 'Nobody']]), toggle('offer', 'give', 'Hold it out', draft.offer), unseen()],
    args: text => ({ what: text, to: draft.given || undefined, offer: draft.offer || undefined, hidden: draft.hidden || undefined }),
  },
  take: {
    name: 'Take', sent: says => (says.includes('will settle it') ? '' : 'It’s yours. Add something more, or you’re done.'), tab: () => true, more: true, asks: p => `How ${p.name} gets it, such as: ${p.name} lifts it off its hook.`, send: () => 'Take it',
    details: () => [el('input', { name: 'loot', value: draft.loot, maxLength: 80, placeholder: 'What? Such as: the lantern', 'aria-label': 'What to take' }), choose('robbed', 'From', [['', 'Nobody: it’s just there'], ...near().map(p => [p.name, p.name])]), ...(draft.robbed ? [toggle('welcome', 'give', 'They’ve offered it', draft.welcome)] : []), unseen(), face()],
    missing: () => (draft.loot.trim() ? '' : 'Say what you’re taking.'),
    args: text => ({ what: draft.loot.trim(), from: draft.robbed || undefined, offered: (draft.robbed && draft.welcome && 'yes') || undefined, how: text, hidden: draft.hidden || undefined, mood: draft.mood || undefined }),
  },
  wait: {
    name: 'Wait', tab: () => true, more: true, asks: p => `How ${p.name} settles down, such as: ${p.name} pulls a chair up to the fire. Then your turn is over.`, send: () => 'Settle down',
    details: () => [choose('pause', 'To', [['wait', 'Let time go by'], ['rest', 'Rest for an hour'], ['sleep', 'Sleep the night']]), el('input', { name: 'until', value: draft.until, maxLength: 80, placeholder: 'Until when, if you like', 'aria-label': 'Until when, if you like' }), face()],
    args: text => ({ for: draft.pause, how: text, until: draft.until.trim() || undefined, mood: draft.mood || undefined }),
  },
  ready: {
    name: 'Ready', sent: 'You’re ready. You’ll go as soon as it happens.', tab: () => !!now.live.thinks, more: true, asks: p => `What ${p.name} means to do then, such as: ${p.name} slams it shut.`, send: () => 'Get ready',
    details: () => [el('input', { name: 'trigger', value: draft.trigger, maxLength: 160, placeholder: 'If what happens? Such as: anybody opens the door', 'aria-label': 'If what happens' })],
    missing: () => (draft.trigger.trim() ? '' : 'Say what you’re waiting for.'),
    args: text => ({ if: draft.trigger.trim(), then: text }),
  },
  recall: {
    name: 'Recall', tool: 'think_back', sent: says => says, waits: 'Thinking back…', tab: () => !!now.live.thinks, more: true, asks: p => `What ${p.name} is trying to remember, as a question, such as: When did anybody last mention the key?`, send: () => 'Think back',
    args: text => ({ of: text }),
  },
  secret: {
    name: 'Secret', tool: 'keep', sent: 'Noted. Only you and the Game Master know.', tab: () => true, more: true, asks: p => `Something ${p.name} has come to know, or done, and is keeping quiet`, send: () => 'Keep it',
    details: () => [el('input', { name: 'label', value: draft.label, maxLength: 80, placeholder: 'A few words to call it by', 'aria-label': 'A few words to call it by' }), el('input', { name: 'reason', value: draft.reason, maxLength: 400, placeholder: 'Why you’re keeping it', 'aria-label': 'Why you’re keeping it' })],
    missing: () => (draft.label.trim() && draft.reason.trim() ? '' : 'Say what to call it, and why you’re keeping it.'),
    args: text => ({ name: draft.label.trim(), what: text, why: draft.reason.trim() }),
  },
  torn: {
    name: 'Torn', tab: () => true, more: true, send: () => 'Roll for it',
    details: ({ conflicts }) => [choose('over', 'Over', conflicts.map(c => [c, c]))],
    args: () => ({ over: draft.over }),
  },
  wear: {
    name: 'Wear', sent: 'Changed.', tab: () => true, more: true, send: () => 'Change',
    details: ({ outfits = [] }) => [
      ...(outfits.length ? [choose('outfit', 'Into', [...outfits.filter(o => o.look !== wearing() || me()?.clad).map(o => [o.look, o.for ? o.for.replace(/^./, c => c.toUpperCase()) : 'Your usual clothes']), ['', 'Something else…']])] : []),
      ...(outfits.length && draft.outfit ? [] : [el('input', { name: 'garb', value: draft.garb, maxLength: 120, placeholder: 'What? Such as: a borrowed oilskin', 'aria-label': 'What to put on' })]),
      el('input', { name: 'guise', value: draft.guise, maxLength: 40, placeholder: 'To pass for… the baker’s boy', 'aria-label': 'Who you’d be taken for, if it’s a disguise' }),
    ],
    missing: () => (draft.outfit || draft.garb.trim() ? '' : 'Say what you’re putting on.'),
    args: () => ({ ...(draft.outfit ? { outfit: draft.outfit } : { into: draft.garb.trim() }), seen_as: draft.guise.trim() || undefined }),
  },
  journal: {
    title: p => `The session is over, ${p.name}`, asks: p => `What ${p.name} wants to remember of today. Nobody else reads it.`,
    details: () => [lesson()],
    send: () => 'Write it', done: 'Leave it', args: text => ({ text, learnt: draft.learnt.trim() || undefined }),
  },
  offered: {
    title: p => `${p.name} reaches level ${now.live.offer.all.level}`, tool: 'grow', send: () => 'Become this', done: 'You pick',
    details: growing, args: () => ({ way: draft.grow }),
  },
  struck: {
    title: p => `Quick, ${p.name}!`, tool: 'react', asks: p => `How ${p.name} does it, if you want to say`, may: true, icon: 'done', send: () => 'Do it', done: 'Let it land', leave: 'close',
    details: threat, args: how => ({ with: draft.react, how: how || undefined }),
  },
}

// draft is what they've chosen so far, besides the words. It stays until it's sent.
// once is what holds for only one thing they do.
export const once = () => ({
  whisper: false, to: [], hidden: false, sung: false, loud: false, mood: '', spend: false, using: {}, heal: '',
  far: '', along: [], asking: false, unmet: false, until: '', trigger: '', hope: '', offer: false, loot: '', robbed: '', welcome: false, garb: '', guise: '', itsme: false,
  seek: false, sought: '', make: false, made: '', vow: false, vowed: '', sworn: '', label: '', reason: '',
})
const fresh = () => ({ ...once(), way: 'say', more: false, skill: '', over: '', place: '', pause: 'wait', given: null, outfit: '', whom: '', learnt: '', grow: '', react: '' })
export const draft = fresh()
export const afresh = () => Object.assign(draft, fresh())

const moods = ['amused', 'angry', 'worried', 'sad', 'surprised', 'determined', 'hurt', 'injured']

const toggle = (does, picture, says, on) => el('button', { className: 'chip', 'data-does': does, 'aria-pressed': on }, icon(picture), says)

export const how = () => (me() ? [condition(me()), ...counts().filter(c => !c.of && c.now).map(c => `${c.name} ${c.now}`)].filter(Boolean).join(' · ') : '')
const counts = () => me()?.numbers?.counts || []
export const have = () => counts().filter(c => c.use)
export const wearing = () => me()?.look
export const ways_out = () => world().stage.ways || []
// near is always in the same order, so that nobody is where somebody else was when
// they're reached for.
const near = () => world().stage.people.filter(id => id !== now.game.as).map(id => world().people.get(id)).filter(Boolean).sort((a, b) => a.name.localeCompare(b.name))

// quietly is whoever is near enough to say something to alone.
function quietly() {
  const others = near()
  draft.to = draft.to.filter(id => others.some(p => p.id === id))
  draft.whisper &&= others.length > 0
  if (!others.length) return []
  const chip = (data, on, name) => el('button', { className: 'chip', ...data, 'aria-pressed': on }, name)
  const one = others.length === 1 && others[0]
  return [chip({ 'data-to': '' }, !draft.whisper, 'Aloud'),
    one ? chip({ 'data-to': one.id }, draft.to.length > 0, `Quietly to ${one.name}`) : chip({ 'data-does': 'whisper', 'aria-expanded': draft.whisper }, draft.whisper, draft.whisper ? 'Quietly to' : 'Quietly…'),
    ...(draft.whisper && !one ? others.map(p => chip({ 'data-to': p.id }, draft.to.includes(p.id), p.name)) : [])]
}

// promising has the words remembered as a promise, to whoever hears them.
const hearers = () => near().filter(p => !draft.whisper || draft.to.includes(p.id))
const vowedTo = () => (draft.sworn ? [draft.sworn] : hearers().map(p => p.name))
function promising() {
  const heard = hearers()
  draft.vow &&= heard.length > 0
  if (!heard.length) return []
  const button = toggle('vow', 'promise', 'A promise', draft.vow)
  if (!draft.vow) return [button]
  const to = [...(heard.length > 1 ? [['', 'Everybody who hears']] : []), ...heard.map(p => [p.name, p.name])]
  return [button, choose('sworn', 'To', to), el('input', { name: 'vowed', value: draft.vowed, maxLength: 160, placeholder: 'Only some of those words? Which?', 'aria-label': 'Which of those words are the promise, if not all' })]
}

// seeking is what they want to find out by it, which the Game Master has to answer.
const seeking = () => [toggle('seek', 'question', 'To find out…', draft.seek), ...(draft.seek ? [el('input', { name: 'sought', value: draft.sought, maxLength: 160, placeholder: 'What? Only the Game Master knows', 'aria-label': 'What you want to find out' })] : [])]

// making is something that's theirs once they've made it.
const making = () => [toggle('make', 'act', 'Makes…', draft.make), ...(draft.make ? [el('input', { name: 'made', value: draft.made, maxLength: 80, placeholder: 'What? Such as: the painted sign', 'aria-label': 'What it makes' })] : [])]

// elsewhere is anywhere that they can't simply walk to.
const elsewhere = () => el('input', { name: 'far', value: draft.far, maxLength: 80, placeholder: 'Where? Such as: the harbour', 'aria-label': 'Where you’re going' })

// along is whoever they'd like to come with them.
function along() {
  const others = near()
  draft.along = draft.along.filter(id => others.some(p => p.id === id))
  if (!others.length) return []
  const open = draft.asking || draft.along.length > 0
  return [toggle('along', 'everyone', open ? 'Asking along' : 'Ask along…', false), ...(open ? others.map(p => el('button', { className: 'chip', 'data-along': p.id, 'aria-pressed': draft.along.includes(p.id) }, p.name)) : [])]
}

// reply has a quiet word answered quietly, unless they choose otherwise. It would
// be easy to miss that it was one, and tell everybody.
export function reply() {
  const last = now.lines.findLast(l => l.kind === 'speech' && l.from !== now.game.as)
  const quiet = last?.quiet && last.aimed?.includes(now.game.as) && near().some(p => p.id === last.from)
  return quiet ? { whisper: true, to: [last.from] } : { whisper: false, to: [] }
}

// spending is what this could use up. Each touch uses one more, until there are
// no more of it.
function spending() {
  if (!have().length) return []
  const chosen = Object.keys(draft.using).length > 0, open = draft.spend || chosen
  const chip = ({ name, now: left }) => {
    const n = draft.using[name] || 0
    return el('button', { className: 'chip', 'data-use': name, 'aria-pressed': n > 0, disabled: !left }, `${name}${n > 1 ? ` ×${n}` : ''} `, el('small', {}, `${left - n} left`))
  }
  return [el('button', { className: 'chip', 'data-does': 'spend', 'aria-expanded': open, 'aria-pressed': false }, icon('spend'), open ? 'Using' : 'Use up…'), ...(open ? have().map(chip) : [])]
}
const using = () => {
  const all = Object.entries(draft.using).map(([what, how_many]) => ({ what, how_many }))
  return all.length ? all : undefined
}

// healing is what they could mend somebody with. The table does the rest: it takes
// what that costs, rolls, and gives the hit points back.
function healing() {
  const cures = now.game.self?.cures || []
  if (!cures.length) return []
  const left = c => { const n = counts().find(o => o.name === c.uses); return n ? ` (${n.now} left)` : '' }
  const chosen = cures.find(c => c.name === draft.heal)
  return [choose('heal', 'Heal with', [['', 'Nothing'], ...cures.map(c => [c.name, c.name + left(c)])]),
    ...(chosen && !chosen.self ? [choose('whom', 'Who', [...near(), me()].map(p => [p.name, p.id === now.game.as ? 'Yourself' : p.name]))] : [])]
}
const healed = () => (draft.heal ? [{ with: draft.heal, who: now.game.self.cures.find(c => c.name === draft.heal).self ? me().name : draft.whom }] : undefined)

// having is what they've come by, to pick from, and their money.
function having() {
  const { things = [], money } = me()?.numbers || {}
  return [...things.map(({ name }) => el('button', { className: 'chip', 'data-offer': name }, name)), money ? el('small', { className: 'purse' }, `You have ${money}`) : '']
}

const unseen = () => toggle('hide', 'unseen', 'Unnoticed', draft.hidden)
const face = () => choose('mood', '', [['', 'Looking the same'], ...moods.map(m => [m, `Looking ${m}`])], 'How they look')

function choose(what, says, options, about = says) {
  const s = el('select', { name: what, 'aria-label': about }, ...options.map(([value, name]) => el('option', { value, selected: value === draft[what] }, name)))
  draft[what] = s.value
  return el('label', {}, says, s)
}

// lesson is short, and there needn't be one.
const lesson = () => el('textarea', { name: 'learnt', className: 'short', rows: 1, maxLength: 180, value: draft.learnt, placeholder: 'What it taught you, if anything', 'aria-label': 'What it taught you, if anything' })

// growing is what comes with a level whatever they choose, and then the choice.
function growing() {
  const { all, ways: open } = now.live.offer
  const way = w => el('button', { className: 'way', 'data-grow': w.name, 'aria-pressed': draft.grow === w.name }, el('b', {}, w.name), ...become(w, 2))
  return [...become(all, 3), el('h3', {}, 'And choose one:'), ...open.map(way)]
}

// threat is what's coming, and what could be done about it.
function threat() {
  const { text, options } = now.live.threat
  if (!options.some(o => o.name === draft.react)) draft.react = options[0].name
  const way = o => el('button', { className: 'way', 'data-react': o.name, 'aria-pressed': draft.react === o.name }, el('b', {}, o.name), el('span', {}, `It ${o.says}.`), o.cost ? el('small', {}, o.cost) : '')
  return [el('p', { className: 'coming' }, text), ...options.map(way)]
}
