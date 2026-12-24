package web

import (
	"slices"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// What's between people is kept beside each, for whoever knows of it, by the
// names they know and up to the line they've read.
func TestAPromiseIsKeptBesideThoseItIsBetween(t *testing.T) {
	pair, all, road := []string{"verdakho", "ossara"}, []string{"verdakho", "ossara", "lasinne"}, "the road"
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		game.Event{Kind: game.Arrival, Who: all, Place: road, SeenBy: withGM(all...)},
		game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{"cast/pell"}, Name: "Pell", Voice: "the lamplighter", Place: road, SeenBy: withGM()},
		game.Event{Kind: game.Speech, Actor: "lasinne", Text: "Ho there.", SeenBy: withGM(all...)},
		game.Event{Kind: game.Speech, Actor: "cast/pell", Voice: "the lamplighter", Text: "I'll wait up.", SeenBy: withGM(append(pair, "cast/pell")...)},
		game.Event{Kind: game.Promised, Actor: game.GM, Who: []string{"cast/pell"}, To: []string{"ossara"}, Text: "I'll wait up.", Settle: 5, SeenBy: withGM(append(pair, "cast/pell")...)},
		game.Event{Kind: game.Introduced, Actor: game.GM, Who: []string{"cast/pell"}, Text: "the lamplighter", Seems: "Kindly. They held the door.", SeenBy: withGM("ossara")},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Dusk.", SeenBy: withGM(all...)},
		game.Event{Kind: game.Promised, Actor: game.GM, Who: []string{"cast/pell"}, To: []string{"ossara"}, Text: "I'll wait up.", Settle: 6, Outcome: game.PromiseBroken, SeenBy: withGM("ossara")},
		game.Event{Kind: game.Journal, Actor: "ossara", Text: "Hm.", Wondering: []game.Question{{About: "cast/pell", What: "Why wait?"}}, SeenBy: []string{"ossara"}},
		game.Event{Kind: game.Session, Closed: true, SeenBy: withGM(all...)},
	)
	for _, c := range []struct {
		eyes       Viewer
		how, seems string
		promised   bool
		wonders    int
	}{
		{Viewer{As: "ossara"}, game.PromiseBroken, "Kindly. They held the door.", true, 1},
		{Viewer{As: "verdakho"}, "", "", true, 0},
		{Viewer{As: "lasinne"}, "", "", false, 0},
		{Viewer{}, game.PromiseBroken, "Kindly. They held the door.", true, 0},
		{Viewer{Private: true}, game.PromiseBroken, "Kindly. They held the door.", true, 1},
	} {
		v := newView(c.eyes, s.Campaign, s.look)
		for _, e := range s.Events() {
			v.take(e)
		}
		p, met := v.sent["cast/pell"]
		if met != c.promised {
			t.Errorf("%+v has met them: %v", c.eyes, met)
		}
		if !c.promised {
			continue
		}
		if p.Seems != c.seems || len(p.Wondering) != c.wonders || len(p.Promises) != 1 {
			t.Errorf("%+v has %+v", c.eyes, p)
			continue
		}
		got := p.Promises[0]
		if got.How != c.how || got.From != "the lamplighter" || !slices.Equal(got.To, []string{"Ossara"}) || v.lines[got.N-1].raw != "I'll wait up." {
			t.Errorf("%+v knows of %+v", c.eyes, got)
		}
		if by := v.sent["cast/pell"].Wondering; c.wonders > 0 && (by[0].By == "") == v.Everyone() {
			t.Errorf("%+v is told %+v", c.eyes, by)
		}
	}
}
