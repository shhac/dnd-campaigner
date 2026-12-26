package game

import (
	"maps"
	"slices"
)

// This file keeps what people are ready to do as soon as something happens.

func (s *State) ready(e Event) {
	if e.Closed {
		delete(s.Ready, e.Actor)
		return
	}
	s.Ready[e.Actor] = e
}

// Waiting is everybody's plan that nothing has set off, oldest first, and Sprung is
// whoever has one that something has.
func (s State) Waiting() []Event {
	return slices.DeleteFunc(s.plans(), func(e Event) bool { return e.Of > 0 })
}

func (s State) Sprung() []string {
	var ids []string
	for _, e := range s.plans() {
		if e.Of > 0 {
			ids = append(ids, e.Actor)
		}
	}
	return ids
}

func (s State) plans() []Event {
	return slices.SortedFunc(maps.Values(s.Ready), func(a, b Event) int { return a.Seq - b.Seq })
}
