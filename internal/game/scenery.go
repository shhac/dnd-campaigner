package game

import (
	"cmp"
	"maps"
	"slices"
)

// This file has what places are like, and how the picture of each is chosen.

// Look is the picture chosen for a place, and its light if that is its own: a
// cellar's darkness has nothing to do with the hour.
type Look struct{ Picture, Light string }

const (
	Day   = "day"
	Night = "night"
)

// Sight is what a place is like to anybody there, and what else some people know
// about it, by who they are.
type Sight struct {
	Open  string
	Sort  string
	Known map[string]string
	// Over is Sky or Roof once that has been said, and Air what's in the air there
	// besides the weather.
	Over, Air string
	// Ways are the places somebody could walk to from here, and Earshot those
	// where a shout is heard. Both hold in either direction.
	Ways, Earshot []string
}

func (s *State) set(e Event) {
	if e.Light == Day || e.Light == Night {
		s.Light = e.Light
		s.Settings[e.Place] = Look{Picture: e.Look}
		return
	}
	s.Settings[e.Place] = Look{Picture: e.Look, Light: e.Light}
}

func (s *State) describe(e Event) {
	sight := s.Sights[e.Place]
	if len(e.Who) == 0 {
		sight.Open, sight.Sort, sight.Ways, sight.Earshot = e.Text, cmp.Or(e.Sort, sight.Sort), e.Ways, e.Earshot
		sight.Over, sight.Air = cmp.Or(e.Over, sight.Over), e.Air
	}
	known := maps.Clone(sight.Known)
	for _, id := range e.Who {
		if known == nil {
			known = map[string]string{}
		}
		known[id] = e.Text
	}
	sight.Known = known
	s.Sights[e.Place] = sight
	if len(e.Who) == 0 {
		s.join(e.Place, e.Ways, e.Earshot)
	}
}

// join has the places near one agree with what was last said of it, so that a
// gate barred from inside is barred from outside too.
func (s *State) join(place string, ways, earshot []string) {
	for _, near := range slices.Concat(slices.Collect(maps.Keys(s.Sights)), ways, earshot) {
		if near == place {
			continue
		}
		sight := s.Sights[near]
		sight.Ways = joined(sight.Ways, place, slices.Contains(ways, near))
		sight.Earshot = joined(sight.Earshot, place, slices.Contains(earshot, near))
		s.Sights[near] = sight
	}
}

func joined(near []string, place string, is bool) []string {
	rest := slices.DeleteFunc(slices.Clone(near), func(p string) bool { return p == place })
	if is {
		rest = append(rest, place)
	}
	return rest
}

// Scenery is the picture chosen for a place, if one was, and the light there. The
// hour is the same everywhere, even for those who weren't there when it was set.
func (s State) Scenery(place string) Look {
	look := s.Settings[place]
	if look.Light == "" {
		look.Light = s.Light
	}
	return look
}
