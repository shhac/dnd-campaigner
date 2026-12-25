package game

import (
	"strings"
	"testing"
)

const yard, kitchen, cellar = "the yard", "the kitchen", "the cellar"

// outside is a game with Ossara and Lasinne in the yard, under this sky.
func outside(sky string) State {
	s, both := Begin(), []string{"ossara", "lasinne"}
	for _, e := range []Event{
		{Kind: Time, Clock: 600},
		{Kind: Arrival, Who: both, Place: yard},
		{Kind: Described, Place: yard, Over: OpenSky},
		{Kind: Described, Place: kitchen, Over: Roof},
		{Kind: Weather, Sky: sky},
	} {
		s.Apply(e)
	}
	return s
}

func (s *State) hear(lines int, who ...string) {
	for range lines {
		s.Apply(Event{Kind: Speech, Actor: "lasinne", SeenBy: who})
	}
}

func (s *State) send(id, place string) {
	s.Apply(Event{Kind: Move, Who: []string{id}, Place: place})
}

func TestSomebodyDriesOnceTheyAreOutOfTheRain(t *testing.T) {
	for _, c := range []struct {
		sky     string
		lines   int
		minutes int
		want    string
	}{
		{Rain, 0, 0, Damp},
		{Rain, 7, 0, Damp},
		{Rain, 8, 0, ""},
		{Rain, 0, 4, Damp},
		{Rain, 0, 5, ""},
		{Storm, 8, 5, Wetted},
		{Storm, 24, 0, ""},
		{Storm, 0, 30, ""},
		{Snow, 2, 0, Snowy},
		{Snow, 3, 0, Damp},
		{Snow, 11, 0, ""},
		{Clear, 0, 0, ""},
	} {
		s := outside(c.sky)
		s.send("ossara", kitchen)
		s.hear(c.lines, "ossara")
		s.hear(20, "lasinne") // which Ossara can't hear
		s.Apply(Event{Kind: Time, Clock: 600 + c.minutes})
		if got := s.Wet["ossara"].How; got != c.want {
			t.Errorf("after %d lines and %d minutes out of the %s, Ossara is %q and not %q", c.lines, c.minutes, c.sky, got, c.want)
		}
		if still := s.Wet["lasinne"].How; (still == "") != (c.sky == Clear) {
			t.Errorf("Lasinne, still out in the %s, is %q", c.sky, still)
		}
	}
}

func TestWeatherReachesOnlyWhatIsUnderTheSky(t *testing.T) {
	s := outside(Rain)
	s.Apply(Event{Kind: Described, Place: cellar, Over: Roof, Air: Drips})
	for place, want := range map[string]string{yard: Rain, kitchen: "", cellar: Drips, "a lane": ""} {
		if got := s.Falls(place); got != want {
			t.Errorf("at %s there's %q and not %q", place, got, want)
		}
	}
	s.Apply(Event{Kind: Described, Place: yard, Text: "Puddles."})
	if s.Falls(yard) != Rain {
		t.Error("describing a place again took it out of the rain")
	}
	s.Apply(Event{Kind: Weather, Sky: Snow, Ways: []string{"a lane"}})
	if s.Falls("a lane") != Snow {
		t.Error("it doesn't snow on a lane that the GM said was under the sky")
	}
}

func TestNobodyDriesWhereItIsNotKnownWhetherTheyAreSheltered(t *testing.T) {
	s := outside(Rain)
	s.send("ossara", "a lane")
	s.hear(50, "ossara")
	if s.Wet["ossara"].How != Damp {
		t.Error("Ossara dried somewhere it might be raining")
	}
}

func TestFallingInAPoolIsWetterThanRain(t *testing.T) {
	s := outside(Rain)
	s.Apply(Event{Kind: Soaked, Who: []string{"ossara"}})
	s.send("ossara", kitchen)
	s.hear(8, "ossara")
	if s.Wet["ossara"].How != Wetted {
		t.Errorf("Ossara is %q", s.Wet["ossara"].How)
	}
	if wet := s.Drenched([]string{"ossara"}); strings.Join(wet[Wetted], "") != "ossara" || len(wet[Damp]) > 0 {
		t.Errorf("among those with Ossara, %v", wet)
	}
}
