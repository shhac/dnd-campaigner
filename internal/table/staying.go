package table

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file lets whoever's watching choose where play is while the party is apart.
// They choose people rather than a place, so that it goes with them. Nothing happens
// to anybody elsewhere until play gets back to them.

// stay is who play stays with, if anybody has been chosen. It has a lock of its own,
// because it's asked about with the table's held and without.
type stay struct {
	mu  sync.Mutex
	who []string
}

func (s *stay) choose(who []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.who = who
}

func (s *stay) chosen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.who)
}

// StayWith has play go to wherever somebody is and stay there, once what's going on
// has been settled. With nobody named, it goes where the story does again.
func (t *Table) StayWith(id string) error {
	if id == "" {
		t.stay.choose(nil)
		return nil
	}
	if err := t.playable(id); err != nil {
		return err
	}
	there := t.able(t.state().At(t.whereabouts(id)))
	if len(there) == 0 {
		return seat.Refuse("Nobody there can do anything just now.")
	}
	t.stay.choose(there)
	return nil
}

// Staying is who play has been told to stay with, by the log's names.
func (t *Table) Staying() []string { return t.stay.chosen() }

// stayingAt is where play has been told to be, or nowhere. If those it stays with have
// parted, that's with whoever of them it's already with.
func (t *Table) stayingAt() string {
	with := t.stay.chosen()
	if len(with) == 0 || len(places(t.state())) < 2 {
		return ""
	}
	with = t.able(slices.DeleteFunc(with, func(id string) bool { return !t.about(id) }))
	if slices.ContainsFunc(with, t.inView) {
		return t.view.place
	}
	if len(with) == 0 {
		return ""
	}
	return t.whereabouts(with[0])
}

// stays is whether play is where somebody has told it to stay.
func (t *Table) stays() bool { return t.view.place != "" && t.stayingAt() == t.view.place }

// calledAway is whether play should be somewhere else, and can be. Whatever is up in the
// air where it is comes down first.
func (t *Table) calledAway() bool {
	s, there := t.state(), t.stayingAt()
	return there != "" && there != t.view.place && len(s.Pending) == 0 && s.Blow == nil
}

// goThere takes play to where it's been told to be, before the GM's turn, and tells the
// GM so. It forgets about it once the party is together again.
func (t *Table) goThere() string {
	if len(places(t.state())) < 2 {
		t.stay.choose(nil)
		return ""
	}
	went := t.calledAway()
	if went {
		t.view = view{place: t.stayingAt()}
	}
	if !t.stays() {
		return ""
	}
	here := strings.Join(t.names(t.able(t.state().At(t.view.place))), ", ")
	if went {
		return fmt.Sprintf("Whoever is watching has gone over to %q, to stay with %s for now. Pick up there from where things had got to, and hand over to somebody there. Nothing happens to anybody elsewhere until play gets back to them.", t.view.place, here)
	}
	return fmt.Sprintf("Whoever is watching has chosen to stay at %q for now, so hand over to somebody there: %s. What you tell anybody elsewhere waits until play gets back to them.", t.view.place, here)
}
