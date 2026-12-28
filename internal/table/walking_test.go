package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// yard is a game whose GM says that there's a yard within reach of the square,
// where Ossara is, and an attic that nobody can get to. Everyone else plays as
// they're told to, once each.
func yard(t *testing.T, does map[string]func(use call)) (log *game.Log, told map[string][]string) {
	t.Helper()
	told = map[string][]string{}
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		told[who] = append(told[who], heard)
		switch {
		case closing(heard):
		case who != game.GM && does[who] != nil && len(told[who]) == 1:
			does[who](use)
		case who != game.GM:
			use("pass", m{})
		case turn == 1:
			use("move", m{"who": []string{"Ossara"}, "place": "the yard"})
			use("describe", m{"place": "the yard", "what": "Mud and a pump."})
			use("describe", m{"place": game.OpeningPlace, "what": "A square with a well.", "ways": []string{"The Yard", "the lane"}, "earshot": []string{"the yard"}})
			use("hand_over", handTo("Drakkenne"))
		case turn == 2:
			for range 2 {
				use("hand_over", handTo("Drakkenne", "Ossara"))
			}
		default:
			use("end_beat", m{"summary": "Done.", "took": 1})
		}
		return nil
	})
	log = openLog(t)
	play(t, ember(t, log, 1, fake))
	return log, told
}

func find(t *testing.T, log *game.Log, text string) game.Event {
	t.Helper()
	for _, e := range log.Events() {
		if strings.Contains(e.Text, text) {
			return e
		}
	}
	t.Fatalf("nobody ever %s", text)
	return game.Event{}
}

func TestSomebodyWhoGoesToAnotherIsHeardThereAndNotWhereTheyWere(t *testing.T) {
	var answers []string
	log, told := yard(t, map[string]func(call){"Drakkenne": func(use call) {
		answers = append(answers, use("go", m{"place": "yard", "how": "Drakkenne sets off."}))
		answers = append(answers, use("go", m{"place": "the yard", "how": "Drakkenne runs through the arch."}))
		answers = append(answers, use("go", m{"place": game.OpeningPlace, "how": "Drakkenne runs back."}))
		use("say", m{"text": "There you are."})
	}})
	for i, want := range []string{"From here you can walk to: the yard; the lane.", "Mud and a pump. Here with you: Ossara.", "There's somebody here, who'll see you hurry past"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d should say %q: %q", i, want, answers[i])
		}
	}
	for _, who := range []string{"lasinne", "ossara", "drakkenne", game.GM} {
		if !find(t, log, "through the arch").Witnessed(who) {
			t.Errorf("%s should have seen her go", who)
		}
	}
	if said := find(t, log, "There you are"); !said.Witnessed("ossara") || said.Witnessed("lasinne") {
		t.Errorf("heard by %v", said.SeenBy)
	}
	// Those left behind see how she goes, and aren't told where that took her.
	for _, heard := range told["Lasinne"] {
		if strings.Contains(heard, "now at") {
			t.Errorf("Lasinne was told %q", heard)
		}
	}
}

func TestSomebodySlippingAwayIsSeenByNobody(t *testing.T) {
	log, told := yard(t, map[string]func(call){"Drakkenne": func(use call) {
		use("go", m{"place": "the yard", "how": "Drakkenne melts into the arch.", "hidden": true, "unnoticed_there": true})
	}})
	if e := find(t, log, "melts"); len(e.SeenBy) != 2 {
		t.Errorf("seen by %v", e.SeenBy)
	}
	for _, heard := range told["Ossara"] {
		if strings.Contains(heard, "Here with you: Drakkenne") {
			t.Errorf("Ossara was told %q", heard)
		}
	}
}

func TestSomebodyWhoSlipsAwayToAFriendIsSeenByTheFriend(t *testing.T) {
	log, told := yard(t, map[string]func(call){"Drakkenne": func(use call) {
		use("go", m{"place": "the yard", "how": "Drakkenne melts into the arch.", "hidden": true})
	}})
	if e := find(t, log, "melts"); !e.Witnessed("ossara") || e.Witnessed("lasinne") || e.Witnessed("verdakho") {
		t.Errorf("seen by %v", e.SeenBy)
	}
	if last := told["Ossara"]; len(last) == 0 || !strings.Contains(last[0], "Here with you: Drakkenne") {
		t.Errorf("Ossara was told %q", last)
	}
	for _, heard := range told["Lasinne"] {
		if strings.Contains(heard, "melts") {
			t.Errorf("Lasinne was told %q", heard)
		}
	}
}

func TestAQuestionThatPeopleHaveOvertakenSaysSo(t *testing.T) {
	table := opened(t, game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"ossara"}, Place: "the yard", SeenBy: withGM([]string{"ossara"})})
	table.questions["ossara"] = question{after: len(table.Log.Events())}
	if told := table.overtaken("ossara"); told != "" {
		t.Errorf("warned of nothing: %q", told)
	}
	leaves := func(who string, seen ...string) game.Event {
		return game.Event{Kind: game.Move, Actor: who, Who: []string{who}, Place: "the yard", Text: "Off.", SeenBy: withGM(seen)}
	}
	happen(t, table, leaves("lasinne", "lasinne"))
	if told := table.overtaken("ossara"); told != "" {
		t.Errorf("told of somebody unseen: %q", told)
	}
	happen(t, table, leaves("drakkenne", "drakkenne", "ossara"))
	if told := table.overtaken("ossara"); !strings.Contains(told, "Drakkenne") || strings.Contains(told, "Lasinne") {
		t.Errorf("told %q", told)
	}
}

func TestSomebodyIsntToldOfWhoTheyHaventNoticed(t *testing.T) {
	who := game.CastID("the watcher")
	table := opened(t, game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{who}, Name: "Pell", Voice: "a figure in grey", Place: game.OpeningPlace, Unnoticed: []string{"drakkenne"}, SeenBy: []string{game.GM, who}})
	looks := game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM([]string{who})}
	happen(t, table, looks)
	if told := table.surroundings(who); strings.Contains(told, "Drakkenne") || !strings.Contains(told, "Lasinne") {
		t.Errorf("told %q", told)
	}
	happen(t, table, game.Event{Kind: game.Speech, Actor: "drakkenne", Text: "Evening.", SeenBy: withGM([]string{"drakkenne", who})}, looks)
	if told := table.surroundings(who); !strings.Contains(told, "Drakkenne") {
		t.Errorf("once she had spoken, told %q", told)
	}
}

func TestPlacesReadNaturally(t *testing.T) {
	for place, want := range map[string]string{"the yard": "at the yard", "inside the warehouse": "inside the warehouse", "Under the bridge": "Under the bridge", "Inverley": "at Inverley", "the inn": "at the inn"} {
		if got := standingAt(place); got != want {
			t.Errorf("%q reads %q", place, got)
		}
	}
}

func TestWhereNobodyHasBeenIsLeftToTheGM(t *testing.T) {
	var answers []string
	yard(t, map[string]func(call){"Drakkenne": func(use call) {
		answers = append(answers, use("go", m{"place": "the lane", "how": "Drakkenne walks off."}), use("say", m{"text": "Anyone here?"}))
	}})
	for _, answer := range answers {
		if !strings.Contains(answer, "nobody has said yet what you find") {
			t.Errorf("she was told %q", answer)
		}
	}
}

func TestAShoutCarriesAndTalkDoesnt(t *testing.T) {
	log, _ := yard(t, map[string]func(call){"Drakkenne": func(use call) {
		use("say", m{"text": "Get in here!", "shouted": true})
		use("say", m{"text": "She won't come."})
	}})
	if !find(t, log, "Get in here").Witnessed("ossara") || find(t, log, "won't come").Witnessed("ossara") {
		t.Error("Ossara should have heard the shout, and nothing else")
	}
}

func TestSpeakingToSomebodyWhoIsntThereIsPointedOutOnce(t *testing.T) {
	var answers []string
	yard(t, map[string]func(call){"Drakkenne": func(use call) {
		use("say", m{"text": "What did Ossara say?"})
		for range 2 {
			answers = append(answers, use("say", m{"text": "Lasinne, wait."}))
		}
	}})
	if strings.Contains(answers[0], "isn't here") {
		t.Errorf("Lasinne is there: %q", answers[0])
	}
	table := ember(t, openLog(t), 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	for _, e := range []game.Event{
		{Kind: game.Speech, Actor: "ossara", Text: "Morning.", SeenBy: []string{game.GM, "ossara", "drakkenne"}},
		{Kind: game.Move, Actor: game.GM, Who: []string{"ossara"}, Place: "the yard", SeenBy: []string{game.GM, "ossara"}},
		{Kind: game.Narration, Actor: game.GM, Text: "Ossara goes out.", SeenBy: []string{game.GM, "drakkenne", "lasinne"}},
	} {
		if _, err := table.write(e); err != nil {
			t.Fatal(err)
		}
	}
	now := &turn{who: "drakkenne"}
	if err := table.tellAbsent(now, "drakkenne", sayArgs{Text: "I never trusted Ossara."}); err != nil {
		t.Errorf("talking about somebody: %v", err)
	}
	if err := table.tellAbsent(now, "drakkenne", sayArgs{Text: "Come back, Ossara!"}); err == nil {
		t.Error("nobody said that Ossara had gone")
	}
	if err := table.tellAbsent(now, "drakkenne", sayArgs{Text: "Come back, Ossara!"}); err != nil {
		t.Errorf("it's only said once: %v", err)
	}
}

func TestWhoIsWithSomebodyIsAsFarAsTheyKnow(t *testing.T) {
	table := ember(t, openLog(t), 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	away := game.Event{Kind: game.Move, Actor: "ossara", Who: []string{"ossara"}, Place: "the yard", Text: "Ossara slips out.", SeenBy: []string{game.GM, "ossara"}}
	if _, err := table.write(away); err != nil {
		t.Fatal(err)
	}
	if told := table.surroundings("lasinne"); !strings.Contains(told, "Ossara") {
		t.Errorf("Lasinne was told that Ossara had slipped away: %q", told)
	}
}

func TestTheGMIsToldWhenNobodyCouldWalkFromAPlace(t *testing.T) {
	table := ember(t, openLog(t), 1, newFake(t, nil))
	s := game.State{Sights: map[string]game.Sight{"shut": {Open: "Bare stone."}, "open": {Open: "Grass.", Ways: []string{"the lane"}}}}
	if told := table.sight(s, "shut"); !strings.Contains(told, "Nobody can walk anywhere from there") {
		t.Error(told)
	}
	if told := table.sight(s, "open"); strings.Contains(told, "Nobody can walk") || !strings.Contains(told, "the lane") {
		t.Error(told)
	}
}

// Somebody the GM moves used to be told of alone, and whoever stayed behind was
// told that they were still there.
func TestThoseLeftBehindKnowWhoHasGone(t *testing.T) {
	for _, unseen := range []bool{false, true} {
		table := ember(t, openLog(t), 1, nil)
		if err := table.arrival(); err != nil {
			t.Fatal(err)
		}
		if _, err := table.write(game.Event{Kind: game.Narration, Actor: game.GM, Text: "Somebody is moving about overhead.", SeenBy: withGM([]string{"lasinne", "verdakho", "ossara"})}); err != nil {
			t.Fatal(err)
		}
		if _, err := table.move(&turn{who: game.GM}, moveArgs{Who: []string{"Drakkenne"}, Place: "the loft", Why: "The rope takes her up.", Taken: true, Unseen: unseen}); err != nil {
			t.Fatal(err)
		}
		if there := strings.Contains(table.surroundings("lasinne"), "Drakkenne"); there != unseen {
			t.Errorf("unseen %v: Lasinne was told %q", unseen, table.surroundings("lasinne"))
		}
		if _, err := table.move(&turn{who: game.GM}, moveArgs{Who: []string{"Lasinne"}, Place: "the loft", Why: "The rope takes her up.", Taken: true, Unseen: unseen}); err != nil {
			t.Fatal(err)
		}
		if there := strings.Contains(table.surroundings("drakkenne"), "Lasinne"); there == unseen {
			t.Errorf("unseen %v: Drakkenne was told %q", unseen, table.surroundings("drakkenne"))
		}
		for _, e := range table.Log.Events() {
			if told := table.tell("ossara", e); e.Kind == game.Passing && (unseen || strings.Contains(told, "loft") || (e.Witnessed("ossara") && !e.Closed)) {
				t.Errorf("unseen %v: Ossara was told %q", unseen, told)
			}
		}
	}
}

func TestNobodyIsToldThatSomebodyTheyNeverSawHasGone(t *testing.T) {
	table := ember(t, openLog(t), 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	thief := game.CastID("thief")
	for _, e := range []game.Event{
		{Kind: game.Enter, Actor: game.GM, Who: []string{thief}, Name: "Thief", Voice: "the shadow", Place: game.OpeningPlace, SeenBy: withGM([]string{thief})},
		{Kind: game.Action, Actor: thief, Voice: "the shadow", Text: "A shadow waves.", SeenBy: withGM([]string{thief, "ossara"})},
	} {
		if _, err := table.write(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := table.passing([]string{thief}, game.OpeningPlace, true); err != nil {
		t.Fatal(err)
	}
	events := table.Log.Events()
	if last := events[len(events)-1]; last.Kind != game.Passing || !last.Witnessed("ossara") || last.Witnessed("lasinne") {
		t.Errorf("%s was seen by %v", last.Kind, last.SeenBy)
	}
}
