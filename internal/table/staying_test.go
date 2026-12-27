package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestPlayGoesWhereItsToldToAndStays(t *testing.T) {
	table := apart(t, 1)
	if told := table.goThere(); told != "" || table.view.place != game.OpeningPlace {
		t.Fatalf("with nobody chosen, play went to %q and the GM was told %q", table.view.place, told)
	}
	if err := table.StayWith("ossara"); err != nil {
		t.Fatal(err)
	}
	if got := table.Staying(); !slices.Equal(got, []string{"ossara", "verdakho"}) {
		t.Errorf("play stays with %v", got)
	}
	if told := table.goThere(); table.view.place != "the mill" || !strings.Contains(told, "gone over to") || !strings.Contains(told, "Ossara, Verdakho") {
		t.Errorf("play went to %q, and the GM was told %q", table.view.place, told)
	}
	table.view.turns = 5 * minStay
	if told := table.goThere(); !strings.Contains(told, "chosen to stay") {
		t.Errorf("once there, the GM was told %q", told)
	}
	gm := &turn{who: game.GM}
	for range 2 {
		if err := table.tooSoon(gm, "drakkenne"); err == nil || !strings.Contains(err.Error(), "chosen to stay") {
			t.Errorf("cutting away: %v", err)
		}
	}
	if err := table.tooSoon(gm, "drakkenne", "ossara"); err != nil {
		t.Errorf("handing over to somebody there as well: %v", err)
	}
	if got := table.quietest(); !slices.Equal(got, []string{"ossara"}) && !slices.Equal(got, []string{"verdakho"}) {
		t.Errorf("left to itself, play goes to %v", got)
	}
	if err := table.StayWith(""); err != nil || table.stays() {
		t.Errorf("let go, it stays: %v (%v)", table.stays(), err)
	}
}

func TestWhatIsUpInTheAirIsSettledBeforePlayGoes(t *testing.T) {
	jump := game.Event{Kind: game.Attempt, Actor: "drakkenne", Text: "Drakkenne jumps.", SeenBy: withGM([]string{"drakkenne", "lasinne"})}
	table := apart(t, 1, jump)
	if err := table.StayWith("ossara"); err != nil {
		t.Fatal(err)
	}
	if table.goThere(); table.view.place != game.OpeningPlace {
		t.Errorf("play went to %q with her in mid-air", table.view.place)
	}
}

func TestPlayStaysWithPeopleAndNotAPlace(t *testing.T) {
	for why, c := range map[string]struct {
		moves []game.Event
		walks string
		at    string
	}{
		"they both go on":                    {[]game.Event{placedAt("ossara", "the loft"), placedAt("verdakho", "the loft")}, "verdakho", "the loft"},
		"one goes, and one is left":          {[]game.Event{placedAt("ossara", "the loft")}, "ossara", "the mill"},
		"one goes back to the rest":          {[]game.Event{placedAt("ossara", game.OpeningPlace)}, "ossara", "the mill"},
		"everybody is together, so it's off": {[]game.Event{placedAt("ossara", game.OpeningPlace), placedAt("verdakho", game.OpeningPlace)}, "verdakho", game.OpeningPlace},
	} {
		table := apart(t, 1)
		if err := table.StayWith("verdakho"); err != nil {
			t.Fatal(err)
		}
		table.goThere()
		happen(t, table, c.moves...)
		table.goWith(c.walks)
		if table.goThere(); table.view.place != c.at {
			t.Errorf("%s: play is at %q", why, table.view.place)
		}
		if together := c.at == game.OpeningPlace; together != (len(table.Staying()) == 0) {
			t.Errorf("%s: it stays with %v", why, table.Staying())
		}
	}
}

// Somebody watching can't keep a person who's playing out of the game.
func TestAPersonElsewhereIsStillNotKeptWaiting(t *testing.T) {
	table := apart(t, 1)
	if err := table.StayWith("ossara"); err != nil {
		t.Fatal(err)
	}
	table.goThere()
	happen(t, table, talk("ossara", maxAlone, "verdakho")...)
	if !table.lingers(table.seated) {
		t.Error("play leaves on its own")
	}
	seating("lasinne")(table)
	if table.lingers(table.seated) || table.tooSoon(&turn{who: game.GM, warned: []string{"cutting away"}}, "lasinne") != nil {
		t.Error("a person is kept waiting")
	}
}

func TestASceneEndingLetsPlayGo(t *testing.T) {
	table := apart(t, 1)
	if err := table.StayWith("ossara"); err != nil {
		t.Fatal(err)
	}
	if table.sceneOver(); len(table.Staying()) > 0 {
		t.Errorf("it still stays with %v", table.Staying())
	}
}

// Whoever is chosen in the middle of a round goes next, even if the GM never said they
// would, and those who were to go wait.
func TestARoundStopsForWhereverPlayIsCalled(t *testing.T) {
	var table *Table
	var order, told []string
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		switch {
		case closing(heard):
		case who == game.GM && turn == 1:
			use("move", m{"who": []string{"Ossara", "Verdakho"}, "place": "the yard"})
			use("hand_over", handTo("Drakkenne", "Lasinne"))
		case who == game.GM && len(order) > 6:
			use("end_beat", m{"summary": "Done.", "took": 1})
		case who == game.GM:
			told = append(told, heard)
			if answer := use("hand_over", handTo("Lasinne")); !strings.Contains(answer, "chosen to stay") {
				t.Errorf("leaving again, the GM was told %q", answer)
			}
			use("hand_over", handTo("Ossara"))
		default:
			order = append(order, who)
			if len(order) == 1 {
				if err := table.StayWith("ossara"); err != nil {
					t.Error(err)
				}
			}
			use("act", m{"text": "Nods."})
		}
		return nil
	})
	table = ember(t, openLog(t), 1, fake)
	play(t, table)
	if len(order) < 6 || order[0] != "Drakkenne" || slices.Contains(order[1:6], "Drakkenne") || slices.Contains(order[1:6], "Lasinne") {
		t.Errorf("turns went %v", order)
	}
	if len(told) == 0 || !strings.Contains(told[0], "gone over to") {
		t.Errorf("the GM was told %q", told)
	}
}
