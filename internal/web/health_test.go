package web

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// lastSeen is somebody as this viewer's page was last told to draw them.
func lastSeen(s *Server, as, who string) Person {
	last := Person{}
	for _, l := range through(s, as).catchUp() {
		for _, p := range l.Met {
			if p.ID == s.look.handle(who) {
				last = p
			}
		}
	}
	return last
}

func felled(ids ...string) []game.Event {
	return []game.Event{
		{Kind: game.Session, Who: ids, SeenBy: withGM(ids...)},
		{Kind: game.Arrival, Who: ids, Place: "the inn", SeenBy: withGM(ids...)},
		{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM(ids...)},
		{Kind: game.Hurt, Actor: "ossara", Text: "the fall", Points: &game.Points{Change: -11, Left: 0, Of: 11}, SeenBy: withGM(ids...)},
		{Kind: game.Dying, Actor: "ossara", Saves: &game.Saves{Failed: 3}, SeenBy: withGM(ids...)},
	}
}

func TestSomebodyBroughtBackIsNoLongerDeadOnThePage(t *testing.T) {
	all := []string{"verdakho", "ossara"}
	back := func(place string, seenBy ...string) []game.Event {
		return append(felled(all...),
			game.Event{Kind: game.Arrival, Actor: game.GM, Who: []string{"ossara"}, Place: place, SeenBy: withGM(seenBy...)})
	}
	greeting := game.Event{Kind: game.Speech, Actor: "ossara", Text: "Hello.", SeenBy: withGM(all...)}
	seen := open(t, "the-ember-tithe", append(back("the inn", all...), greeting)...)
	for _, as := range []string{"", "verdakho", "ossara"} {
		if got := lastSeen(seen, as, "ossara"); got.Dead || got.Down {
			t.Errorf("as %q, Ossara was still drawn as dead: %+v", as, got)
		}
	}
	unseen := open(t, "the-ember-tithe", append(back("the cellar", "ossara"), game.Event{Kind: game.Narration, Actor: game.GM, Text: "Wind.", SeenBy: withGM("verdakho")})...)
	if !lastSeen(unseen, "verdakho", "ossara").Dead {
		t.Error("Verdakho was shown that Ossara lives without seeing them")
	}
	met := open(t, "the-ember-tithe", append(back("the inn", "ossara"), greeting)...)
	if lastSeen(met, "verdakho", "ossara").Dead {
		t.Error("Ossara spoke to Verdakho, and was still drawn as dead")
	}
}

func TestThePageCountsAConditionDown(t *testing.T) {
	all := []string{"verdakho", "ossara"}
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		game.Event{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all...)},
		game.Event{Kind: game.Afflict, Actor: "ossara", Condition: &game.Condition{Name: "pale", Notes: "You feel the draught.", Turns: 3}, SeenBy: withGM(all...)},
		game.Event{Kind: game.Tick, Actor: "ossara", SeenBy: withGM()},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM(all...)})
	want := map[string]Condition{"ossara": {Name: "pale", Notes: "You feel the draught.", Lasts: "for 2 turns"}, "verdakho": {Name: "pale"}, "": {Name: "pale"}}
	for as, c := range want {
		if got := lastSeen(s, as, "ossara").Conditions; len(got) != 1 || got[0] != c {
			t.Errorf("as %q the page had %+v, want %+v", as, got, c)
		}
	}
}

func TestWhatOnlyTheGMKnowsOfSomebodyIsASecret(t *testing.T) {
	all := []string{"verdakho", "ossara"}
	const cook = "cast/currodze"
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		game.Event{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all...)},
		game.Event{Kind: game.Afflict, Actor: "ossara", Condition: &game.Condition{Name: "followed", Notes: "Something walks behind you.", Until: "dawn"}, SeenBy: withGM()},
		game.Event{Kind: game.Afflict, Actor: cook, Condition: &game.Condition{Name: "cursed", Notes: "It wakes at night.", Until: "dawn"}, SeenBy: withGM(cook)},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM(all...)})
	sent := func(as Viewer) string {
		raw, err := json.Marshal((&page{view: newView(as, s.Campaign, s.look), all: s.Events}).catchUp())
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	for _, as := range []string{"", "verdakho", "ossara"} {
		if got := sent(Viewer{As: as}); strings.Contains(got, "followed") || strings.Contains(got, "cursed") {
			t.Errorf("as %q the page had %s", as, got)
		}
	}
	if !strings.Contains(sent(Viewer{Private: true}), "followed") {
		t.Error("it isn't among the secrets")
	}
}

func TestWhoeverPlayedTheDeadCanStillWatch(t *testing.T) {
	s := open(t, "the-ember-tithe", felled("verdakho", "ossara")...)
	if id, ok := s.whose(s.look.handle("ossara")); !ok || id != "ossara" {
		t.Errorf("%q, %v", id, ok)
	}
	if _, ok := s.whose("nobody"); ok {
		t.Error("nobody is somebody")
	}
}
