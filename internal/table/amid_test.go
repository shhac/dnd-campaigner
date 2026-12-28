package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func saying(t *testing.T, table *Table, who, text string, loud bool) game.Event {
	t.Helper()
	if _, err := table.say(&turn{who: who}, who, sayArgs{Text: text, Mood: "worried", Loud: loud}); err != nil {
		t.Fatal(err)
	}
	all := table.Log.Events()
	i := slices.IndexFunc(all, func(e game.Event) bool { return e.Kind == game.Speech })
	return all[i]
}

// What somebody does as they talk is seen by whoever can see them, and reaches nobody
// else in what they're told, what's counted from it, or whose turn is next.
func TestAGestureInTheMiddleOfALineIsOnlySeen(t *testing.T) {
	blind := game.Event{Kind: game.Afflict, Actor: "lasinne", Condition: &game.Condition{Name: game.Blinded}, SeenBy: withGM(four)}
	table := opened(t, blind)
	table.rounds = 1
	e := saying(t, table, "ossara", "It was here. *She points at Drakkenne.* Before the rain.", false)
	if !slices.Equal(e.Unseen, []string{"lasinne"}) {
		t.Fatalf("those who can't see it: %v", e.Unseen)
	}
	if told := table.tell("verdakho", e); !strings.Contains(told, "points at") {
		t.Errorf("Verdakho was told %q", told)
	}
	if told := table.tell("lasinne", e); strings.Contains(told, "point") || strings.Contains(told, "worried") || !strings.Contains(told, "It was here. … Before the rain.") {
		t.Errorf("Lasinne was told %q", told)
	}
	for _, c := range []struct {
		group []string
		sees  bool
	}{{[]string{"ossara", "verdakho"}, true}, {[]string{"lasinne", "ossara"}, false}} {
		if lines := table.seenBy([]game.Event{e}, c.group); len(lines) != 1 || strings.Contains(lines[0].Text, "points at") != c.sees {
			t.Errorf("what's counted for %v is %+v", c.group, lines)
		}
	}
	if next := table.addressed([]game.Event{e}); len(next) != 0 {
		t.Errorf("pointing at somebody gave the next turn to %v", next)
	}
	if next := table.addressed([]game.Event{saying(t, opened(t), "ossara", "It was here, Drakkenne. *She points.*", false)}); !slices.Equal(next, []string{"drakkenne"}) {
		t.Errorf("speaking to somebody gave the next turn to %v", next)
	}
}

// A shout carries into the next place, and the face of whoever shouts doesn't.
func TestAVoiceFromTheNextPlaceHasNoFace(t *testing.T) {
	next := sight(game.OpeningPlace, "A square.", "the yard")
	next.Earshot = []string{"the yard"}
	table := opened(t, next, placedAt("verdakho", "the yard"))
	table.rounds = 1
	e := saying(t, table, "ossara", "Come out! *She waves.*", true)
	if !slices.Contains(e.SeenBy, "verdakho") {
		t.Fatal("it doesn't carry")
	}
	if told := table.tell("verdakho", e); strings.Contains(told, "worried") || strings.Contains(told, "waves") || !strings.Contains(told, "Come out!") {
		t.Errorf("Verdakho was told %q", told)
	}
}

func TestSomebodyWhoKeepsFidgetingIsToldToStop(t *testing.T) {
	table := opened(t)
	table.rounds = 1
	says := func(text string) string {
		t.Helper()
		answer, err := table.say(&turn{who: "ossara"}, "ossara", sayArgs{Text: text})
		if err != nil {
			t.Fatal(err)
		}
		return answer
	}
	for i, c := range []struct {
		text string
		told bool
	}{{"No. *She shuts the door.* Not today.", false}, {"Well. *She opens it again.* Perhaps.", true}, {"Come in, then.", false}, {"Sit. *She pulls out a chair.* There.", false}} {
		if got := says(c.text); strings.Contains(got, "words alone") != c.told {
			t.Errorf("after line %d she's told %q", i+1, got)
		}
	}
}
