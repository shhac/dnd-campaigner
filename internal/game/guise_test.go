package game

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestWhoeverDoesntKnowTakesSomebodyForSomebodyElse(t *testing.T) {
	s := Begin()
	mask := Guise{As: "the flower seller", Names: []string{"Ossara", "Ossara Venn"}}
	on := Event{Kind: Dress, Who: []string{"ossara"}, Guise: &mask, SeenBy: []string{GM, "ossara", "lasinne"}}
	takes := func(what string, want map[string]string) {
		t.Helper()
		for by, id := range want {
			if got := s.Beheld(by, "ossara"); got != id {
				t.Errorf("%s: %s takes her for %q, not %q", what, by, got, id)
			}
		}
	}
	s.Apply(on)
	takes("in disguise", map[string]string{GM: "ossara", "ossara": "ossara", "lasinne": "ossara", "verdakho": mask.ID()})
	if s.Behind(mask.ID()) != "ossara" {
		t.Error("nobody is behind it")
	}
	s.Apply(Event{Kind: Dress, Who: []string{"ossara"}, Guise: &Guise{As: "a nun", Names: mask.Names}, SeenBy: []string{GM, "ossara", "verdakho"}})
	takes("in another", map[string]string{"lasinne": "guise/a nun", "verdakho": "guise/a nun"})
	s.Apply(Event{Kind: Recognised, Owner: "ossara", Who: []string{"verdakho"}, SeenBy: []string{GM, "verdakho"}})
	takes("recognised", map[string]string{"lasinne": "guise/a nun", "verdakho": "ossara"})
	s.Apply(Event{Kind: Dress, Who: []string{"ossara"}, Guise: &mask, SeenBy: []string{GM, "ossara"}})
	takes("in the first again", map[string]string{"lasinne": "ossara", "verdakho": mask.ID()})
	s.Apply(Event{Kind: Speech, Actor: "ossara", Name: "Ossara", SeenBy: []string{GM, "ossara", "verdakho"}})
	takes("having said so", map[string]string{"verdakho": "ossara", "drakkenne": mask.ID()})
	s.Apply(Event{Kind: Dress, Who: []string{"ossara"}, SeenBy: []string{GM, "ossara"}})
	takes("as herself", map[string]string{"drakkenne": "ossara"})
}

// Everything an event can hold is filled in, so that a field added later is tried too.
func TestNothingInAnEventGivesAwayWhoSomebodyIs(t *testing.T) {
	guises := map[string]Guise{"ossara": {As: "the flower seller", Names: []string{"Ossara", "Ossara Venn"}, Knows: []string{"ossara", "lasinne"}}}
	e := Event{Seq: 4, Kind: Action, Actor: "ossara", Text: "Ossara Venn nods. Ossara's hand shakes, and Ossaran wine spills on Ossara.", Who: []string{"ossara", "drakkenne"}, SeenBy: []string{GM, "ossara", "lasinne", "drakkenne"}, Owner: "ossara",
		Here: "Ossara came for the lamp.", Outcome: "It misses Ossara.", Helped: "3 less, thanks to Ossara", Exchange: &Exchange{From: "ossara", To: "drakkenne", Thing: Thing{Name: "a lamp"}}, Guises: guises}
	for _, knows := range []string{GM, "ossara", "lasinne", ""} {
		if got := e.For(knows); got.Actor != "ossara" || got.Text != e.Text {
			t.Errorf("%q knows, and was told %+v", knows, got)
		}
	}
	got := e.For("drakkenne")
	if raw, _ := json.Marshal(got); strings.Contains(strings.ReplaceAll(strings.ToLower(string(raw)), "ossaran", ""), "ossara") {
		t.Errorf("it's in there: %s", raw)
	}
	if want := "The flower seller nods. The flower seller's hand shakes, and Ossaran wine spills on the flower seller."; got.Text != want {
		t.Errorf("it reads %q", got.Text)
	}
	if got.Voice != "the flower seller" || got.Seq != 4 || got.Exchange.Name != "a lamp" || !slices.Equal(got.Who, []string{"guise/the flower seller", "drakkenne"}) {
		t.Errorf("the rest of it: %+v", got)
	}
	for _, own := range []Event{
		{Kind: Speech, Actor: "lasinne", Text: "Ossara, run!", Guises: guises},
		{Kind: Action, Actor: "drakkenne", Text: "Drakkenne looks about for Ossara.", Guises: guises},
	} {
		if got := own.For("drakkenne"); got.Text != own.Text {
			t.Errorf("%q was changed to %q", own.Text, got.Text)
		}
	}
}
