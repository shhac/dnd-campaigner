package table

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// purpose is what a turn is for.
type purpose int

const (
	toPlay   purpose = iota // like any other
	toEnd                   // the last words of a prologue or of the story, which nobody answers
	toPart                  // the last words of a session, so nothing in it can wait
	toBrace                 // an attack is about to land, and they can do something about it
	toRecord                // the session is over, and they write their private record
	toGrow                  // the same, and they choose how they've grown
)

// turn is the one now being taken.
type turn struct {
	who string
	purpose

	acted     bool
	said, did int
	tried     bool
	breath    bool       // whatever they're sending was sent before they heard that a try had ended their turn
	legs      int        // how many places they've walked to
	met       bool       // and there was somebody at the last of them
	lost      bool       // or it hasn't been described yet
	freely    bool       // they can tell a secret without being stopped, because the owner or the GM has seen to that
	invited   bool       // the GM has said what this is their moment to tell
	sneaked   bool       // they rolled to do things unseen, and nobody notices this turn
	noticed   bool       // or somebody does
	besides   string     // what else to answer them with, once what they're doing is done
	torn      bool       // they've rolled on a conflict of their own
	handed    []string   // characters the GM handed over to
	vetted    int        // how often what they were about to tell was stopped
	stopped   []string   // and what it was, which goes through a second time
	unsaid    bool       // their last words to the party were refused, so nobody has heard them
	thought   bool       // they've thought back over something
	read      []string   // which of the campaign's files the GM has opened
	waits     int        // how many attacks in a row have waited for an answer
	struck    []string   // whom the table has taken harm from for an attack
	stopsOn   game.Event // the question that the GM is stopping the session on, once it has said that it is
	warned    []string   // what they've been stopped for once, and may now insist on
	failure   error      // a fault of the table's own, such as a full disk

	over   bool            // the model has finished, so a late call is refused
	cues   int             // turns the GM has given others inside this one
	nested sync.WaitGroup  // those still being taken
	ctx    context.Context // ends when this turn's time does

	began  int  // how much had happened when it started
	person bool // a person is taking it, and closes done when they have
	done   chan struct{}
	passed bool // somebody else has the character now, and starts it again
	cancel context.CancelFunc
}

// next gives someone a turn of their own, once whoever is watching is ready for
// it. A cue isn't one, because the GM's time is running while it's taken. What's
// written once the session is over waits for nobody: they may have gone by then, and
// it would never be saved.
func (t *Table) next(ctx context.Context, now *turn, ask, reminder string) (*turn, error) {
	if !now.closing() {
		if err := t.Hold(ctx); err != nil {
			return now, err
		}
	}
	if err := t.hang(); err != nil {
		return now, err
	}
	if err := t.furnish(); err != nil {
		return now, err
	}
	t.Thinking(now.who)
	defer t.Thinking("")
	return t.take(ctx, now, ask, reminder)
}

// take gives someone a turn. One that does nothing gets a single reminder.
func (t *Table) take(ctx context.Context, now *turn, ask, reminder string) (*turn, error) {
	if now.who != game.GM {
		if err := t.letGo(now.who); err != nil {
			return now, err
		}
	}
	if now.purpose == toBrace {
		return now, t.await(ctx, now, ask, reminder)
	}
	if now.who != game.GM && !now.closing() {
		if _, err := t.digest(now.who, t.name(now.who)); err != nil {
			return now, err
		}
	}
	if err := t.hearAsides(now.who); err != nil {
		return now, err
	}
	if err := t.stir(now); err != nil {
		return now, err
	}
	t.begins(now.who)
	delete(t.spokenTo, now.who)
	before := len(t.Log.Events())
	if err := t.await(ctx, now, ask, reminder); err != nil {
		return now, err
	}
	if now.who == game.GM || now.closing() {
		return now, nil
	}
	t.turned[now.who] = len(t.Log.Events())
	t.unwritten(now.who)
	for _, id := range t.addressed(t.Log.Events()[before:]) {
		t.spokenTo[id] = now.who
	}
	return now, t.wearsOff(now.who)
}

// await asks whoever's turn it is, and again if nothing comes of it.
func (t *Table) await(ctx context.Context, now *turn, ask, reminder string) error {
	if t.seated(now.who) {
		t.Status("It's up to whoever is playing " + t.name(now.who))
	} else {
		t.Status(t.name(now.who) + " is thinking")
	}
	if err := t.ask(ctx, now, ask); err != nil {
		return err
	}
	if reminder == "" || t.fulfilled(now) {
		return nil
	}
	return t.ask(ctx, now, reminder)
}

// fulfilled is whether a turn did what it was for: any act from a player, and a
// hand-over from the GM unless there is nothing left to hand over, or an attack has
// to be answered first.
func (t *Table) fulfilled(n *turn) bool {
	if n.who == game.GM && !n.closing() && n.purpose != toEnd {
		return len(n.handed) > 0 || t.state().Blow != nil || t.finished() || len(t.able(t.state().Present())) == 0
	}
	return n.acted
}

// ask sends one message, and tries once more with a new session if the first
// one broke. A turn that had already done something isn't repeated, because what
// it did is on the record.
func (t *Table) ask(ctx context.Context, now *turn, text string) error {
	err := t.send(ctx, now, text)
	if err == nil {
		return nil
	}
	t.stand(now.who)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if now.failure != nil {
		return now.failure
	}
	t.Status(fmt.Sprintf("%s's session stopped (%v), so it is starting again", t.name(now.who), err))
	if now.acted {
		return nil
	}
	if err := t.send(ctx, now, text); err != nil {
		return fmt.Errorf("%s's session stopped twice. The game is saved, so you can continue it later: %w", t.name(now.who), err)
	}
	return nil
}

// send has a turn taken by whoever has the character, and again if they change
// before anything has come of it.
func (t *Table) send(ctx context.Context, now *turn, text string) error {
	for {
		err := t.attempt(ctx, now, text)
		if !now.passed || ctx.Err() != nil {
			return err
		}
		t.stand(now.who)
	}
}

func (t *Table) attempt(ctx context.Context, now *turn, text string) error {
	limited, cancel := t.limited(ctx, now.who)
	defer cancel()
	// Whoever sits down from here on finds this turn already begun, so nobody can
	// take a seat between its being chosen and used.
	previous := t.start(now, limited, cancel)
	c, err := t.chair(now.who)
	if err == nil {
		err = c.turn(limited, text)
	}
	cancel()
	t.finish(now, previous)
	return errors.Join(now.failure, err)
}

// limited is how long somebody has. A person has as long as they like.
func (t *Table) limited(ctx context.Context, who string) (context.Context, context.CancelFunc) {
	if t.seated(who) {
		return context.WithCancel(ctx)
	}
	if game.Outside(who) {
		return context.WithTimeout(ctx, min(t.TurnLimit, cueLimit))
	}
	return context.WithTimeout(ctx, t.TurnLimit)
}

// start makes this the turn being taken, and returns the one it interrupts.
func (t *Table) start(now *turn, ctx context.Context, cancel context.CancelFunc) *turn {
	t.mu.Lock()
	defer t.mu.Unlock()
	previous := t.turn
	now.over, now.passed, now.ctx, now.cancel = false, false, ctx, cancel
	now.began, now.person, now.done = len(t.Log.Events()), t.played.seated[now.who], make(chan struct{})
	t.turn = now
	return previous
}

// finish closes a turn to further calls, waits for any taken inside it, and
// gives the table back to whoever had it.
func (t *Table) finish(now, previous *turn) {
	t.mu.Lock()
	now.over = true
	t.mu.Unlock()
	now.nested.Wait()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.turn = previous
}

// fail stops the table for a fault met during a turn. A turn that was cut short
// isn't a fault, and is dealt with where its time is kept.
func (t *Table) fail(now *turn, err error) {
	if now.ctx.Err() != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now.failure = errors.Join(now.failure, err)
}

// closing is whether the session is over, so that only private records are open.
func (n *turn) closing() bool { return n.purpose == toRecord || n.purpose == toGrow }

// once is whether this is the first time in the turn that somebody is stopped for
// something. The second time it goes through, because it may be just what they mean.
// Ask it last, once there's something to stop them for.
func (n *turn) once(what string) bool {
	if slices.Contains(n.warned, what) {
		return false
	}
	n.warned = append(n.warned, what)
	return true
}

// spent is whether a person's turn has nothing left in it: the Game Master has
// something to settle, or the journal is written, or the table has a fault.
func (n *turn) spent() bool {
	return n.tried || n.lost || ((n.closing() || n.purpose == toBrace) && n.acted) || n.failure != nil
}

// finished ends a person's turn. The caller holds mu.
func (n *turn) finished() {
	n.over, n.acted = true, true
	close(n.done)
}

// allowsWords is the same for speech, which can go along with what they try. They say
// it as they do it, before anybody knows how that goes.
func (n *turn) allowsWords(text string) error {
	if n.breath && !n.lost {
		return needs(text)
	}
	return n.allows(text)
}

// allows is what every public act has to pass: something to say, and nothing
// left for the GM to settle first.
func (n *turn) allows(text string) error {
	if n.tried {
		return waiting
	}
	if n.lost {
		return undescribed
	}
	return needs(text)
}
