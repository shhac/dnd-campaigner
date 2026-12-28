package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func sight(place, what string, ways ...string) game.Event {
	return game.Event{Kind: game.Described, Actor: game.GM, Place: place, Text: what, Ways: ways, SeenBy: withGM(nil)}
}

func placedAt(who, place string) game.Event {
	return game.Event{Kind: game.Move, Actor: game.GM, Who: []string{who}, Place: place, Text: who, SeenBy: withGM([]string{who})}
}

// lane is a square, a lane beyond it, and a mill beyond that. Drakkenne has been to
// the lane, and Ossara hasn't. Verdakho is at the mill, and everybody else in the
// square.
func lane(t *testing.T, more ...game.Event) *Table {
	t.Helper()
	table := opened(t, append([]game.Event{
		sight(game.OpeningPlace, "A square.", "the lane"), sight("the lane", "Ruts.", game.OpeningPlace, "the mill"), sight("the mill", "A wheel.", "the lane"),
		placedAt("verdakho", "the mill"), placedAt("drakkenne", "the lane"), placedAt("drakkenne", game.OpeningPlace),
	}, more...)...)
	table.rounds = 1
	return table
}

func off(place string) goArgs { return goArgs{Place: place, How: "Off, at a run."} }

func sets(t *Table, who string, a goArgs) string {
	now := &turn{who: who}
	answer, err := t.walk(now, who, a)
	if err != nil {
		return err.Error()
	}
	return answer
}

func TestSomebodyKeepsWalkingByAWayTheyKnow(t *testing.T) {
	table := lane(t)
	told := sets(table, "drakkenne", off("The Mill"))
	if place, _ := table.state().Where("drakkenne"); place != "the mill" || !strings.Contains(told, "A wheel. Here with you: Verdakho") {
		t.Errorf("she's at %s, and was told %q", place, told)
	}
	for text, saw := range map[string]map[string]bool{"Off, at a run.": {"lasinne": true, "verdakho": false}, "goes on": {"lasinne": false, "verdakho": true}} {
		for who, want := range saw {
			if find(t, table.Log, text).Witnessed(who) != want {
				t.Errorf("%s saw %q: %v", who, text, !want)
			}
		}
	}
	// Ossara has been told of the lane, and not of what's beyond it.
	table = lane(t)
	if told := sets(table, "ossara", off("the mill")); !strings.Contains(told, "The Game Master will say") {
		t.Errorf("Ossara found her own way: %q", told)
	}
}

func TestWhateverIsOnTheWayStopsThem(t *testing.T) {
	for why, c := range map[string]struct {
		before game.Event
		says   string
		at     string
	}{
		"somebody's there":  {placedAt("lasinne", "the lane"), "There's somebody here.", "the lane"},
		"the way is shut":   {sight("the mill", "A wheel, behind a wall."), "The way to the mill is shut now.", "the lane"},
		"nobody has looked": {sight("the lane", "", game.OpeningPlace, "the mill"), "nobody has said yet", "the lane"},
	} {
		table := lane(t, c.before)
		told := sets(table, "drakkenne", off("the mill"))
		if place, _ := table.state().Where("drakkenne"); place != c.at || !strings.Contains(told, c.says) {
			t.Errorf("%s: she's at %s, and was told %q", why, place, told)
		}
		if table.state().Bound["drakkenne"] != "the mill" || !strings.Contains(table.reminders("drakkenne"), "on your way to the mill") {
			t.Errorf("%s: she forgot where she was going", why)
		}
		for _, e := range table.Log.Events() {
			if e.Kind == game.Wish && len(e.SeenBy) != 2 {
				t.Errorf("%s: %v were told where she was going", why, e.SeenBy)
			}
		}
		if gm := strings.Join(table.standing(table.state()), "\n"); !strings.Contains(gm, `Drakkenne was on the way to "the mill"`) {
			t.Errorf("%s: the GM was told %s", why, gm)
		}
		happen(t, table, placedAt("drakkenne", game.OpeningPlace))
		if table.state().Bound["drakkenne"] != "" {
			t.Errorf("%s: she's still on her way once she's somewhere else", why)
		}
	}
	table := lane(t, placedAt("lasinne", "the lane"))
	quietly := off("the mill")
	quietly.Unmet = true
	sets(table, "drakkenne", quietly)
	if place, _ := table.state().Where("drakkenne"); place != "the mill" {
		t.Errorf("somebody she slipped past stopped her at %s", place)
	}
}

func TestAnywhereElseIsForTheGMToSay(t *testing.T) {
	table := lane(t)
	far := off("the harbour")
	far.Along = []string{"Lasinne"}
	sets(table, "drakkenne", far)
	wish := table.state().Wishes["drakkenne"]
	if wish.Place != "the harbour" || !wish.Witnessed("lasinne") || wish.Witnessed("ossara") || !find(t, table.Log, "Off, at a run").Witnessed("ossara") {
		t.Errorf("she wanted %+v", wish)
	}
	if told := table.tell("lasinne", wish); !strings.Contains(told, "Drakkenne asks you along, to the harbour") {
		t.Errorf("Lasinne was told %q", told)
	}
	if asked := table.addressed(table.Log.Events()); len(asked) != 1 || asked[0] != "lasinne" {
		t.Errorf("%v go next", asked)
	}
	gm := &turn{who: game.GM}
	if err := table.putOff(gm); err == nil || !strings.Contains(err.Error(), `Drakkenne wants to go to "the harbour", and has asked Lasinne along`) {
		t.Errorf("the GM could leave her waiting: %v", err)
	}
	if err := table.putOff(gm); err != nil {
		t.Errorf("the GM couldn't let somebody else go first: %v", err)
	}
	if err := table.ungranted(); err == nil {
		t.Error("the scene could end on it")
	}
	if err := table.willing(gm, []string{"drakkenne"}, moveArgs{Place: "the harbour"}); err != nil {
		t.Errorf("the GM couldn't take her there: %v", err)
	}
	happen(t, table, placedAt("drakkenne", "the harbour"))
	if len(table.state().Wishes) != 0 {
		t.Error("she still wants to go there")
	}
}

func TestSomebodyCanBeToldThatTheyCantHaveWhatTheyWant(t *testing.T) {
	table := lane(t)
	sets(table, "drakkenne", off("the harbour"))
	if _, err := table.noRoll(nil, noRollArgs{Who: "Drakkenne", Why: "The tide's in."}); err != nil {
		t.Fatal(err)
	}
	if len(table.state().Wishes) != 0 {
		t.Error("she's still waiting")
	}
	if _, err := table.noRoll(nil, noRollArgs{Who: "Drakkenne", Why: "Again."}); err == nil {
		t.Error("she was answered twice")
	}
}

func TestLettingTimeGoByIsForTheGMToSay(t *testing.T) {
	for _, c := range []struct {
		wants, says string
		done        game.Event
	}{
		{game.ToRest, "wants a rest", game.Event{Kind: game.Rest, Actor: game.GM, Who: []string{"ossara"}, SeenBy: withGM(nil)}},
		{game.ToSleep, "wants to sleep the night", game.Event{Kind: game.Rest, Actor: game.GM, Long: true, Who: []string{"ossara"}, SeenBy: withGM(nil)}},
		{game.ToWait, "wants to let time go by (until dusk)", game.Event{Kind: game.Time, Actor: game.GM, Text: "3 hours later", SeenBy: withGM(nil)}},
	} {
		table := lane(t)
		until := map[bool]string{true: "until dusk"}[c.wants == game.ToWait]
		now := &turn{who: "ossara"}
		if _, err := table.bide(now, "ossara", waitArgs{For: c.wants, How: "Ossara sits down.", Until: until}); err != nil || !now.tried {
			t.Fatalf("%s: %v", c.wants, err)
		}
		w := table.state().Wishes["ossara"]
		if told := table.tell(game.GM, w); !strings.Contains(told, c.says) || w.Witnessed("lasinne") {
			t.Errorf("%s: the GM was told %q, and %v know", c.wants, told, w.SeenBy)
		}
		if happen(t, table, c.done); len(table.state().Wishes) != 0 {
			t.Errorf("%s: she's still waiting", c.wants)
		}
	}
}

func TestNobodyWalksOffWhoIsHeldFast(t *testing.T) {
	table := lane(t, game.Event{Kind: game.Afflict, Actor: "drakkenne", Condition: &game.Condition{Name: game.Restrained}, SeenBy: withGM([]string{"drakkenne"})})
	if told := sets(table, "drakkenne", off("the lane")); !strings.Contains(told, "Use try to get loose") {
		t.Errorf("told %q", told)
	}
	if place, _ := table.state().Where("drakkenne"); place != game.OpeningPlace {
		t.Error("she walked off")
	}
}

func TestAskingSomebodyAlongSaysNothingOfWhoHasGone(t *testing.T) {
	slipped := game.Event{Kind: game.Move, Actor: "lasinne", Who: []string{"lasinne"}, Place: "the lane", Text: "Lasinne slips off.", SeenBy: withGM([]string{"lasinne"})}
	table := lane(t, game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM([]string{"drakkenne", "lasinne", "ossara"})}, slipped)
	far := off("the harbour")
	far.Along = []string{"Lasinne", "Ossara"}
	if told := sets(table, "drakkenne", far); strings.Contains(told, "isn't here") {
		t.Errorf("she was told %q", told)
	}
	if w := table.state().Wishes["drakkenne"]; w.Witnessed("lasinne") || !w.Witnessed("ossara") || len(w.Who) != 2 {
		t.Errorf("she asked %v, and %v heard", w.Who, w.SeenBy)
	}
}

func TestTheGMAsksBeforeMovingThem(t *testing.T) {
	table := lane(t)
	gm := &turn{who: game.GM}
	try := func(a moveArgs) string {
		a.Who, a.Place = []string{"Ossara"}, "the harbour"
		if _, err := table.move(gm, a); err != nil {
			return err.Error()
		}
		return "moved"
	}
	for i, c := range []struct {
		with moveArgs
		want string
	}{
		{moveArgs{Taken: true}, "Say in why"},
		{moveArgs{}, "Where they go is up to Ossara"},
	} {
		if got := try(c.with); !strings.Contains(got, c.want) {
			t.Errorf("%d: %q", i, got)
		}
	}
	table.played.seated["ossara"] = true
	for range 2 {
		if got := try(moveArgs{}); !strings.Contains(got, "A person plays Ossara") {
			t.Errorf("a person was moved without a word: %q", got)
		}
	}
	table.turned["ossara"] = len(table.Log.Events())
	if got := try(moveArgs{}); got != "moved" {
		t.Errorf("Ossara had her say, and still: %q", got)
	}
	if got := try(moveArgs{Taken: true, Why: "They drag her off."}); got != "moved" {
		t.Errorf("nobody can be dragged off: %q", got)
	}
}

// A person who wants something has the GM's next turn, once whoever they ask along
// has had theirs. Anybody else waits for the rest to go.
func TestAWishIsAnsweredBeforePlayGoesOn(t *testing.T) {
	for _, seated := range []bool{true, false} {
		var order []string
		sets := func(use call) {
			use("go", m{"place": "the harbour", "how": "Ossara sets off.", "along": []string{"Lasinne"}})
		}
		table := ember(t, openLog(t), 1, newFake(t, func(who string, turn int, told string, use call) error {
			if closing(told) {
				return nil
			}
			order = append(order, who)
			switch {
			case who == "Ossara":
				sets(use)
			case who != game.GM:
				use("pass", m{})
			case turn == 1:
				use("hand_over", handTo("Ossara", "Drakkenne", "Lasinne"))
			default:
				use("no_roll", m{"who": "Ossara", "why": "Not at this hour."})
				use("end_beat", m{"summary": "Done."})
			}
			return nil
		}))
		if seated {
			takenBy(table, "ossara", func(journal bool, use call) {
				if journal {
					use("journal", m{"text": "A long day."})
					return
				}
				sets(use)
			})
			if err := table.Sit("ossara"); err != nil {
				t.Fatal(err)
			}
		}
		play(t, table)
		want := "gm Ossara Lasinne Drakkenne gm"
		if seated {
			want = "gm Lasinne gm"
		}
		if got := strings.Join(order, " "); got != want {
			t.Errorf("seated %v: they went %q, not %q", seated, got, want)
		}
	}
}

// Somebody took it that whoever they'd asked had come, and had the doors locked on them.
func TestWhoeverWasAskedAlongIsntTakenToHaveCome(t *testing.T) {
	table := lane(t)
	near := off("the lane")
	near.Along = []string{"Lasinne"}
	if told := sets(table, "drakkenne", near); !strings.Contains(told, "You asked Lasinne to come") || !strings.Contains(told, "aren't with you yet") {
		t.Errorf("she was told %q", told)
	}
	if told := sets(table, "drakkenne", off(game.OpeningPlace)); strings.Contains(told, "You asked") {
		t.Errorf("having asked nobody, she was told %q", told)
	}
}

func TestSomebodyInAHurryCanGoStraightPast(t *testing.T) {
	table := lane(t, placedAt("lasinne", "the lane"))
	now := &turn{who: "drakkenne"}
	for i, want := range []string{"the lane", "the lane", "the mill"} {
		_, err := table.walk(now, "drakkenne", off("the mill"))
		if at := table.whereabouts("drakkenne"); at != want || (err != nil) != (i == 1) {
			t.Errorf("after %d: she's at %q, and was told %v", i+1, at, err)
		}
	}
}

// Being told that a shout won't reach somebody would say where they aren't.
func TestAnybodyCanShoutForSomebody(t *testing.T) {
	table := lane(t, game.Event{Kind: game.Speech, Actor: "verdakho", Text: "This way!", SeenBy: withGM(four)})
	if _, err := table.say(&turn{who: "drakkenne"}, "drakkenne", sayArgs{Text: "Verdakho! Where are you?", Loud: true}); err != nil {
		t.Errorf("she was told %v", err)
	}
	if _, err := table.say(&turn{who: "drakkenne"}, "drakkenne", sayArgs{Text: "Verdakho, where are you?"}); err == nil {
		t.Error("she wasn't told that he isn't there")
	}
}
