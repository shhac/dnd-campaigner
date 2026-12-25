package table

import (
	"fmt"
	"slices"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	// maxUnseen is how many of somebody's last unseenWindow turns they can do
	// something unnoticed in. Trying it stops the round for the GM, so without a
	// limit one person's secrets could keep everybody else waiting. Nobody in the
	// games this was measured on had done it more than twice in a session.
	maxUnseen    = 2
	unseenWindow = 5
)

// stealth is what somebody has lately done without anyone there noticing. Like
// quiet, it starts afresh when a game is continued.
type stealth struct {
	turns int   // how many they've had
	used  []int // the ones they did it in
	since int   // how much had happened by the last time
}

// wait is how many more turns must pass before they can do something unseen,
// counting from one of theirs.
func (s stealth) wait(turn int) int {
	lately := slices.DeleteFunc(slices.Clone(s.used), func(used int) bool { return used <= turn-unseenWindow })
	if len(lately) < maxUnseen || slices.Contains(lately, turn) {
		return 0
	}
	return lately[len(lately)-maxUnseen] + unseenWindow - turn
}

// begins counts another turn of somebody's.
func (t *Table) begins(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	u := t.lately(id)
	u.turns++
	t.unseen[id] = u
	delete(t.guards, id)
}

// lately is what somebody has done unseen since things last changed for them. The
// caller holds mu, as for everything below.
func (t *Table) lately(id string) stealth {
	u := t.unseen[id]
	if t.freshStart(id, u.since) {
		u.used = nil
	}
	return u
}

// freshStart is whether things are different enough for somebody to try again: a new
// scene, another place, someone joining them, or dice of the GM's, as in a
// fight. Only what they know of counts, or being allowed would tell them of the
// rest.
func (t *Table) freshStart(id string, since int) bool {
	return slices.ContainsFunc(t.Log.Events()[since:], func(e game.Event) bool {
		switch e.Kind {
		case game.Beat:
			return true
		case game.Move, game.Arrival, game.Hurt, game.Rest:
			return e.Witnessed(id)
		case game.Roll:
			return e.Actor == game.GM && e.Witnessed(id)
		}
		return false
	})
}

// watched is whether anybody is there to hide something from.
func (t *Table) watched(id string) bool { return len(t.sees(id, false)) > len(t.sees(id, true)) }

// hides says whether somebody can do something unseen now.
func (t *Table) hides(id string) error {
	if !t.watched(id) {
		return nil
	}
	u := t.lately(id)
	if wait := u.wait(u.turns); wait > 0 {
		return seat.Refuse("You've done so much unseen lately that somebody would notice. You can again in %s, or sooner if something changes. Do it openly, or do something else.", ownTurns(wait))
	}
	return nil
}

// hid counts something done unseen, and says so once it can't be done again yet.
func (t *Table) hid(id string) string {
	if !t.watched(id) {
		return ""
	}
	u := t.lately(id)
	if !slices.Contains(u.used, u.turns) {
		u.used = append(u.used, u.turns)
	}
	u.since = len(t.Log.Events())
	t.unseen[id] = u
	wait := u.wait(u.turns + 1)
	if wait == 0 {
		return ""
	}
	return fmt.Sprintf(" You can't do anything else unseen for %s, unless something changes.", ownTurns(wait))
}

// exposed reminds somebody, as their turn comes, that they can't hide anything
// yet. It takes mu itself.
func (t *Table) exposed(id string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	u := t.lately(id)
	wait := u.wait(u.turns + 1)
	if wait == 0 || !t.watched(id) {
		return ""
	}
	return fmt.Sprintf("Anything you do this turn will be noticed. You can do something unseen again in %s, or sooner if something changes.\n\n", ownTurns(wait))
}

func ownTurns(n int) string {
	if n == 1 {
		return "1 more turn of yours"
	}
	return fmt.Sprintf("%d more turns of yours", n)
}
