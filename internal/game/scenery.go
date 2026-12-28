package game

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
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
	// Since is what has changed since Open was said, oldest first.
	Since []string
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
		sight.Over, sight.Air, sight.Since = cmp.Or(e.Over, sight.Over), e.Air, nil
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

// alter has one thing about a place be different, for anybody there or for those who
// know of it.
func (s *State) alter(e Event) {
	sight := s.Sights[e.Place]
	if len(e.Who) > 0 {
		known := maps.Clone(sight.Known)
		if known == nil {
			known = map[string]string{}
		}
		for _, id := range e.Who {
			known[id] = strings.TrimSpace(known[id] + " " + e.Text)
		}
		sight.Known = known
		s.Sights[e.Place] = sight
		return
	}
	if e.Stale != "" {
		sight.Open = strings.Join(strings.Fields(strings.Replace(sight.Open, e.Stale, "", 1)), " ")
		sight.Since = slices.DeleteFunc(slices.Clone(sight.Since), func(said string) bool { return said == e.Stale })
	}
	sight.Since = append(slices.DeleteFunc(slices.Clone(sight.Since), func(said string) bool { return sameThing(said, e.Text) }), e.Text)
	if len(e.Ways)+len(e.Shut) == 0 {
		s.Sights[e.Place] = sight
		return
	}
	sight.Ways = slices.DeleteFunc(union(sight.Ways, e.Ways), func(way string) bool { return slices.Contains(e.Shut, way) })
	s.Sights[e.Place] = sight
	s.join(e.Place, sight.Ways, sight.Earshot)
}

// ended is where one sentence ends and another starts.
var ended = regexp.MustCompile(`[.!?]['”’"]?\s+`)

func sentences(text string) []string {
	var all []string
	from := 0
	for _, at := range ended.FindAllStringIndex(text, -1) {
		all, from = append(all, strings.TrimSpace(text[from:at[1]])), at[1]
	}
	return append(all, strings.TrimSpace(text[from:]))
}

// Says finds the sentence with these words in it, of what a place was described as or
// of what has changed there since. There's none if it's the whole description, because
// something has to be said.
func (s Sight) Says(words string) string {
	said := sentences(s.Open)
	if len(said) < 2 {
		said = nil
	}
	words = strings.Trim(strings.Join(strings.Fields(words), " "), " .")
	if words == "" {
		return ""
	}
	said = append(said, s.Since...)
	i := slices.IndexFunc(said, func(one string) bool { return strings.Contains(strings.ToLower(one), strings.ToLower(words)) })
	if i < 0 {
		return ""
	}
	return said[i]
}

// StillSays is anything still said of a place that's about the same thing as this
// change, and so may not be true any more. An earlier change that starts by saying how
// that thing is goes by itself.
func (s Sight) StillSays(change string) string {
	at := being.FindStringIndex(change)
	if at == nil {
		return ""
	}
	thing := Words(change[:at[0]])
	for _, one := range slices.Concat(sentences(s.Open), s.Since) {
		if len(thing) > 0 && Within(thing, Words(one)) && !(slices.Contains(s.Since, one) && sameThing(one, change)) {
			return one
		}
	}
	return ""
}

// being is where what's said of a thing starts.
var being = regexp.MustCompile(`(?i) (is|are|has|have|stands?|sits?|lies|lie|hangs?)\b`)

// sameThing is whether two changes are to the same thing, so that the later is how it is
// now: a hatch that was open and has been shut isn't both.
func sameThing(one, other string) bool {
	a, b := being.FindStringIndex(one), being.FindStringIndex(other)
	if a == nil || b == nil {
		return false
	}
	of, to := Words(one[:a[0]]), Words(other[:b[0]])
	return Within(of, to) || Within(to, of)
}

// Changes is what's different at a place from how it was described, if anything is.
func (s Sight) Changes() string {
	if len(s.Since) == 0 {
		return ""
	}
	return " Anybody can see what's different since, the latest last: " + strings.Join(s.Since, " ")
}

// Now is what a place is like as things stand, to be read or drawn.
func (s Sight) Now() string {
	if len(s.Since) == 0 {
		return s.Open
	}
	return s.Open + " Now: " + strings.Join(s.Since, " ")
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
