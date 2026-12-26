package game

import (
	"maps"
	"slices"
)

// This file keeps what people have asked for that only the Game Master can give
// them, because it takes time or goes somewhere nobody has described.

// What somebody can want.
const (
	ToGo    = "go"    // somewhere that isn't close by
	ToRest  = "rest"  // an hour or so off their feet
	ToSleep = "sleep" // the night through
	ToWait  = "wait"  // for time to go by

	// OnTheWay is no wish: they've stopped short of where they're going.
	OnTheWay = "on the way"
	// Company isn't either: they're off somewhere close by, and ask people along.
	Company = "company"
)

// Pauses are the ways of letting time go by that somebody can ask for.
var Pauses = []string{ToRest, ToSleep, ToWait}

func (s *State) wish(e Event) {
	switch e.Wants {
	case OnTheWay:
		s.Bound[e.Actor] = e.Place
	case Company:
	default:
		delete(s.Bound, e.Actor)
		s.Wishes[e.Actor] = e
	}
}

// granted takes in people having what they wished for, if it's one of these.
func (s *State) granted(ids []string, what ...string) {
	for _, id := range ids {
		if slices.Contains(what, s.Wishes[id].Wants) {
			delete(s.Wishes, id)
		}
	}
}

// moved is people being somewhere else. Whoever went by themselves has thought
// better of whatever they were waiting for.
func (s *State) moved(e Event) {
	for _, id := range e.Who {
		delete(s.Bound, id)
		delete(s.HeldOut, id)
	}
	if e.Walked() {
		delete(s.Wishes, e.Actor)
		return
	}
	s.granted(e.Who, ToGo)
}

// drops forgets everything that somebody was waiting for, once they've left the game.
func (s *State) drops(id string) {
	delete(s.Wishes, id)
	delete(s.Bound, id)
	delete(s.Ready, id)
	delete(s.HeldOut, id)
	s.Pending = slices.DeleteFunc(slices.Clone(s.Pending), func(a Event) bool { return a.Actor == id })
}

// Wished is every wish that hasn't been answered, oldest first.
func (s State) Wished() []Event {
	return slices.SortedFunc(maps.Values(s.Wishes), func(a, b Event) int { return a.Seq - b.Seq })
}
