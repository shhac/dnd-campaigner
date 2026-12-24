package web

import (
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// Somewhere can burn down once a character has gone, and being reminded of it
// mustn't tell them.
func TestLookingBackShowsAPlaceAsTheyLeftIt(t *testing.T) {
	both, there, gone := []string{"verdakho", "ossara"}, "the road", withGM("ossara")
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: both, SeenBy: withGM(both...)},
		game.Event{Kind: game.Arrival, Who: both, Place: there, SeenBy: withGM(both...)},
		game.Event{Kind: game.Setting, Actor: game.GM, Place: there, Look: "trade-road", Light: game.Day, SeenBy: withGM(both...)},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Ash.", SeenBy: withGM(both...)},
		game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"verdakho"}, Place: "the inn", SeenBy: withGM("verdakho")},
		game.Event{Kind: game.Setting, Actor: game.GM, Place: there, Look: "trade-road", Light: game.Night, SeenBy: gone},
		game.Event{Kind: game.Described, Actor: game.GM, Place: there, Text: "It's on fire.", SeenBy: gone},
		game.Event{Kind: game.Recap, Text: "You walked.", Place: there, Who: []string{"ossara"}, SeenBy: []string{"verdakho"}},
		game.Event{Kind: game.Recap, Text: "Now you're here.", SeenBy: []string{"verdakho"}},
		game.Event{Kind: game.Speech, Actor: "verdakho", Text: "Hello?", SeenBy: withGM("verdakho")},
	)
	v := newView(Viewer{As: "verdakho"}, s.Campaign, s.look)
	stages := map[string]Stage{}
	for _, e := range s.Events() {
		v.take(e)
		stages[e.Text] = v.stage
	}
	then, back, after := stages["Ash."], stages["You walked."], stages["Hello?"]
	if back.Place != there || back.Picture != then.Picture || back.Night || back.Here != "" {
		t.Errorf("they left %+v and were shown %+v", then, back)
	}
	if len(back.People) != 1 || back.People[0] != "ossara" {
		t.Errorf("with %v in it", back.People)
	}
	if stages["Now you're here."].Place != "the inn" || after.Place != "the inn" || len(after.People) != 1 || after.People[0] != "verdakho" {
		t.Errorf("and now they're at %+v", after)
	}
	if n := len(v.lines); v.lines[n-3].FromName != "Previously" {
		t.Errorf("%+v", v.lines[n-3])
	}
}
