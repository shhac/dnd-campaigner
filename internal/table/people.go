package table

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file lets people play. A person has the same seat as a model would: the
// same tools, limits and refusals, on the same turns. Only the clock is missing.
// Everything here can be called at any time, from any goroutine.

const (
	// maxNudge is how long a nudge may be, in letters.
	maxNudge = 500

	notPersonsTurn = seat.Refusal("It isn't your turn just now.")
)

// nudge is what somebody was told to lean towards, and where they were then.
type nudge struct{ text, place string }

// played is who is played by a person, and what has been asked of the others.
// The table's mu guards it.
type played struct {
	seated map[string]bool
	eager  []string         // who should have a turn as soon as this one is over, in the order they were asked for
	nudges map[string]nudge // what each will be told when their next turn starts
}

func newPlayed() played {
	return played{seated: map[string]bool{}, nudges: map[string]nudge{}}
}

// hurry has somebody go soon, after whoever is to already.
func (p *played) hurry(id string) {
	if !slices.Contains(p.eager, id) {
		p.eager = append(p.eager, id)
	}
}

// Sit gives one of the party to a person. A turn already being taken for them is
// theirs too, unless something has come of it.
func (t *Table) Sit(id string) error {
	if err := t.playable(id); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.played.seated[id] {
		return nil
	}
	t.played.seated[id] = true
	delete(t.played.nudges, id)
	t.pass(id)
	return nil
}

// Rise gives a character back to their model, which starts again from the log.
func (t *Table) Rise(id string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.played.seated[id] {
		return nil
	}
	delete(t.played.seated, id)
	t.pass(id)
	if t.playing(id) {
		t.turn.finished()
	}
	return nil
}

// Nudge tells a character's model which way to lean on its next turn, and has
// that turn come soon. It takes the place of one they haven't been told of yet.
func (t *Table) Nudge(id, text string) error {
	if err := t.playable(id); err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	if err := needs(text); err != nil {
		return err
	}
	if len([]rune(text)) > maxNudge {
		return seat.Refuse("That's too long for a nudge. Keep it to a sentence or two.")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.played.seated[id] {
		return seat.Refuse("%s is being played by a person.", t.name(id))
	}
	t.played.nudges[id] = nudge{text, t.whereabouts(id)}
	t.played.hurry(id)
	return nil
}

// Nudged is what each character is still to be told, for those who have been
// nudged since their last turn began.
func (t *Table) Nudged() map[string]string {
	t.mu.Lock()
	defer t.mu.Unlock()
	all := map[string]string{}
	for id, n := range t.played.nudges {
		all[id] = n.text
	}
	return all
}

// Relent takes back a nudge that a character hasn't been told of yet.
func (t *Table) Relent(id string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, waiting := t.played.nudges[id]; !waiting {
		return seat.Refuse("It's too late: they're already leaning that way.")
	}
	delete(t.played.nudges, id)
	t.played.eager = except(t.played.eager, []string{id})
	return nil
}

// Ask has a character's turn come as soon as the one being taken is over, or
// when the Game Master next lets the party go.
func (t *Table) Ask(id string) error {
	if err := t.playable(id); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.playing(id) {
		t.played.hurry(id)
	}
	return nil
}

// Thinks is whether there's a model to find things in what people have seen.
func (t *Table) Thinks() bool { return t.Search != nil }

// Use is a person using one of their character's tools. Passing ends the turn,
// whether or not they have done anything with it.
func (t *Table) Use(ctx context.Context, id, tool string, arguments json.RawMessage) (string, error) {
	t.mu.Lock()
	mine := t.playing(id)
	if mine && tool == "pass" {
		t.turn.finished()
	}
	t.mu.Unlock()
	if !mine {
		return "", notPersonsTurn
	}
	if tool == "pass" {
		return "", nil
	}
	tools := t.playerTools(id)
	i := slices.IndexFunc(tools, func(a seat.Tool) bool { return a.Name == tool })
	if i < 0 {
		return "", seat.Refuse("Nobody can do that here.")
	}
	answer, err := tools[i].Run(ctx, arguments)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.playing(id) && t.turn.spent() {
		t.turn.finished()
	}
	return answer, err
}

func (t *Table) playable(id string) error {
	if !slices.Contains(t.Campaign.Playing(t.state()), id) {
		return seat.Refuse("They aren't in the game.")
	}
	return nil
}

// playing is whether a person is taking this character's turn right now. The
// caller holds mu.
func (t *Table) playing(id string) bool {
	return t.turn != nil && t.turn.who == id && t.turn.person && !t.turn.over
}

// pass gives the turn being taken to whoever has the character now, if nothing
// has come of it. The caller holds mu, so nothing can while this is decided.
func (t *Table) pass(id string) {
	now := t.turn
	if now == nil || now.who != id || now.over || len(t.Log.Events()) > now.began {
		return
	}
	now.over, now.passed = true, true
	now.cancel()
}

func (t *Table) seated(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.played.seated[id]
}

// sits is the same for a caller who holds mu.
func (t *Table) sits(id string) bool { return t.played.seated[id] }

// sitting is which of these characters people are playing.
func (t *Table) sitting(ids []string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !t.seated(id) })
}

// stir records what a character has been nudged with, for them alone.
func (t *Table) stir(now *turn) error {
	id := now.who
	t.mu.Lock()
	n, nudged := t.played.nudges[id]
	delete(t.played.nudges, id)
	t.mu.Unlock()
	if !nudged {
		return nil
	}
	now.freely = true
	_, err := t.write(game.Event{Kind: game.Nudge, Actor: id, Text: n.text, Place: n.place, SeenBy: []string{id}})
	return err
}

// keen is everyone who should go next, out of turn, and hasn't had all the turns
// they can in this round.
func (t *Table) keen(turns map[string]int) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(t.played.eager), func(id string) bool { return turns[id] >= maxTurnsEach })
}

func (t *Table) served(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.played.eager = except(t.played.eager, []string{id})
}

// person is the seat of a character somebody plays themselves. They have the
// page to read, so it is only told when to wait for them.
type person struct {
	table *Table
	id    string
}

func (p person) Turn(ctx context.Context, _ string) (string, error) {
	p.table.mu.Lock()
	now := p.table.turn
	p.table.mu.Unlock()
	p.table.Asking(p.id, now.only())
	defer p.table.Asking("", "")
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-now.done:
		return "", nil
	}
}

func (person) Close() {}

// only is what a turn is for, if it isn't one like any other.
func (n *turn) only() game.Kind {
	switch n.purpose {
	case toBrace:
		return game.Struck
	case toGrow:
		return game.Offered
	case toRecord:
		return game.Journal
	}
	return ""
}
