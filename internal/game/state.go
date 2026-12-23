package game

import (
	"maps"
	"slices"
)

// State is where a game stands, worked out from its log.
type State struct {
	Places   map[string]string // where each character in the game is
	Sessions int
	Open     bool // a session is under way
	Beats    int  // beats closed this session
	// Pending are attempts the GM hasn't settled, oldest first.
	Pending []Event
}

// Replay works out the state after some events.
func Replay(events []Event) State {
	s := State{Places: map[string]string{}}
	for _, e := range events {
		s.apply(e)
	}
	return s
}

func (s *State) apply(e Event) {
	switch e.Kind {
	case Session:
		s.Open = !e.Closed
		s.Pending = nil
		if e.Closed {
			return
		}
		s.Sessions++
		s.Beats = 0
	case Arrival, Move:
		for _, id := range e.Who {
			s.Places[id] = e.Place
		}
	case Beat:
		s.Beats++
	case Attempt:
		s.Pending = append(s.Pending, e)
	case Ruling:
		s.Pending = slices.DeleteFunc(s.Pending, func(a Event) bool { return a.Seq == e.Settle })
	}
}

// Present is every character in the game, in a steady order.
func (s State) Present() []string { return slices.Sorted(maps.Keys(s.Places)) }

// Beside is everyone in the same place as a character, themselves included.
func (s State) Beside(id string) []string {
	place, ok := s.Places[id]
	if !ok {
		return nil
	}
	return s.At(place)
}

// At is everyone in a place.
func (s State) At(place string) []string {
	return slices.DeleteFunc(s.Present(), func(id string) bool { return s.Places[id] != place })
}

// Together reports whether the whole party is in one place.
func (s State) Together() bool {
	present := s.Present()
	return len(present) > 0 && len(s.Beside(present[0])) == len(present)
}
