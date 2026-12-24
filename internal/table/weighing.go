package table

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/recap"
)

// closingPage is what one person's choices changed.
type closingPage struct {
	who     string
	changes []recap.Change
}

// weigh starts looking back over the session, for each of the party and for
// whoever is watching all of them. Each page is worked out from only what that
// person saw, so that nobody learns of a consequence they weren't there for. It
// takes a minute or two, so it's done while the models write their journals.
func (t *Table) weigh(ctx context.Context) <-chan []closingPage {
	done := make(chan []closingPage, 1)
	session := t.thisSession()
	if t.Weigh == nil || slices.ContainsFunc(session, func(e game.Event) bool { return e.Kind == game.Changed }) {
		done <- nil
		return done
	}
	who := append(t.state().Present(), watching)
	pages := make([]closingPage, len(who))
	var looking sync.WaitGroup
	for i, id := range who {
		pages[i].who = id
		seen := recap.Session{Moments: t.moments(id, session)}
		if !slices.ContainsFunc(seen.Moments, func(m recap.Moment) bool { return m.Choice }) {
			continue
		}
		if id != watching {
			seen.For = t.fullName(id)
		}
		looking.Go(func() {
			changes, err := t.Weigh(ctx, seen)
			if err != nil && ctx.Err() == nil {
				t.Status("the session couldn't be looked back on: " + err.Error())
			}
			pages[i].changes = changes
		})
	}
	go func() {
		looking.Wait()
		done <- pages
	}()
	return done
}

// lookBack records what was found, each for whoever it's about.
func (t *Table) lookBack(pages []closingPage) error {
	for _, p := range pages {
		if len(p.changes) == 0 {
			continue
		}
		e := game.Event{Kind: game.Changed, SeenBy: []string{p.who}}
		if p.who == watching {
			e.SeenBy = withGM(nil)
		}
		for _, c := range p.changes {
			e.Changes = append(e.Changes, game.Change(c))
		}
		if _, err := t.write(e); err != nil {
			return err
		}
	}
	return nil
}

// thisSession is everything since the session opened.
func (t *Table) thisSession() []game.Event {
	events := t.Log.Events()
	for i, e := range slices.Backward(events) {
		if e.Kind == game.Session && !e.Closed {
			return events[i+1:]
		}
	}
	return events
}

// moments is what somebody saw of a session. What they chose in earlier ones that
// was worth remembering comes first, since more may have come of it now.
func (t *Table) moments(who string, session []game.Event) []recap.Moment {
	var all []recap.Moment
	for _, e := range t.Log.Events() {
		if e.Kind != game.Changed || !t.recalls(who, e) {
			continue
		}
		for _, c := range e.Changes {
			if !slices.ContainsFunc(all, func(m recap.Moment) bool { return m.N == c.Choice }) {
				all = append(all, recap.Moment{N: c.Choice, Text: "In an earlier session: " + c.Did, Choice: true})
			}
		}
	}
	for _, e := range session {
		if !t.took(who, e) {
			continue
		}
		if text := strings.TrimSpace(t.tell(who, e)); text != "" {
			all = append(all, recap.Moment{N: e.Seq, Text: text, Choice: t.chose(who, e)})
		}
	}
	return all
}

// chose is whether an event is something this person decided to do, or anybody
// in the party for whoever is watching.
func (t *Table) chose(who string, e game.Event) bool {
	switch e.Kind {
	case game.Speech, game.Action, game.Attempt:
		return e.Actor == who || (who == watching && t.Campaign.InParty(e.Actor))
	}
	return e.Walked() && (e.Actor == who || who == watching)
}
