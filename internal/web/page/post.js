// What the page tells the game.
import { now } from './reading.js'
import { send } from './send.js'

export const post = (what, body) => send(what, { page: now.game.page, ...body })
