package table

import (
	"context"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	notYourTurn = seat.Refusal("It isn't your turn any more. Stop here.")
	sessionOver = seat.Refusal("The session is over. Only your private record is still open.")
)

// during runs a tool for whoever's turn it is. Calls that arrive after a turn
// has ended, or outside the private records once the session is over, are
// refused. A fault that isn't the model's stops the table.
func during[T any](t *Table, who string, private bool, do func(*turn, T) (string, error)) func(context.Context, T) (string, error) {
	return func(_ context.Context, arguments T) (string, error) {
		t.mu.Lock()
		defer t.mu.Unlock()
		now := t.turn
		if now == nil || now.who != who {
			return "", notYourTurn
		}
		if now.closing && !private {
			return "", sessionOver
		}
		answer, err := do(now, arguments)
		if _, refused := err.(seat.Refusal); err != nil && !refused {
			now.failure = err
			return "", err
		}
		if err == nil && (now.closing || !private) {
			now.acted = true
		}
		return answer, err
	}
}

// record saves an event and answers the tool that caused it.
func (t *Table) record(e game.Event, answer string) (string, error) {
	if _, err := t.Log.Record(e); err != nil {
		return "", err
	}
	return answer, nil
}
