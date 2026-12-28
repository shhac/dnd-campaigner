package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func does(who, text string, seen ...string) game.Event {
	return game.Event{Kind: game.Action, Actor: who, Text: text, SeenBy: withGM(append(seen, who))}
}

// walks is somebody going somewhere by themselves, in front of these people.
func walks(who, place string, seen ...string) game.Event {
	return game.Event{Kind: game.Move, Actor: who, Who: []string{who}, Place: place, Text: who + " goes.", SeenBy: withGM(append(seen, who))}
}

func TestPeopleWhoHaveBeenApartAreToldThatTheyHave(t *testing.T) {
	rest := []string{"drakkenne", "lasinne", "verdakho"}
	hears := game.Event{Kind: game.Narration, Actor: game.GM, Text: "They talk.", SeenBy: withGM(four)}
	went := []game.Event{
		hears,
		walks("ossara", "the mill", rest...),
		does("drakkenne", "Drakkenne lays out the map.", "lasinne", "verdakho"),
		does("ossara", "Ossara finds a ledger."),
		walks("ossara", game.OpeningPlace, rest...),
	}
	for why, c := range map[string]struct {
		more           []game.Event
		drakkenne, she bool // whether each is told
	}{
		"she's just back":             {nil, true, true},
		"once each has done more":     {[]game.Event{does("drakkenne", "Nods.", four...), does("ossara", "Nods.", four...)}, false, false},
		"the story is long ago":       {[]game.Event{{Kind: game.Prologue, Actor: game.GM, Who: four, Place: game.OpeningPlace, SeenBy: withGM(four)}}, false, false},
		"she's off again":             {[]game.Event{walks("ossara", "the mill", rest...)}, false, false},
		"off and back, saying little": {[]game.Event{walks("ossara", "the mill", rest...), walks("ossara", game.OpeningPlace, rest...)}, true, true},
	} {
		table := opened(t, append(went[:len(went):len(went)], c.more...)...)
		stayed, back := table.recollect("drakkenne"), table.recollect("ossara")
		if strings.Contains(stayed, "You and Ossara have been apart") != c.drakkenne || strings.Contains(stayed, "lays out the map") != c.drakkenne || strings.Contains(stayed, "ledger") {
			t.Errorf("%s: who stayed is told %q", why, stayed)
		}
		if strings.Contains(back, "You and Drakkenne and Lasinne and Verdakho have been apart") != c.she || strings.Contains(back, "finds a ledger") != c.she || strings.Contains(back, "map") {
			t.Errorf("%s: who went is told %q", why, back)
		}
		if again := table.recollect("drakkenne"); strings.Contains(again, "apart") {
			t.Errorf("%s: told a second time: %q", why, again)
		}
	}
}

// Being told that they've been apart would give away somebody who was careful that
// nobody should know, and so would not being told of what the other overheard.
func TestNobodyLearnsFromItWhoSlippedOffOrCreptBack(t *testing.T) {
	chart := does("drakkenne", "Drakkenne lays out the map.", "lasinne", "verdakho")
	told := func(events ...game.Event) string { return opened(t, events...).recollect("drakkenne") }
	if got := told(walks("ossara", "the mill"), chart, walks("ossara", game.OpeningPlace)); strings.Contains(got, "apart") {
		t.Errorf("she slipped off and back unseen, and Drakkenne is told %q", got)
	}
	rest := []string{"drakkenne", "lasinne", "verdakho"}
	if got := told(walks("ossara", "the mill", rest...), chart, walks("ossara", game.OpeningPlace)); strings.Contains(got, "apart") {
		t.Errorf("she has crept back unseen, and Drakkenne is told %q", got)
	}
	openly := told(walks("ossara", "the mill", rest...), chart, walks("ossara", game.OpeningPlace, rest...))
	overheard := chart
	overheard.SeenBy = append(overheard.SeenBy, "ossara")
	if got := told(walks("ossara", "the mill", rest...), walks("ossara", game.OpeningPlace), overheard, does("ossara", "Ossara steps out.", rest...)); got != openly || got == "" {
		t.Errorf("she overheard it from hiding, and Drakkenne is told %q, and otherwise %q", got, openly)
	}
}
