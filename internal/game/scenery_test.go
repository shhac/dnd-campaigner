package game

import "testing"

func TestNightFallsEverywhereButACellarKeepsItsOwnDark(t *testing.T) {
	s := Replay([]Event{
		{Kind: Setting, Place: "the inn", Look: "inn", Light: Day},
		{Kind: Setting, Place: "below", Look: "cellar", Light: "torchlight"},
		{Kind: Setting, Place: "the yard", Look: "yard", Light: Night},
	})
	for place, want := range map[string]Look{
		"the inn":  {"inn", Night},
		"below":    {"cellar", "torchlight"},
		"the yard": {"yard", Night},
		"the road": {"", Night},
	} {
		if got := s.Scenery(place); got != want {
			t.Errorf("%s looks like %v, not %v", place, got, want)
		}
	}
}
