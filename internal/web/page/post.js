// What the page tells the game.
import { now } from './reading.js'

export function post(what, body) {
  return fetch(what, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ page: now.game.page, ...body }) })
    .then(async r => ({ ok: r.ok, says: (await r.text()).trim() }), () => ({ ok: false, says: '' }))
}
