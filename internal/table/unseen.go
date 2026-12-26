package table

import (
	"fmt"
	"slices"

	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	// maxUnseen is how many of somebody's last unseenWindow turns they can do
	// something unnoticed in before it takes a roll, and maxStealthy how many for
	// somebody who is good at it. Trying it stops the round for the GM, so if it
	// were always free one person's secrets could keep everybody else waiting.
	// Nobody in the games this was measured on had done it more than twice in a
	// session.
	maxUnseen    = 2
	maxStealthy  = 3
	stealthy     = 5
	unseenWindow = 5
	// watchful is what somebody without a sheet notices, and artful how good they are
	// at not being noticed.
	watchful = 12
	artful   = 2
	sneaky   = "stealth"
)

// stealth is what somebody has lately done without anyone there noticing. Like
// quiet, it starts afresh when a game is continued.
type stealth struct {
	turns int   // how many they've had
	used  []int // the ones they did it in
	since int   // how much had happened by the last time
}

// wait is how many more turns must pass before they can do something unseen
// without a roll, counting from one of theirs.
func (s stealth) wait(turn, most int) int {
	lately := slices.DeleteFunc(slices.Clone(s.used), func(used int) bool { return used <= turn-unseenWindow })
	if len(lately) < most || slices.Contains(lately, turn) {
		return 0
	}
	return lately[len(lately)-most] + unseenWindow - turn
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

// lightness is how good somebody is at not being noticed.
func (t *Table) lightness(id string) int {
	if c, ok := t.Campaign.Character(id); ok {
		bonus, _ := c.Sheet.Modifier(sneaky)
		return bonus
	}
	return artful
}

// unrolled is how much somebody can do unseen before it takes a roll.
func (t *Table) unrolled(id string) int {
	if t.lightness(id) >= stealthy {
		return maxStealthy
	}
	return maxUnseen
}

// watch is what it takes to get something past everybody who's there.
func (t *Table) watch(id string) int {
	most := 0
	for _, other := range except(t.sees(id, false), []string{game.GM, id}) {
		notices := watchful
		if c, ok := t.Campaign.Character(other); ok {
			bonus, _ := c.Sheet.Modifier("perception")
			notices = 10 + bonus
		}
		most = max(most, notices)
	}
	return most
}

// sneaks settles whether what somebody means nobody to notice goes unnoticed,
// before anything works out who sees it. They're warned once that it takes a roll
// by now, and one roll holds for the whole turn.
func (t *Table) sneaks(now *turn, id string, hidden bool) (bool, error) {
	if !hidden || !t.watched(id) {
		return hidden, nil
	}
	u := t.lately(id)
	wait := u.wait(u.turns, t.unrolled(id))
	if wait == 0 || now.sneaked {
		return true, nil
	}
	if now.noticed {
		return false, nil
	}
	if now.once("doing more unseen") {
		return true, seat.Refuse("You've done so much unseen lately that it takes a roll now. If it goes badly, everybody here sees it. Do this again if you'll risk that, do it openly, or do something else. It won't take one in %s, or sooner if something changes.", ownTurns(wait))
	}
	mode := dice.Normal
	if t.weakened(id) != "" {
		mode = worse(mode)
	}
	rolled, needed := t.Roll.D20(t.lightness(id), mode), t.watch(id)
	now.sneaked = rolled.Total >= needed
	now.noticed = !now.sneaked
	outcome := map[bool]string{true: "Nobody notices.", false: "Somebody notices."}[now.sneaked]
	_, err := t.write(t.voiced(game.Event{Kind: game.Roll, Actor: id, Text: game.RollText(sneaky, rolled), Roll: &rolled, Need: needed, Outcome: outcome, SeenBy: []string{game.GM, id}}))
	now.besides = fmt.Sprintf(" You rolled %d for doing it unseen, and needed %d. %s", rolled.Total, needed, map[bool]string{true: "Nobody noticed.", false: "Everybody here saw it."}[now.sneaked])
	return now.sneaked, err
}

// hid counts something done unseen, and says so once more of it would take a roll.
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
	wait := u.wait(u.turns+1, t.unrolled(id))
	if wait == 0 {
		return ""
	}
	return fmt.Sprintf(" Doing anything else unseen takes a roll for %s, unless something changes.", ownTurns(wait))
}

// exposed reminds somebody, as their turn comes, that hiding anything takes a
// roll. It takes mu itself.
func (t *Table) exposed(id string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	u := t.lately(id)
	wait := u.wait(u.turns+1, t.unrolled(id))
	if wait == 0 || !t.watched(id) {
		return ""
	}
	return fmt.Sprintf("You've done a lot unseen lately, so doing any more of it takes a roll, and if that goes badly everybody here sees it. It won't take one in %s, or sooner if something changes.\n\n", ownTurns(wait))
}

func ownTurns(n int) string {
	if n == 1 {
		return "1 more turn of yours"
	}
	return fmt.Sprintf("%d more turns of yours", n)
}
