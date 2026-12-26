package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// parted is a game in which Ossara and Verdakho have gone to the yard, and
// nobody has anything to say to anybody. It returns the order of turns and what
// the GM was told by each hand-over.
func parted(t *testing.T, gm func(turn int, use call)) (order []string) {
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		switch {
		case closing(heard):
		case who == game.GM:
			order = append(order, who)
			if turn == 1 {
				use("move", m{"who": []string{"Ossara", "Verdakho"}, "place": "the yard"})
			}
			if turn > 4 {
				use("end_beat", m{"summary": "Done.", "took": 1})
			}
			gm(turn, use)
		default:
			order = append(order, who)
			use("act", m{"text": "Nods."})
		}
		return nil
	})
	play(t, ember(t, openLog(t), 1, fake))
	return order
}

func TestEverybodyInOnePlaceGoesBeforeTheGameCutsAway(t *testing.T) {
	order := parted(t, func(_ int, use call) {
		use("hand_over", handTo("Drakkenne", "Ossara", "Lasinne", "Verdakho"))
	})
	want := []string{
		game.GM, "Drakkenne", "Lasinne", // two turns aren't enough to leave them after
		game.GM, "Drakkenne", "Lasinne", // nor are four
		game.GM, "Drakkenne", "Lasinne", "Ossara", "Verdakho", // six are
	}
	if len(order) < len(want) || !slices.Equal(order[:len(want)], want) {
		t.Errorf("%v", order)
	}
}

func TestTheGMIsAskedOnceNotToCutAwayTooSoon(t *testing.T) {
	var answers []string
	order := parted(t, func(turn int, use call) {
		switch turn {
		case 1:
			use("hand_over", handTo("Drakkenne"))
		case 2:
			answers = append(answers, use("hand_over", handTo("Ossara")), use("hand_over", handTo("Ossara")))
		default:
			use("hand_over", handTo("Ossara"))
		}
	})
	if len(answers) != 2 || !strings.Contains(answers[0], "too soon to cut away") || !strings.Contains(answers[0], "Drakkenne, Lasinne.") || strings.Contains(answers[1], "too soon") {
		t.Errorf("the GM was told %q", answers)
	}
	if want := []string{game.GM, "Drakkenne", game.GM, "Ossara"}; !slices.Equal(order[:4], want) {
		t.Errorf("%v", order)
	}
}

func TestHearingFromSomebodyWithinEarshotIsntCuttingAway(t *testing.T) {
	for _, near := range []bool{true, false} {
		sight := game.Event{Kind: game.Described, Actor: game.GM, Place: game.OpeningPlace, Text: "A square.", SeenBy: withGM(four)}
		if near {
			sight.Earshot = []string{"the gallery"}
		}
		who := game.CastID("the watchman")
		table := opened(t, sight, game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{who}, Name: "Voss", Voice: "the watchman", Place: "the gallery", SeenBy: []string{game.GM, who}})
		table.view = view{place: game.OpeningPlace, turns: 1}
		if table.withinHearing(who) != near {
			t.Errorf("with a shout heard there: %v, within hearing: %v", near, !near)
		}
	}
}

func TestTheGMIsToldWhenASceneIsRunningOut(t *testing.T) {
	table := opened(t)
	for rounds, want := range map[int]string{0: "about 6 turns", 1: "", maxRounds - fewLeft - 1: "", maxRounds - 2: "about 2 more turns", maxRounds - 1: "about one more turn"} {
		table.rounds = rounds
		if told := table.gmBriefing(false); strings.Contains(told, "room for") != (want != "") || !strings.Contains(told, want) {
			t.Errorf("after %d rounds, told %q", rounds, told)
		}
	}
}

func TestSomebodyAloneIsLeftSooner(t *testing.T) {
	table := ember(t, openLog(t), 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	if _, err := table.Log.Record(game.Event{Kind: game.Arrival, Who: []string{"ossara"}, Place: "the yard", SeenBy: []string{game.GM}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		place string
		turns int
		want  bool
	}{
		{"the yard", 1, true}, {"the yard", minAlone, false},
		{game.OpeningPlace, minAlone, true}, {game.OpeningPlace, minStay, false},
		{"nowhere anybody is", 0, false},
	} {
		if table.view = (view{c.place, c.turns}); table.lingers(table.seated) != c.want {
			t.Errorf("after %d turns at %q, lingering is %v", c.turns, c.place, !c.want)
		}
	}
}

func TestAPersonWhoHasListenedLongEnoughGoesFirst(t *testing.T) {
	for silent, want := range map[int]string{maxSilent - 1: "a", maxSilent: "b"} {
		table := New(Config{Lots: func(int) int { return 20 }})
		table.silent["a"], table.silent["b"] = 9, silent
		table.played.seated["b"] = true
		ids := []string{"a", "b"}
		if table.drawLots(ids); ids[0] != want {
			t.Errorf("after %d turns, %s goes first", silent, ids[0])
		}
	}
}

func TestLotsDecideWhoGoesFirst(t *testing.T) {
	rolls := []int{3, 17, 3, 20}
	table := &Table{Config: Config{Lots: func(int) int { r := rolls[0]; rolls = rolls[1:]; return r }}}
	ids := []string{"a", "b", "c", "d"}
	table.drawLots(ids)
	if !slices.Equal(ids, []string{"d", "b", "a", "c"}) {
		t.Errorf("%v", ids)
	}
}

// A scene stays open while something in it is unfinished, so nobody is hurried twice.
func TestNobodyIsHurriedTwiceInAScene(t *testing.T) {
	table := opened(t)
	table.rounds = maxRounds - 1
	first, again, other := table.winding("ossara"), table.winding("ossara"), table.winding("lasinne")
	table.sceneOver()
	early := table.winding("ossara")
	table.rounds = maxRounds - 1
	if next := table.winding("ossara"); first == "" || again != "" || other == "" || early != "" || next == "" {
		t.Errorf("told %q, %q, %q, %q and %q", first, again, other, early, next)
	}
}

func TestWhatAModelWritesForAMachineIsTakenOut(t *testing.T) {
	for wrote, want := range map[string]string{
		"I ran. <break> I want to go.": "I ran. I want to go.",
		`She calls: \"Come up.\"`:      `She calls: "Come up."`,
		"Two < three, and <Name> too.": "Two < three, and <Name> too.",
	} {
		table := opened(t)
		if _, err := table.write(game.Event{Kind: game.Speech, Actor: "ossara", Text: wrote, SeenBy: withGM(four)}); err != nil {
			t.Fatal(err)
		}
		if got := table.Log.Events()[len(table.Log.Events())-1].Text; got != want {
			t.Errorf("%q became %q", wrote, got)
		}
	}
}
