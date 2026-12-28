package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestNobodyHasATurnSomewhereThatIsntDescribed(t *testing.T) {
	var answers []string
	told := map[string]string{}
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		switch {
		case closing(heard):
			return nil
		case who != game.GM:
			told[who] = heard
			use("pass", m{})
			return nil
		case turn == 2:
			for range 2 { // it's too soon to cut away, so it takes asking twice
				use("hand_over", handTo("Ossara"))
			}
			return nil
		case turn > 2:
			use("end_beat", m{"summary": "Done.", "took": 1})
			return nil
		}
		use("move", m{"who": []string{"Ossara"}, "place": "the loft", "why": "Ossara is up there already."})
		use("aim", m{"what": "Find the thief."})
		both := handTo("Drakkenne", "Ossara")
		answers = append(answers, use("hand_over", both))
		use("describe", m{"place": game.OpeningPlace, "what": "A square with a well."})
		answers = append(answers, use("hand_over", both))
		use("describe", m{"place": "The Loft", "what": "Hay to the rafters."})
		use("describe", m{"place": "the loft", "what": "The third board lifts.", "known_to": []string{"Ossara"}})
		answers = append(answers, use("describe", m{"place": "the lofty", "what": "Nothing."}), use("hand_over", both))
		return nil
	})
	fake.careful = true
	play(t, ember(t, openLog(t), 1, fake))
	for i, want := range []string{`"where the story opens" or "the loft"`, `like at "the loft"`, "Nobody is there", "Over to"} {
		if i >= len(answers) || !strings.Contains(answers[i], want) {
			t.Fatalf("answer %d should say %s: %q", i, want, answers)
		}
	}
	if d := told["Drakkenne"]; !strings.Contains(d, "A square with a well.") || strings.Contains(d, "Hay") {
		t.Errorf("Drakkenne was told %q", d)
	}
	if o := told["Ossara"]; !strings.Contains(o, "You're at the loft. Hay to the rafters. Only you know this about it, unless you've told somebody: The third board lifts. Nobody else is here with you.") || strings.Contains(o, "well") {
		t.Errorf("Ossara was told %q", o)
	}
}

func TestSomebodyBlindIsntToldWhatAPlaceLooksLike(t *testing.T) {
	table := ember(t, openLog(t), 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	for _, e := range []game.Event{
		{Kind: game.Described, Place: game.OpeningPlace, Text: "A square with a well.", SeenBy: []string{game.GM}},
		{Kind: game.Afflict, Actor: "ossara", Condition: &game.Condition{Name: game.Blinded}, SeenBy: []string{game.GM, "ossara"}},
		{Kind: game.Altered, Actor: game.GM, Place: game.OpeningPlace, Text: "The well is dry.", SeenBy: withGM(four)},
		{Kind: game.Described, Place: game.OpeningPlace, Text: "One of the steps is loose.", Who: []string{"ossara"}, SeenBy: []string{game.GM, "ossara"}},
	} {
		if _, err := table.Log.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	if told := table.surroundings("ossara"); strings.Contains(told, "well") || !strings.Contains(told, "loose") {
		t.Errorf("Ossara was told %q", told)
	}
	if told := table.surroundings("lasinne"); !strings.Contains(told, "with a well") || !strings.Contains(told, "well is dry") {
		t.Errorf("Lasinne was told %q", told)
	}
}
