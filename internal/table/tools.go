package table

import (
	"context"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	notYourTurn = seat.Refusal("It isn't your turn any more. Stop here.")
	noTime      = seat.Refusal("There's no time for that. Use react, or pass and let it land.")
	notWaiting  = seat.Refusal("They aren't trying anything that you have to settle, or waiting for you to allow it, so there's nothing to put right. If they've looked for something, narrate what they find.")
	sessionOver = seat.Refusal("The session is over. Only your private record is still open.")
)

// use is what a tool is for, which decides when it's open and what it counts as.
type use int

const (
	playing   use = iota // moves the game on: closed once the session is over
	wondering            // tells only the one who asked, and never counts as a turn
	answering            // like playing, and also open to somebody who is about to be hit
	recording            // a private record, which is what the last turn is for
)

// during runs a tool for whoever's turn it is, and refuses calls that arrive
// after it. A fault that isn't the model's closes the turn and stops the table.
func during[T any](t *Table, who string, kind use, do func(*turn, T) (string, error)) func(context.Context, T) (string, error) {
	return func(_ context.Context, arguments T) (string, error) {
		t.mu.Lock()
		defer t.mu.Unlock()
		now := t.turn
		if now == nil || now.who != who || now.over || now.failure != nil {
			return "", notYourTurn
		}
		if now.closing() && (kind == playing || kind == answering) {
			return "", sessionOver
		}
		if now.purpose == toBrace && kind == playing {
			return "", noTime
		}
		answer, err := do(now, arguments)
		if err != nil && !seat.Refused(err) {
			now.failure = err
		}
		if err != nil {
			return "", err
		}
		if kind == playing || kind == answering || (now.closing() && kind == recording) {
			now.acted = true
		}
		answer, now.besides = answer+now.besides, ""
		return answer, nil
	}
}

// record saves an event and answers the tool that caused it.
func (t *Table) record(e game.Event, answer string) (string, error) {
	if _, err := t.write(e); err != nil {
		return "", err
	}
	return answer, nil
}
