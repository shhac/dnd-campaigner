package table

import (
	"slices"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has what the Game Master waits for before going on. The callers of
// everything in it hold mu, except wanted's.

const (
	// maxExtra is how many rounds past its length a scene can go on for because a
	// person still has something to do in it.
	maxExtra = 3
	// longWait is how many minutes can go by without asking a person what they do.
	longWait = 30
)

// anyone is for unheard, when the whole scene is being left behind.
func anyone(string, string) bool { return true }

// fromThem is for unheard, when one person is about to speak again or to go.
func fromThem(who string) func(id, by string) bool {
	return func(_, by string) bool { return by == who }
}

// splitting is for unheard, when these people go somewhere.
func splitting(going []string) func(id, by string) bool {
	return func(id, by string) bool { return slices.Contains(going, id) != slices.Contains(going, by) }
}

// unheard stops the GM once in a turn from going on while one of the party has
// just been spoken to and hasn't had the chance to answer. Only those that
// matters holds for count. A scene that has run its length closes regardless,
// unless it's a person who would answer. Nothing skips over a person like that,
// however often the GM asks, even if whoever spoke has gone: they can always pass.
func (t *Table) unheard(now *turn, matters func(id, by string) bool, skips bool) error {
	s := t.state()
	waiting := slices.DeleteFunc(t.able(s.Present()), func(id string) bool {
		by, spoken := t.spokenTo[id]
		if !spoken || !matters(id, by) {
			return true
		}
		if t.played.seated[id] {
			return t.rounds >= maxRounds+maxExtra
		}
		return t.rounds >= maxRounds || !slices.Contains(s.Beside(id), by)
	})
	if i := slices.IndexFunc(waiting, func(id string) bool { return t.played.seated[id] }); skips && i >= 0 {
		return seat.Refuse("%s has just been spoken to by %s, and a person plays them, so what they do about it is theirs to say. Hand over to them first.", t.name(waiting[i]), t.name(t.spokenTo[waiting[i]]))
	}
	if len(waiting) == 0 {
		return nil
	}
	if now.hasty { // they've been asked, and say there's nothing to answer
		for _, id := range waiting {
			delete(t.spokenTo, id)
		}
		return nil
	}
	now.hasty = true
	return seat.Refuse("%s has just been spoken to by %s, and hasn't had the chance to answer. Hand over to them first. If there's nothing to answer, do it again just as you did.", t.name(waiting[0]), t.name(t.spokenTo[waiting[0]]))
}

// unasked stops the GM from going on while a person has asked for a turn. If a
// long time is about to go by, it also stops the GM once in a turn when others
// have had turns since a person last did, because what happens in that time is
// theirs to say.
func (t *Table) unasked(now *turn, minutes int) error {
	if t.rounds >= maxRounds+maxExtra {
		return nil
	}
	people := slices.DeleteFunc(t.able(t.state().Present()), func(id string) bool { return !t.played.seated[id] })
	if i := slices.IndexFunc(people, func(id string) bool { return slices.Contains(t.played.eager, id) }); i >= 0 {
		return seat.Refuse("%s has something to do before that. Hand over to them first.", t.name(people[i]))
	}
	i := slices.IndexFunc(people, func(id string) bool { return t.silent[id] > 0 })
	if i < 0 || minutes < longWait || now.skipping {
		return nil
	}
	now.skipping = true
	return seat.Refuse("Others have had turns since %s last did, and %s goes by here. Hand over to them first, and ask what they do before it does. If they've already said, do it again just as you did.", t.name(people[i]), game.Span(minutes))
}

// wanted is whether a person still has something to do in this scene: they've
// asked for a turn, or somebody has spoken to them.
func (t *Table) wanted() bool {
	able := t.able(t.state().Present())
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.ContainsFunc(able, func(id string) bool {
		_, spoken := t.spokenTo[id]
		return t.played.seated[id] && (spoken || slices.Contains(t.played.eager, id))
	})
}
