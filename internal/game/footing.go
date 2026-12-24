package game

import "cmp"

// About is what people know of somebody they've met: who they are to them, and
// what has brought them here, and how they seem towards them.
type About struct{ Known, Here, Seems string }

// Aim is what somebody in the party is trying to do. Fresh is whether that has
// been said since the scene began.
type Aim struct {
	What  string
	Fresh bool
}

func (s *State) introduce(e Event) {
	for _, id := range e.Who {
		before := s.About[id]
		now := About{Known: cmp.Or(e.Text, before.Known), Here: e.Here, Seems: cmp.Or(e.Seems, before.Seems)}
		if e.Text == "" && e.Here == "" { // only how they seem has changed
			now.Here = before.Here
		}
		s.About[id] = now
	}
}

func (s *State) aim(e Event) {
	for _, id := range e.Who {
		s.Aims[id] = Aim{What: e.Text, Fresh: true}
	}
}

// drift has every aim need saying again, because a new scene has begun.
func (s *State) drift() {
	for id, a := range s.Aims {
		s.Aims[id] = Aim{What: a.What}
	}
}
