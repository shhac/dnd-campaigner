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
	// Cast is everyone outside the party who has a player of their own just now.
	Cast map[string]Role
	// Pending are attempts the GM hasn't settled, oldest first.
	Pending []Event
}

// Role is someone outside the party: who they are, what the party calls them,
// and where they are.
type Role struct{ Name, Called, Place string }

// Begin is a game in which nothing has happened.
func Begin() State { return State{Places: map[string]string{}, Cast: map[string]Role{}} }

// Replay works out the state after some events.
func Replay(events []Event) State {
	s := Begin()
	for _, e := range events {
		s.Apply(e)
	}
	return s
}

// Apply takes in the next event.
func (s *State) Apply(e Event) {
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
			s.put(id, e.Place)
		}
	case Enter:
		for _, id := range e.Who {
			s.Cast[id] = Role{Name: e.Name, Called: e.Voice, Place: e.Place}
		}
	case Exit:
		for _, id := range e.Who {
			delete(s.Cast, id)
		}
	case Beat:
		s.Beats++
	case Attempt:
		s.Pending = append(s.Pending, e)
	case Ruling:
		s.Pending = slices.DeleteFunc(s.Pending, func(a Event) bool { return a.Seq == e.Settle })
	}
}

func (s *State) put(id, place string) {
	role, ok := s.Cast[id]
	if !ok {
		s.Places[id] = place
		return
	}
	role.Place = place
	s.Cast[id] = role
}

// Present is every party member in the game, in a steady order.
func (s State) Present() []string { return slices.Sorted(maps.Keys(s.Places)) }

// Beside is everyone in the same place as someone, in the party or not,
// themselves included.
func (s State) Beside(id string) []string {
	place, ok := s.Where(id)
	if !ok {
		return nil
	}
	return s.Company(place)
}

// Where is the place someone is in, and whether they are anywhere.
func (s State) Where(id string) (string, bool) {
	if place, ok := s.Places[id]; ok {
		return place, true
	}
	role, ok := s.Cast[id]
	return role.Place, ok
}

// Company is everyone in a place, the party first.
func (s State) Company(place string) []string {
	others := slices.DeleteFunc(slices.Sorted(maps.Keys(s.Cast)), func(id string) bool { return s.Cast[id].Place != place })
	return append(s.At(place), others...)
}

// At is every party member in a place.
func (s State) At(place string) []string {
	return slices.DeleteFunc(s.Present(), func(id string) bool { return s.Places[id] != place })
}

// Together reports whether the whole party is in one place.
func (s State) Together() bool {
	present := s.Present()
	return len(present) > 0 && len(s.At(s.Places[present[0]])) == len(present)
}
