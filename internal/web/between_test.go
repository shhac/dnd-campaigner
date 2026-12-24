package web

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// What's between people is kept beside each, for whoever knows of it, by the
// names they know and up to the line they've read.
func TestWhatChoicesChangedIsForWhoeverMadeThem(t *testing.T) {
	both := []string{"verdakho", "ossara"}
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: both, SeenBy: withGM(both...)},
		game.Event{Kind: game.Arrival, Who: both, Place: "the road", SeenBy: withGM(both...)},
		game.Event{Kind: game.Speech, Actor: "ossara", Text: "Run!", SeenBy: withGM(both...)},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "They ran.", SeenBy: withGM(both...)},
		game.Event{Kind: game.Changed, Changes: []game.Change{{Choice: 3, Did: "You shouted.", Later: 4, After: "They ran."}}, SeenBy: []string{"ossara"}},
		game.Event{Kind: game.Changed, Changes: []game.Change{{Choice: 1, Did: "Ossara shouted.", Later: 4, After: "They ran."}}, SeenBy: withGM()},
		game.Event{Kind: game.Session, Closed: true, SeenBy: withGM(both...)},
	)
	for as, want := range map[string]string{"ossara": "You shouted.", "verdakho": "", "": "Ossara shouted."} {
		v := newView(Viewer{As: as}, s.Campaign, s.look)
		for _, e := range s.Events() {
			v.take(e)
		}
		got, title := "", ""
		for _, l := range v.lines {
			for _, c := range l.Changes {
				got, title = got+marked(c.Did), l.FromName
				if c.N == 0 || c.Later == 0 || v.lines[c.Later-1].raw != "They ran." {
					t.Errorf("%q can't go back to where it happened: %+v", as, c)
				}
			}
		}
		if strings.NewReplacer("[", "", "]", "").Replace(got) != want {
			t.Errorf("%q is shown %q", as, got)
		}
		if as == "" && title != "What they changed" || as == "ossara" && title != "What you changed" {
			t.Errorf("%q has it under %q", as, title)
		}
	}
}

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
