package table

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// This file has how a session stops. Whoever has just been asked something gets to
// answer first, unless the Game Master stops there on purpose. Then their answer is what
// the next session starts with.

const (
	// lastLaps is how often some of the party can have one more turn before the GM's
	// last word. A second lets them answer what came of the first, and no more than
	// that, or a session would never end.
	lastLaps = 2

	lastTurn = "This is the last turn you'll have in this session. The Game Master has the last word after it.\n\n"
)

// windDown gives a last turn to whoever has been asked something, or was handed over
// to, now or before, and then the GM the last word.
func (t *Table) windDown(ctx context.Context, next []string) error {
	for lap := range lastLaps {
		if err := t.lastTurns(ctx, ahead(t.hanging(), ahead(next, t.promised()))); err != nil {
			return err
		}
		words := lastWords
		if lap == lastLaps-1 {
			words = lastWord
		}
		now, err := t.next(ctx, &turn{who: game.GM, purpose: toPart}, words, "")
		if err != nil || t.finished() {
			return err
		}
		if next = now.handed; len(next) == 0 && len(t.hanging()) == 0 {
			return nil
		}
	}
	return nil
}

func (t *Table) lastTurns(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if !t.about(id) || t.state().Helpless(id) {
			continue
		}
		t.turnTo(id)
		if _, err := t.goes(ctx, id, lastTurn); err != nil {
			return err
		}
	}
	return nil
}

// hanging is whoever of the party has been asked something and hasn't answered. The
// caller doesn't hold mu.
func (t *Table) hanging() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.unanswering(allBehind)
}

// stopsOn adds to the end of a session's last scene the question it stops on, and whom
// that was put to, if it stops on one.
func (t *Table) stopsOn(over game.Event, ids []string) game.Event {
	ids = slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !t.questioned(id, t.spokenTo[id]) })
	if !t.lastScene() || len(ids) == 0 {
		return over
	}
	by := t.spokenTo[ids[0]]
	for _, e := range slices.Backward(t.Log.Events()) {
		if e.Kind == game.Speech && e.Actor == by && e.Witnessed(ids[0]) && wantsAnswer.MatchString(e.Text) {
			over.Of = e.Seq
			over.Who = slices.DeleteFunc(ids, func(id string) bool { return t.spokenTo[id] != by || !e.Witnessed(id) })
			return over
		}
	}
	return over
}

// stoppedOn is the question that the last scene in some events stopped on, and whom it
// was put to.
func (t *Table) stoppedOn(events []game.Event) (asked game.Event, who []string) {
	for _, e := range slices.Backward(events) {
		if e.Kind != game.Beat {
			continue
		}
		if e.Of == 0 {
			break
		}
		return t.Log.Events()[e.Of-1], e.Who
	}
	return game.Event{}, nil
}

// lastTime is what the session before this one stopped on, for those who still have to
// answer it and can.
func (t *Table) lastTime() (asked game.Event, who []string) {
	events := t.Log.Events()
	began := 0
	for i, e := range slices.Backward(events) {
		if e.Kind == game.Session && !e.Closed {
			began = i
			break
		}
	}
	asked, who = t.stoppedOn(events[:began])
	return asked, slices.DeleteFunc(slices.Clone(who), func(id string) bool {
		return !slices.Contains(t.state().Beside(id), asked.Actor) || slices.ContainsFunc(events[began:], func(e game.Event) bool { return e.Actor == id && e.Played() })
	})
}

// takeUp has a session start where the last one stopped.
func (t *Table) takeUp() {
	asked, who := t.lastTime()
	for _, id := range who {
		t.spokenTo[id] = asked.Actor
	}
}

// takingUp tells the GM so.
func (t *Table) takingUp() []string {
	if t.rounds > 0 || t.state().Beats > 0 {
		return nil
	}
	asked, who := t.lastTime()
	if len(who) == 0 {
		return nil
	}
	names := strings.Join(t.names(who), " and ")
	return []string{fmt.Sprintf("The last session stopped just as %s asked %s: “%s” Start there. Say where they are, and hand over to %s first.", t.name(asked.Actor), names, asked.Text, names)}
}

// leftHanging is for the journal of somebody whose answer comes first next time.
func (t *Table) leftHanging(id string) string {
	asked, who := t.stoppedOn(t.Log.Events())
	if !slices.Contains(who, id) {
		return ""
	}
	return fmt.Sprintf(" The session stopped, on purpose, just as %s asked you: “%s” You'll answer first thing next time, so don't write that you have.", t.calling(id)(asked.Actor), asked.For(id).Text)
}
