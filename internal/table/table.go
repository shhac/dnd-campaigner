// Package table runs a session of play. It decides whose turn it is, rolls the
// dice, records what happens and who witnessed it, and ends the session. The
// models only play.
package table

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	// maxRounds is how many times play goes round before a scene is closed for
	// the GM.
	maxRounds = 6
	// maxQuiet is how many rounds a character can go without a turn.
	maxQuiet = 3
	// maxTurnsEach is how often one character can go in a round, so two of them
	// can talk without shutting out the rest.
	maxTurnsEach = 2
)

// Config is what a session is played with.
type Config struct {
	Campaign *campaign.Campaign
	Gallery  art.Gallery // the campaign's pictures, if it has any
	Log      *game.Log
	Settings game.Settings
	Opener   seat.Opener
	Roll     dice.Roller
	GM       seat.Model
	Player   seat.Model
	NPC      seat.Model
	// Own is a model for one person alone, by the name the log gives them.
	Own map[string]seat.Model
	// Draw makes a picture of someone nobody has drawn and says which extra it
	// is, for an owner who wants that.
	Draw func(context.Context, art.Looks) (string, error)
	// TurnLimit is how long one turn may take.
	TurnLimit time.Duration
	// Status is told what the table is doing, for the owner to watch.
	Status func(string)
	// Thinking is told whose turn it is as each one starts, and nobody when one
	// ends. It must not wait for anything.
	Thinking func(who string)
	// Hold is asked before each turn, and returns when play may go on.
	Hold func(context.Context) error
	// Asking is told when it is up to a person what a character does, and nobody
	// once they have done it. Journal is whether only that is left to write.
	Asking func(who string, journal bool)
}

// Table is one session under way.
type Table struct {
	Config

	chairs map[string]*chair
	// life is the whole session's context. A seat opened in the middle of someone
	// else's turn has to outlive that turn.
	life context.Context
	// quiet counts the rounds since each character's last turn, and rounds
	// those since the scene began, so it is 0 until somebody has played in it.
	// Both start afresh when a game is continued.
	quiet  map[string]int
	rounds int
	// owed is who was still to have a turn when a round was cut short.
	owed []string

	portraits portraits

	// mu guards turn, played and unseen: tool calls arrive on another goroutine while the
	// table waits for the model to finish, and people come and go as they like.
	mu     sync.Mutex
	turn   *turn
	played played
	unseen map[string]stealth
}

// turn is the one now being taken.
type turn struct {
	who     string
	closing bool // the session is over: only private records are open
	ending  bool // the last words of a prologue, which nobody answers

	acted     bool
	said, did int
	tried     bool
	handed    []string // characters the GM handed over to
	failure   error    // a fault of the table's own, such as a full disk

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

// New prepares a table.
func New(c Config) *Table {
	if c.Status == nil {
		c.Status = func(string) {}
	}
	if c.Thinking == nil {
		c.Thinking = func(string) {}
	}
	if c.Hold == nil {
		c.Hold = func(context.Context) error { return nil }
	}
	if c.Asking == nil {
		c.Asking = func(string, bool) {}
	}
	return &Table{Config: c, chairs: map[string]*chair{}, quiet: map[string]int{}, unseen: map[string]stealth{}, portraits: newPortraits(), played: newPlayed()}
}

// Play runs the session until it ends or ctx is cancelled. A cancelled session
// can be picked up where it stopped.
func (t *Table) Play(ctx context.Context) error {
	defer t.leave()
	t.life = ctx
	if err := t.begin(); err != nil {
		return err
	}
	if err := t.prologue(ctx); err != nil {
		return err
	}
	if err := t.arrival(); err != nil {
		return err
	}
	if err := t.sit(); err != nil {
		return err
	}
	for {
		scene := t.state().Beats
		next, err := t.gmTurn(ctx)
		if err != nil {
			return err
		}
		if t.finished() {
			return t.end(ctx)
		}
		if t.state().Beats == scene {
			next = append(next, slices.DeleteFunc(t.owed, func(id string) bool { return slices.Contains(next, id) || !t.about(id) })...)
		}
		if t.owed, err = t.round(ctx, next); err != nil {
			return err
		}
	}
}

// about is whether someone is still in play.
func (t *Table) about(id string) bool {
	s := t.state()
	_, outside := s.Cast[id]
	return outside || slices.Contains(s.Present(), id)
}

func (t *Table) state() game.State { return game.Replay(t.Log.Events()) }

func (t *Table) finished() bool { return t.state().Beats >= t.Settings.Beats }

// begin opens a session, unless the last one was cut short.
func (t *Table) begin() error {
	s := t.state()
	if s.Open {
		return nil
	}
	present := s.Present()
	if len(present) == 0 {
		present = t.Campaign.Starting
	}
	if len(present) == 0 {
		return fmt.Errorf("%s has nobody to play. Add someone with: campaigner new character %s", t.Campaign.Title, t.Campaign.ID)
	}
	_, err := t.Log.Record(game.Event{Kind: game.Session, Who: present, SeenBy: withGM(present)})
	return err
}

// arrival puts the party where the story opens, unless it has already begun.
func (t *Table) arrival() error {
	if t.state().Begun {
		return nil
	}
	present := t.Campaign.Starting
	_, err := t.Log.Record(game.Event{Kind: game.Arrival, Who: present, Place: game.OpeningPlace, SeenBy: withGM(present)})
	return err
}

// gmTurn gives the GM a turn and returns who goes next.
func (t *Table) gmTurn(ctx context.Context) ([]string, error) {
	last := t.rounds >= maxRounds
	done, err := t.next(ctx, &turn{who: game.GM}, t.gmBriefing(last), gmReminder)
	if err != nil {
		return nil, err
	}
	if last && t.rounds > 0 {
		if err := t.closeScene(ctx); err != nil {
			return nil, err
		}
	}
	t.rounds++
	if len(done.handed) > 0 {
		return done.handed, nil
	}
	return t.quietest(), nil
}

// closeScene ends a scene that has run its length. The last one of a session
// gets a final word from the GM, so it doesn't stop mid-breath.
func (t *Table) closeScene(ctx context.Context) error {
	defer func() { t.rounds = 0 }()
	if t.state().Beats+1 >= t.Settings.Beats {
		if _, err := t.next(ctx, &turn{who: game.GM}, lastWord, ""); err != nil {
			return err
		}
	}
	if t.finished() {
		return nil
	}
	_, err := t.Log.Record(game.Event{Kind: game.Beat, Actor: game.GM, Text: "The scene ran its length.", SeenBy: []string{game.GM}})
	return err
}

func (t *Table) quietest() []string {
	present := t.state().Present()
	if len(present) == 0 {
		return nil
	}
	return []string{slices.MaxFunc(present, func(a, b string) int { return t.quiet[a] - t.quiet[b] })}
}

// round gives each named character a turn, and anyone who has been left out too
// long. Whoever is spoken to answers next, so that a reply follows what it's a
// reply to. When someone tries something the rest can't see, the round stops
// for the GM to settle it, or they'd go on as if nothing had changed. It returns
// whoever was still to come.
func (t *Table) round(ctx context.Context, queue []string) ([]string, error) {
	for _, id := range t.state().Present() {
		if t.quiet[id]++; t.quiet[id] > maxQuiet && !slices.Contains(queue, id) {
			queue = append(queue, id)
		}
	}
	turns := map[string]int{}
	for {
		first := t.keen(turns)
		queue = append(first, slices.DeleteFunc(queue, func(id string) bool { return slices.Contains(first, id) })...)
		if len(queue) == 0 {
			return nil, nil
		}
		id := queue[0]
		queue = queue[1:]
		t.served(id)
		turns[id]++
		t.quiet[id] = 0
		before := len(t.Log.Events())
		asks, reminder := t.asks(id)
		if _, err := t.next(ctx, &turn{who: id}, asks, reminder); err != nil {
			return nil, err
		}
		did := t.Log.Events()[before:]
		answering := slices.DeleteFunc(t.addressed(did), func(id string) bool { return turns[id] >= t.turnsEach(id) })
		queue = append(answering, slices.DeleteFunc(queue, func(id string) bool { return slices.Contains(answering, id) })...)
		if slices.ContainsFunc(did, t.unnoticed) {
			return queue, nil
		}
	}
}

// unnoticed is something tried that somebody who's there can't see.
func (t *Table) unnoticed(e game.Event) bool {
	return e.Kind == game.Attempt && len(e.SeenBy) < len(t.sees(e.Actor, false))
}

// turnsEach is how often someone can go in a round. The scene is the party's, so
// anyone else gets one answer unless the GM cues them.
func (t *Table) turnsEach(id string) int {
	if _, ok := game.InCast(id); ok {
		return 1
	}
	return maxTurnsEach
}

func (t *Table) asks(id string) (ask, reminder string) {
	if _, ok := game.InCast(id); ok {
		return t.clothes(id) + t.exposed(id) + fmt.Sprintf(castBriefing, t.called(id)), castReminder
	}
	return t.clothes(id) + t.exposed(id) + playerBriefing, playerReminder
}

// addressed is everyone who heard somebody speak to them, the last one spoken to
// first. The GM's own words come with a hand-over, so they don't count.
func (t *Table) addressed(events []game.Event) []string {
	var found []string
	for _, e := range slices.Backward(events) {
		if e.Kind != game.Speech || e.Actor == game.GM {
			continue
		}
		for _, id := range e.SeenBy {
			if id == game.GM || id == e.Actor || slices.Contains(found, id) {
				continue
			}
			if len(e.To) > 0 || t.mentioned(id, e.Text) {
				found = append(found, id)
			}
		}
	}
	return found
}

func (t *Table) mentioned(id, text string) bool {
	if c, ok := t.Campaign.Character(id); ok {
		return c.Mentioned(text)
	}
	role, ok := t.state().Cast[id]
	return ok && campaign.Named(text, role.Name, role.Called)
}

// end lets everyone write their private record, then closes the session.
func (t *Table) end(ctx context.Context) error {
	present := t.state().Present()
	for _, id := range append(present, game.GM) {
		asks, reminder := journalPrompt, "Write it with journal."
		if id == game.GM {
			asks, reminder = notePrompt, "Write it with note."
		}
		if _, err := t.next(ctx, &turn{who: id, closing: true}, asks, reminder); err != nil {
			return err
		}
	}
	_, err := t.Log.Record(game.Event{Kind: game.Session, Closed: true, SeenBy: withGM(present)})
	return err
}

// next gives someone a turn of their own, once whoever is watching is ready for
// it. A cue isn't one, because the GM's time is running while it's taken.
func (t *Table) next(ctx context.Context, now *turn, ask, reminder string) (*turn, error) {
	if err := t.Hold(ctx); err != nil {
		return now, err
	}
	if err := t.hang(); err != nil {
		return now, err
	}
	t.Thinking(now.who)
	defer t.Thinking("")
	return t.take(ctx, now, ask, reminder)
}

// take gives someone a turn. One that does nothing gets a single reminder.
func (t *Table) take(ctx context.Context, now *turn, ask, reminder string) (*turn, error) {
	if err := t.stir(now.who); err != nil {
		return now, err
	}
	t.begins(now.who)
	if t.seated(now.who) {
		t.Status("It's up to whoever is playing " + t.name(now.who))
	} else {
		t.Status(t.name(now.who) + " is thinking")
	}
	if err := t.ask(ctx, now, ask); err != nil {
		return now, err
	}
	if reminder != "" && !t.fulfilled(now) {
		if err := t.ask(ctx, now, reminder); err != nil {
			return now, err
		}
	}
	return now, nil
}

// fulfilled is whether a turn did what it was for: any act from a player, and a
// hand-over from the GM unless there is nothing left to hand over.
func (t *Table) fulfilled(n *turn) bool {
	if n.who == game.GM && !n.closing && !n.ending {
		return len(n.handed) > 0 || t.finished()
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
	if _, ok := game.InCast(who); ok {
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

func (t *Table) name(id string) string {
	if c, ok := t.Campaign.Character(id); ok {
		return c.Name
	}
	if _, ok := game.InCast(id); ok {
		return t.called(id)
	}
	return "The Game Master"
}

// namesTo is what one person would call some others.
func (t *Table) namesTo(who string, ids []string) []string {
	all := t.names(ids)
	for i, id := range ids {
		if _, told := game.Names(t.Log.Events(), id); told[who] != "" {
			all[i] = told[who]
		}
	}
	return all
}

// fullName is who someone knows themselves to be.
func (t *Table) fullName(id string) string {
	if role, ok := t.state().Cast[id]; ok {
		return role.Name
	}
	return t.name(id)
}

func (t *Table) names(ids []string) []string {
	all := make([]string, 0, len(ids))
	for _, id := range ids {
		all = append(all, t.name(id))
	}
	return all
}
