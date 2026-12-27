package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// waits plays one GM turn against a table set up just so, and returns what each
// of its calls was told.
func waits(t *testing.T, setUp func(*Table), calls func(use call) []string) []string {
	t.Helper()
	var answers []string
	var table *Table
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if who != game.GM || closing(told) || turn > 1 {
			if who == game.GM && !closing(told) {
				use("end_beat", m{"summary": "Done."})
			}
			return nil
		}
		use("describe", m{"place": game.OpeningPlace, "what": "A square."})
		use("aim", m{"what": "Get by."})
		table.rounds = 1
		setUp(table)
		answers = calls(use)
		clear(table.played.seated)
		table.played.eager = nil
		use("hand_over", handTo("Drakkenne"))
		return nil
	})
	fake.careful = true
	table = ember(t, openLog(t), 1, fake)
	play(t, table)
	return answers
}

func says(t *testing.T, answers []string, wanted ...string) {
	t.Helper()
	for i, want := range wanted {
		if i >= len(answers) || !strings.Contains(answers[i], want) {
			t.Fatalf("answer %d should say %q: %q", i, want, answers)
		}
	}
}

// asking has Drakkenne say each of these to Ossara, who hasn't had a turn since.
func asking(words ...string) func(*Table) {
	return func(t *Table) {
		for _, text := range words {
			_, _ = t.write(game.Event{Kind: game.Speech, Actor: "drakkenne", Text: text, SeenBy: withGM([]string{"drakkenne", "ossara"})})
		}
		t.spokenTo["ossara"] = "drakkenne"
	}
}

func seating(id string) func(*Table) { return func(t *Table) { t.played.seated[id] = true } }

func TestNothingGoesOnWhileAPersonHasAskedForATurn(t *testing.T) {
	const wants = "Ossara has something to do"
	says(t, waits(t, func(t *Table) {
		seating("ossara")(t)
		t.played.hurry("ossara")
	}, func(use call) []string {
		return []string{use("end_beat", m{"summary": "Done."}), use("end_beat", m{"summary": "Done."}), use("pass_time", m{"minutes": 5}), use("rest", m{"who": []string{"Drakkenne"}})}
	}), wants, wants, wants, wants)
}

func TestAPersonIsAskedBeforeALongTimeGoesBy(t *testing.T) {
	says(t, waits(t, func(t *Table) {
		seating("ossara")(t)
		t.silent["ossara"] = 2
	}, func(use call) []string {
		return []string{use("pass_time", m{"minutes": 10}), use("pass_time", m{"minutes": 90}), use("pass_time", m{"minutes": 90})}
	}), "10 minutes later", "Others have had turns since Ossara", "1 hour and 30 minutes later")
	says(t, waits(t, seating("ossara"), func(use call) []string {
		return []string{use("pass_time", m{"minutes": 90})}
	}), "1 hour and 30 minutes later")
}

func TestNobodyIsTakenAwayBeforeTheyCanBeAnswered(t *testing.T) {
	const early = "Ossara has just been asked something by Drakkenne"
	spoken := asking("Which way?")
	says(t, waits(t, spoken, func(use call) []string {
		return []string{use("move", m{"who": []string{"Drakkenne"}, "place": "the mill"}), use("move", m{"who": []string{"Drakkenne"}, "place": "the mill"}), use("move", m{"who": []string{"Drakkenne"}, "place": "the mill"})}
	}), early, "Where they go is up to Drakkenne", "now at the mill")
	says(t, waits(t, spoken, func(use call) []string {
		return []string{use("move", m{"who": []string{"Drakkenne", "Ossara"}, "place": "the mill", "why": "The ground gives way.", "taken": true})}
	}), "now at the mill")
	says(t, waits(t, spoken, func(use call) []string {
		return []string{use("rest", m{"who": []string{"Drakkenne", "Ossara"}})}
	}), early)
}

// Not everything said to somebody wants an answer, and a remark that doesn't is no
// reason to hold up the rest.
func TestOnlyAQuestionHoldsAnybodyUp(t *testing.T) {
	for _, c := range []struct {
		said  []string
		waits bool
	}{
		{[]string{"The sword stays put, Ossara."}, false},
		{[]string{"Is it safe, Ossara?"}, true},
		{[]string{"Is it safe, Ossara?", "Because I don't think so."}, true},
		{[]string{"Tell me what you saw, Ossara."}, true},
	} {
		want := "5 minutes later"
		if c.waits {
			want = "Ossara has just been asked something"
		}
		says(t, waits(t, asking(c.said...), func(use call) []string { return []string{use("pass_time", m{"minutes": 5})} }), want)
		says(t, waits(t, func(t *Table) { seating("ossara")(t); asking(c.said...)(t) }, func(use call) []string {
			return []string{use("pass_time", m{"minutes": 5})}
		}), "a person plays them")
	}
}

// What was asked before somebody else did something is over with.
func TestAnOldQuestionIsNotAskedForEver(t *testing.T) {
	table := opened(t)
	asking("Is it safe?")(table)
	happen(t, table, talk("lasinne", 1, "ossara", "drakkenne")...)
	asking("The sword stays put.")(table)
	if table.questioned("ossara", "drakkenne") {
		t.Error("a question from long ago still wants an answer")
	}
}

func TestASceneDoesNotEndOnATurnThatIsStillToCome(t *testing.T) {
	const coming = "You gave Ossara a turn in this scene, and it hasn't come yet"
	owed := func(t *Table) {
		t.owed = []string{"ossara", "lasinne"} // only one of whom the GM asked for
		t.questions["ossara"] = question{handOverTurn: handOverTurn{Who: "Ossara", Prompt: "Well?", Decision: new(bool)}}
	}
	ends := func(use call) []string {
		return []string{use("end_beat", m{"summary": "Done."}), use("end_beat", m{"summary": "Done."})}
	}
	says(t, waits(t, owed, ends), coming, "last scene")
	says(t, waits(t, func(t *Table) { owed(t); seating("ossara")(t) }, ends), "A person plays them", "A person plays them")
	says(t, waits(t, func(t *Table) { owed(t); t.rounds = maxRounds + maxExtra }, ends), coming, "last scene")
	says(t, waits(t, func(t *Table) { owed(t); t.rounds, t.Settings.Beats = maxRounds+maxExtra, 2 }, ends), "Closed.")

	table := opened(t)
	table.rounds = maxRounds
	if !table.ranLong() {
		t.Fatal("the scene is over with nobody waiting")
	}
	owed(table)
	if told := table.windingUp(); table.ranLong() || !strings.Contains(told, "Ossara hasn't had the turn you gave them") {
		t.Errorf("the scene is over: %v, and the GM was told %q", table.ranLong(), told)
	}
	if table.rounds = maxRounds + maxExtra; !table.ranLong() {
		t.Error("the scene never ends")
	}
}

func TestTheLastSceneSaysSo(t *testing.T) {
	for beats, want := range map[int]string{1: "the last scene of the session", 2: "This scene may be over soon"} {
		table := opened(t)
		table.Settings.Beats, table.rounds = beats, maxRounds-1
		if told := table.winding("ossara"); !strings.Contains(told, want) {
			t.Errorf("with %d scenes, she was told %q", beats, told)
		}
	}
}

func TestNothingSkipsOverAPersonWhoWasSpokenTo(t *testing.T) {
	const theirs = "a person plays them"
	says(t, waits(t, func(t *Table) {
		seating("ossara")(t)
		t.spokenTo["ossara"] = "drakkenne"
	}, func(use call) []string {
		return []string{use("pass_time", m{"minutes": 5}), use("pass_time", m{"minutes": 5}), use("end_beat", m{"summary": "Done."}), use("move", m{"who": []string{"Ossara"}, "place": "the mill"})}
	}), theirs, theirs, theirs, theirs)
	// Not even once whoever spoke to them has gone.
	says(t, waits(t, func(t *Table) {
		seating("ossara")(t)
		t.spokenTo["ossara"] = "somebody-gone"
	}, func(use call) []string {
		return []string{use("pass_time", m{"minutes": 5}), use("pass_time", m{"minutes": 5})}
	}), theirs, theirs)
}

func TestNothingGoesOnFromWordsThatWereRefused(t *testing.T) {
	const unsaid = "nobody has heard it"
	refused := m{"text": "She says \"we must all go home now\" and goes.", "to": []string{"everyone"}}
	told := m{"text": "She goes home.", "to": []string{"everyone"}}
	says(t, waits(t, func(*Table) {}, func(use call) []string {
		return []string{use("narrate", refused), use("end_beat", m{"summary": "Done."}), use("narrate", told), use("end_beat", m{"summary": "Done."})}
	}), "Someone speaks in that", unsaid, "Told to", "last scene")
	says(t, waits(t, func(*Table) {}, func(use call) []string {
		return []string{use("narrate", refused), use("hand_over", handTo("Ossara")), use("hand_over", handTo("Ossara"))}
	}), "Someone speaks in that", unsaid, "Over to Ossara")
}

func TestSomebodyMovedIsToldWhy(t *testing.T) {
	table := ember(t, openLog(t), 1, newFake(t, nil))
	e := game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"ossara"}, Place: "the mill", Text: "Ossara: now at the mill", Here: "Ossara has gone back for the lamp.", SeenBy: withGM([]string{"ossara"})}
	if told := table.tell("ossara", e); told != "[Ossara: now at the mill] Ossara has gone back for the lamp." {
		t.Errorf("Ossara was told %q", told)
	}
}

func TestAnOutsiderStaysUntilTheyAreAnswered(t *testing.T) {
	var table *Table
	answers := waits(t, func(t *Table) { table = t }, func(use call) []string {
		use("enter", m{"who": "Currodze", "as": "the hatter", "known_for": "a hatter", "here_because": "looking for a cap"})
		id, _ := table.inCast("the hatter")
		happen(t, table, game.Event{Kind: game.Speech, Actor: id, Text: "Is that my cap?", SeenBy: withGM([]string{id, "ossara"})})
		table.spokenTo["ossara"] = id
		return []string{use("exit", m{"who": "the hatter"}), use("exit", m{"who": "the hatter"})}
	})
	says(t, answers, "Ossara has just been asked something by the hatter", "out of play")
}

func TestAPersonWhoIsSpokenToKeepsALongSceneOpen(t *testing.T) {
	table := ember(t, openLog(t), 1, newFake(t, nil))
	if err := table.begin(); err != nil {
		t.Fatal(err)
	}
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	table.spokenTo["ossara"] = "drakkenne"
	says := func(text string) {
		happen(t, table, game.Event{Kind: game.Speech, Actor: "drakkenne", Text: text, SeenBy: withGM([]string{"drakkenne", "ossara"})})
	}
	for _, c := range []struct {
		said   string
		rounds int
		over   bool
	}{{"Look at that.", maxRounds - 1, false}, {"Look at that.", maxRounds, true}, {"Is that yours?", maxRounds, false}, {"Is that yours?", maxRounds + maxExtra, true}} {
		says(c.said)
		if table.rounds = c.rounds; table.ranLong() != c.over {
			t.Errorf("%q after %d rounds: over is %v", c.said, c.rounds, !c.over)
		}
	}
	seating("ossara")(table)
	if table.rounds = maxStuck - 1; table.ranLong() {
		t.Error("a scene closed on a person who had been spoken to")
	}
	if told := table.windingUp(); !strings.Contains(told, "Ossara hasn't answered Drakkenne") {
		t.Errorf("the GM was told %q", told)
	}
}

func TestAMoveNeedsMoreThanALetter(t *testing.T) {
	for text, ok := range map[string]bool{"": false, " p ": false, "No": true, "She runs.": true} {
		if err := needs(text); (err == nil) != ok {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestTheGameMasterIsToldWhoDidNotHearAWhisper(t *testing.T) {
	table := ember(t, openLog(t), 1, newFake(t, nil))
	e := game.Event{Kind: game.Speech, Actor: "drakkenne", To: []string{"Ossara"}, Text: "Hush.", SeenBy: withGM([]string{"drakkenne", "ossara"})}
	if told := table.tell(game.GM, e); !strings.Contains(told, "Nobody else heard this") {
		t.Errorf("the GM was told %q", told)
	}
	if told := table.tell("ossara", e); strings.Contains(told, "Nobody else") {
		t.Errorf("Ossara was told %q", told)
	}
}

func TestALongTimeDoesNotPassOverNewsForOneAlone(t *testing.T) {
	alone := game.Event{Kind: game.Narration, Actor: game.GM, Text: "Under the cup there's a note.", SeenBy: withGM([]string{"ossara"})}
	table := opened(t, alone)
	now := &turn{who: game.GM}
	if err := table.dwelt(now, longWait-1); err != nil {
		t.Errorf("a short time was stopped: %v", err)
	}
	if err := table.dwelt(now, longWait); err == nil || !strings.Contains(err.Error(), "Ossara has just been told") {
		t.Errorf("a long time wasn't: %v", err)
	}
	if err := table.dwelt(now, longWait); err != nil {
		t.Errorf("it was stopped twice: %v", err)
	}
	for what, next := range map[string]game.Event{
		"a turn":              {Kind: game.Prompt, Actor: game.GM, Who: []string{"ossara"}, Text: "Well?", SeenBy: withGM([]string{"ossara"})},
		"the end of a scene":  {Kind: game.Beat, Actor: game.GM, Text: "Done.", SeenBy: withGM(nil)},
		"something for a few": {Kind: game.Narration, Actor: game.GM, Text: "A bell.", SeenBy: withGM([]string{"ossara", "lasinne"})},
	} {
		if after := opened(t, alone, next); after.hasNews("ossara") {
			t.Errorf("after %s, it was still news", what)
		}
	}
}

func TestPromisesAreToldInFullOnlyWhenTheyChange(t *testing.T) {
	words := game.Event{Kind: game.Speech, Actor: "lasinne", Text: "I'll mend the gate.", SeenBy: withGM([]string{"lasinne", "ossara"})}
	table := opened(t, words, game.Event{Kind: game.Promised, Actor: game.GM, Who: []string{"lasinne"}, To: []string{"ossara"}, Text: "mend the gate", SeenBy: withGM([]string{"lasinne", "ossara"})})
	first, second := table.vows("ossara"), table.vows("ossara")
	if !strings.Contains(first, "mend the gate") || strings.Contains(second, "gate") || !strings.Contains(second, "as you were last told") {
		t.Errorf("she was told %q, then %q", first, second)
	}
	if fresh := table.asThingsStand("ossara"); !strings.Contains(fresh, "mend the gate") {
		t.Errorf("a conversation begun afresh has %q", fresh)
	}
	happen(t, table, game.Event{Kind: game.Promised, Actor: game.GM, Who: []string{"lasinne"}, To: []string{"ossara"}, Text: "and oil it", SeenBy: withGM([]string{"lasinne", "ossara"})})
	if again := table.vows("ossara"); !strings.Contains(again, "mend the gate") || !strings.Contains(again, "oil it") {
		t.Errorf("with another, she was told %q", again)
	}
}

func TestTheGMIsToldThatHealingWhichDidNothingCostNothing(t *testing.T) {
	p := healer(t, func(int, call) {}, on(1, func(use call) { use("act", treat("Second Wind", "Lasinne")) }))
	if gm := strings.Join(p.told[game.GM], "\n"); !strings.Contains(gm, "Second Wind did nothing for Lasinne and cost nothing") {
		t.Errorf("the Game Master was told %q", gm)
	}
	for who, told := range p.told {
		if who != game.GM && strings.Contains(strings.Join(told, ""), "cost nothing") {
			t.Errorf("%s was told what it cost", who)
		}
	}
}

// Nobody has come from where the story opens, so there's nothing to explain.
func TestTheFirstSceneCanBeSetWithoutSayingHowTheyCame(t *testing.T) {
	table := opened(t)
	to := func(place string) error {
		return table.willing(&turn{who: game.GM}, []string{"drakkenne"}, moveArgs{Place: place})
	}
	if err := to("the mill"); err != nil {
		t.Errorf("the GM was stopped: %v", err)
	}
	for why, after := range map[string]game.Event{
		"she has been put somewhere":  placedAt("drakkenne", "the mill"),
		"somebody has done something": {Kind: game.Speech, Actor: "ossara", Text: "Well now.", SeenBy: withGM(four)},
		"a scene has gone by":         {Kind: game.Beat, Actor: game.GM, SeenBy: []string{game.GM}},
	} {
		table = opened(t, after)
		if to("the well") == nil {
			t.Errorf("%s: she was put elsewhere, and nobody said how she got there", why)
		}
	}
}
