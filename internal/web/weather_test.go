package web

import (
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// A viewer is sent the weather where their character is, and hears it through a
// roof only if they've been out in it.
func TestWeatherIsShownOnlyToWhoeverIsInIt(t *testing.T) {
	all := []string{"verdakho", "ossara", "lasinne"}
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		game.Event{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all...)},
		game.Event{Kind: game.Described, Place: "the inn", Text: "Warm.", Over: game.Roof, SeenBy: withGM(all...)},
		game.Event{Kind: game.Described, Place: "the road", Text: "Mud.", Over: game.OpenSky, SeenBy: withGM()},
		game.Event{Kind: game.Move, Who: []string{"ossara"}, Place: "the road", SeenBy: withGM(all...)},
		game.Event{Kind: game.Weather, Sky: game.Rain, SeenBy: withGM("ossara")},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "One.", SeenBy: withGM(all...)},
		game.Event{Kind: game.Move, Who: []string{"ossara"}, Place: "the inn", SeenBy: withGM(all...)},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Two.", SeenBy: withGM(all...)},
	)
	type sees struct{ falls, outside, wet string }
	for as, want := range map[string]map[string]sees{
		"ossara":   {"One.": {falls: game.Rain, wet: game.Damp}, "Two.": {outside: game.Rain, wet: game.Damp}},
		"verdakho": {"One.": {}, "Two.": {wet: game.Damp}},
	} {
		v := newView(Viewer{As: as}, s.Campaign, s.look)
		for _, e := range s.Events() {
			v.take(e)
		}
		var stage Stage
		for _, l := range v.lines {
			if l.Stage != nil {
				stage = *l.Stage
			}
			got := sees{stage.Falls, stage.Outside, stage.Wet[s.look.handle("ossara")]}
			if want, ok := want[l.raw]; ok && got != want {
				t.Errorf("at %q, %s is shown %+v and not %+v", l.raw, as, got, want)
			}
		}
	}
}
