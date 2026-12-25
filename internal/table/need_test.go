package table

import (
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestARollSaysWhatWasNeededUnlessThatGivesSomethingAway(t *testing.T) {
	log := openLog(t)
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		if who != game.GM || closing(heard) {
			return nil
		}
		if turn > 1 {
			use("end_beat", m{"summary": "Done.", "took": 1})
			return nil
		}
		for _, c := range []m{
			{"skill": "athletics", "dc": 13},
			{"skill": " Perception", "dc": 14},
			{"skill": "history", "dc": 15, "untold": true},
		} {
			c["who"], c["why"], c["works"], c["fails"] = "Drakkenne", "Something.", "She clears it.", "She hangs from the ledge."
			use("check", c)
		}
		use("roll", m{"dice": "2d6", "for": "a falling beam", "seen_by": []string{"Drakkenne"}})
		return nil
	})
	play(t, ember(t, log, 1, fake))
	var got []game.Event
	for _, e := range log.Events() {
		if e.Kind == game.Roll {
			got = append(got, e)
		}
	}
	want := []struct {
		need   int
		untold bool
		shown  bool // what came of it
	}{{13, false, true}, {0, true, false}, {0, true, false}, {0, false, false}}
	if len(got) != len(want) {
		t.Fatalf("%d rolls", len(got))
	}
	for i, e := range got {
		if e.Need != want[i].need || e.Untold != want[i].untold {
			t.Errorf("%q needed %d, untold %v", e.Text, e.Need, e.Untold)
		}
		came := map[bool]string{true: "She clears it.", false: "She hangs from the ledge."}[e.Roll.Total >= 13]
		if !want[i].shown {
			came = ""
		}
		if e.Outcome != came {
			t.Errorf("%q showed %q, not %q", e.Text, e.Outcome, came)
		}
	}
}
