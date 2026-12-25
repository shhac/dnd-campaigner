package game

import (
	"maps"
	"slices"
)

// This file works out who the weather has left wet. Nobody records it: it follows
// from where people have been and what has happened there since.

// What the sky can be doing, which falls on everybody under it.
const (
	Clear    = "clear"
	Rain     = "rain"
	Storm    = "storm"
	Snow     = "snow"
	Blizzard = "blizzard"
)

// Skies are all of those, and Airs what a place can have in the air of its own.
var (
	Skies = []string{Clear, Rain, Storm, Snow, Blizzard}
	Airs  = []string{Drips, Spray, Steam, Dust}
)

const (
	Drips = "dripping"
	Spray = "spray"
	Steam = "steam"
	Dust  = "dust"
)

// What can be over somebody's head.
const (
	OpenSky = "sky"
	Roof    = "roof"
)

// How wet somebody can be.
const (
	Damp   = "damp"
	Snowy  = "snowy" // with snow on them
	Wetted = "soaked"
)

// Wet is how wet somebody is, and since when nothing more has fallen on them: how
// much they've seen happen, and the time if there was one.
type Wet struct {
	How    string
	Lines  int
	Out    int
	drying bool
}

// drying is how long it takes, by whichever of these comes first.
var drying = map[string]struct{ lines, minutes int }{
	Damp:   {8, 5},
	Snowy:  {3, 2}, // to melt, and leave them damp
	Wetted: {24, 30},
}

// Falling is whether anything is coming out of the sky.
func (s State) Falling() bool { return s.Sky != "" && s.Sky != Clear }

// Falls is what comes down on somebody who's there, or fills the air around them.
func (s State) Falls(place string) string {
	sight := s.Sights[place]
	if sight.Over == OpenSky && s.Falling() {
		return s.Sky
	}
	return sight.Air
}

func leaves(falls string) string {
	return map[string]string{Rain: Damp, Drips: Damp, Spray: Damp, Storm: Wetted, Snow: Snowy, Blizzard: Snowy}[falls]
}

// weather is what an event leaves people like. It's the last thing done with one,
// once everybody is where it puts them.
func (s *State) weather(e Event) {
	switch e.Kind {
	case Weather:
		s.Sky = e.Sky
		for _, place := range e.Ways {
			sight := s.Sights[place]
			sight.Over = OpenSky
			s.Sights[place] = sight
		}
	case Soaked:
		for _, id := range e.Who {
			s.Wet[id] = Wet{How: Wetted}
		}
	}
	for _, id := range s.InPlay() {
		s.expose(id, e)
	}
}

func (s *State) expose(id string, e Event) {
	place, _ := s.Where(id)
	wet, already := s.Wet[id]
	if left := leaves(s.Falls(place)); left != "" {
		if wet.How != Wetted {
			wet.How = left
		}
		s.Wet[id] = Wet{How: wet.How}
		return
	}
	if !already || (s.Sights[place].Over == "" && s.Falling()) { // nobody has said that they're out of it
		return
	}
	s.dry(id, wet, e.Played() && e.Witnessed(id))
}

// dry has somebody who's out of it a little drier. It takes them as long as
// drying says, in lines they've seen since or in time gone by.
func (s *State) dry(id string, wet Wet, line bool) {
	if !wet.drying {
		s.Wet[id] = Wet{How: wet.How, Out: s.Clock, drying: true}
		return
	}
	if line {
		wet.Lines++
	}
	s.Wet[id] = wet
	enough := drying[wet.How]
	if wet.Lines < enough.lines && (wet.Out == 0 || s.Clock-wet.Out < enough.minutes) {
		return
	}
	if wet.How == Snowy {
		s.Wet[id] = Wet{How: Damp, Out: s.Clock, drying: true}
		return
	}
	delete(s.Wet, id)
}

// Drenched is everybody among some people who is wet, by how.
func (s State) Drenched(ids []string) map[string][]string {
	all := map[string][]string{}
	for _, id := range slices.Sorted(maps.Keys(s.Wet)) {
		if slices.Contains(ids, id) {
			all[s.Wet[id].How] = append(all[s.Wet[id].How], id)
		}
	}
	return all
}
