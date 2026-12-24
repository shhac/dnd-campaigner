package game

import "cmp"

// About is what people know of somebody they've met: who they are to them, and
// what has brought them here.
type About struct{ Known, Here string }

// Aim is what somebody in the party is trying to do. Fresh is whether that has
// been said since the scene began.
type Aim struct {
	What  string
	Fresh bool
}

func (s *State) introduce(e Event) {
	for _, id := range e.Who {
		s.About[id] = About{Known: cmp.Or(e.Text, s.About[id].Known), Here: e.Here}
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
