// send tells the server something. No status means that nothing answered.
export function send(what, body) {
  return fetch(what, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
    .then(async r => ({ ok: r.ok, status: r.status, says: (await r.text()).trim() }), () => ({ ok: false, status: 0, says: '' }))
}

// choose is for what's done from the menu, or on the way to it. Run is the game
// that was on when it was pressed, if any was.
export const choose = (run, what) => send('menu', { run, ...what })
