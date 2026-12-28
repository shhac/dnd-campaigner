package game

import (
	"slices"
	"testing"
)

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

func TestTheLaterOfTwoChangesToAThingStands(t *testing.T) {
	for _, c := range []struct {
		said []string
		want []string
	}{
		{[]string{"The cellar hatch is open.", "The hatch is shut, with a bar through it."}, []string{"The hatch is shut, with a bar through it."}},
		{[]string{"The front door is open.", "The back door is shut."}, []string{"The front door is open.", "The back door is shut."}},
		{[]string{"The lamp is out.", "Glass all over the floor.", "The lamp is lit."}, []string{"Glass all over the floor.", "The lamp is lit."}},
	} {
		s := Begin()
		s.Apply(Event{Kind: Described, Place: "the store", Text: "A long room."})
		for _, text := range c.said {
			s.Apply(Event{Kind: Altered, Place: "the store", Text: text})
		}
		if got := s.Sights["the store"].Since; !slices.Equal(got, c.want) {
			t.Errorf("after %q, what holds is %q", c.said, got)
		}
	}
}
