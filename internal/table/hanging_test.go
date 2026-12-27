package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

const asksHer = "What are you after?"

// lastScene plays a session's only scene for as long as it can go on. In the turn it
// runs out in, Wren asks Drakkenne something. Final is what the GM does with each of its
// last words.
func lastScene(t *testing.T, log *game.Log, answers string, final func(n int, use call)) (told []string, table *Table) {
	t.Helper()
	asked, words := false, 0
	fake := newFake(t, func(who string, turn int, now string, use call) error {
		if closing(now) {
			told = append(told, who+": "+now)
			return nil
		}
		switch {
		case who == "Wren":
			use("say", m{"text": asksHer, "to": []string{"Drakkenne"}})
		case who == "Drakkenne" && asked:
			told = append(told, who+": "+now)
			use("say", m{"text": answers})
		case who != game.GM:
			use("pass", m{})
		case strings.Contains(now, "it has run its length. Settle"):
			told = append(told, "last word: "+now)
			words++
			final(words, use)
		case turn == 1:
			use("enter", m{"who": "Wren", "as": "the boy", "brief": "He wants to know."})
			use("hand_over", handTo("Drakkenne", "Lasinne"))
		case table.ranLong() && !asked:
			asked = true
			use("cue", m{"who": "Wren", "prompt": "Ask her."})
			use("hand_over", handTo("Drakkenne"))
		default:
			use("hand_over", handTo("Drakkenne"))
		}
		return nil
	})
	fake.careful = false
	table = ember(t, log, 1, fake)
	table.TurnLimit *= 5
	play(t, table)
	return told, table
}

func placeOf(told []string, words string) int {
	for i, line := range told {
		if strings.Contains(line, words) {
			return i
		}
	}
	return -1
}

func TestWhoeverIsAskedSomethingAtTheVeryEndAnswers(t *testing.T) {
	log := openLog(t)
	told, table := lastScene(t, log, "Peace.", func(n int, use call) {
		use("narrate", m{"text": "The lamp goes out.", "to": []string{"everyone"}})
		use("end_beat", m{"summary": "Done.", "took": 1})
	})
	if turn, word := placeOf(told, "last turn you'll have"), placeOf(told, "last word: "); turn < 0 || word < turn {
		t.Errorf("she had no turn before the last word: %q", told)
	}
	question, answer, end := 0, 0, 0
	for i, e := range log.Events() {
		switch {
		case e.Text == asksHer:
			question = i
		case e.Text == "Peace.":
			answer = i
		case e.Kind == game.Beat:
			end = i
		}
	}
	if question == 0 || answer < question || end < answer {
		t.Errorf("asked at %d, answered at %d, over at %d", question, answer, end)
	}
	if _, who := table.stoppedOn(log.Events()); len(who) > 0 {
		t.Errorf("it's said to have stopped before %v answered", who)
	}
}

func TestTheLastWordCanBeHandedOverOnceMore(t *testing.T) {
	told, table := lastScene(t, openLog(t), "Peace.", func(n int, use call) { use("hand_over", handTo("Drakkenne")) })
	turns, words := 0, 0
	for _, line := range told {
		if strings.Contains(line, "last turn you'll have") {
			turns++
		}
		if strings.HasPrefix(line, "last word: ") {
			words++
		}
	}
	if turns != lastLaps || words != lastLaps || !table.finished() {
		t.Errorf("she had %d last turns, and the GM %d last words", turns, words)
	}
}

func TestASessionCanStopOnAQuestionOnPurpose(t *testing.T) {
	log := openLog(t)
	var first string
	told, table := lastScene(t, log, "Peace.", func(n int, use call) {
		use("cue", m{"who": "Wren", "prompt": "Ask her again."})
		if n == lastLaps {
			first = use("end_beat", m{"summary": "Done.", "took": 1})
		}
	})
	if !strings.Contains(first, "That was the last scene") {
		t.Errorf("ending it was answered %q", first)
	}
	asked, who := table.stoppedOn(log.Events())
	if asked.Text != asksHer || len(who) != 1 || who[0] != "drakkenne" {
		t.Fatalf("it stopped on %q, put to %v", asked.Text, who)
	}
	i := placeOf(told, "just as the boy asked you: “"+asksHer)
	if i < 0 || !strings.HasPrefix(told[i], "Drakkenne") || placeOf(told[i+1:], "just as the boy asked") >= 0 {
		t.Errorf("only she should have been told as she wrote her journal: %q", told)
	}
	if strings.Contains(table.leftHanging("lasinne"), asksHer) {
		t.Error("somebody who never heard it was told of it")
	}

	next := ember(t, log, 1, nil)
	if err := next.begin(); err != nil {
		t.Fatal(err)
	}
	next.takeUp()
	if got := strings.Join(next.takingUp(), ""); next.spokenTo["drakkenne"] != game.CastID("wren") || !strings.Contains(got, "the boy asked Drakkenne: “"+asksHer) {
		t.Errorf("the next session starts with %q, and %v to answer", got, next.spokenTo)
	}
	happen(t, next, game.Event{Kind: game.Speech, Actor: "drakkenne", Text: "Peace.", SeenBy: withGM(four)})
	again := ember(t, log, 1, nil)
	if again.takeUp(); len(again.spokenTo) > 0 || again.takingUp() != nil {
		t.Error("once she has answered, a game that's stopped and gone on with asks again")
	}
}

func TestStoppingOnAQuestionTakesInsisting(t *testing.T) {
	answers := waits(t, asking(asksHer), func(use call) []string {
		return []string{use("end_beat", m{"summary": "Done.", "took": 1}), use("end_beat", m{"summary": "Done.", "took": 1})}
	})
	says(t, answers, "they answer first thing in the next", "That was the last scene")
}

// Whoever didn't hear the question is never told what it was.
func TestOnlyWhoeverHeardTheQuestionIsToldOfIt(t *testing.T) {
	table := opened(t, wren, game.Event{Kind: game.Speech, Actor: wrenID, Voice: "the boy", Text: asksHer, To: []string{"Ossara"}, SeenBy: withGM([]string{"ossara", wrenID})})
	table.spokenTo["ossara"], table.spokenTo["lasinne"] = wrenID, wrenID
	happen(t, table, table.stopsOn(game.Event{Kind: game.Beat, Actor: game.GM, SeenBy: []string{game.GM}}, []string{"ossara", "lasinne"}))
	if got := table.leftHanging("ossara"); !strings.Contains(got, asksHer) {
		t.Errorf("Ossara, who was asked, is told %q", got)
	}
	if got := table.leftHanging("lasinne"); got != "" {
		t.Errorf("Lasinne, who heard nothing, is told %q", got)
	}
}

func TestTheQuestionItStopsOnIsKeptThroughAnotherRefusal(t *testing.T) {
	var table *Table
	says(t, waits(t, func(t *Table) { table = t; asking(asksHer)(t) }, func(use call) []string {
		return []string{use("end_beat", m{"summary": "Done."}), use("end_beat", m{"summary": "Done.", "took": -1}), use("end_beat", m{"summary": "Done."})}
	}), "they answer first thing", "Say in took", "That was the last scene")
	if asked, who := table.stoppedOn(table.Log.Events()); asked.Text != asksHer || len(who) != 1 {
		t.Errorf("it stopped on %q, put to %v", asked.Text, who)
	}
}

func TestNobodyIsToldThatAPersonCanBeLeftHanging(t *testing.T) {
	answers := waits(t, func(t *Table) { seating("ossara")(t); asking(asksHer)(t) }, func(use call) []string {
		return []string{use("end_beat", m{"summary": "Done."})}
	})
	if says(t, answers, "a person plays them"); strings.Contains(answers[0], "on purpose") {
		t.Errorf("the GM was told %q", answers[0])
	}
}

func TestASessionDoesntStopOnWhatHasBeenAnswered(t *testing.T) {
	table := opened(t)
	asking("What's your name?")(table)
	happen(t, table, talk("ossara", 1, "drakkenne")...)
	asking("Good night, then.")(table)
	if over := table.stopsOn(game.Event{Kind: game.Beat}, []string{"ossara"}); over.Of != 0 {
		t.Errorf("it's said to have stopped on %q", table.Log.Events()[over.Of-1].Text)
	}
}

func TestWhoeverWasPromisedATurnHasItBeforeTheSessionStops(t *testing.T) {
	table := opened(t)
	table.rounds, table.owed = maxRounds+maxExtra, []string{"lasinne"}
	no := false
	table.questions["lasinne"] = question{handOverTurn{Who: "Lasinne", Prompt: "Now?", Decision: &no}, 0}
	if err := table.passedOver(&turn{who: game.GM}); err == nil {
		t.Error("the last scene can end without a word about her")
	}
	if told := table.gmBriefing(true); !strings.Contains(told, "one last turn") {
		t.Errorf("the GM was told %q", told)
	}
	var went []string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if went = append(went, who); who != game.GM {
			use("pass", m{})
		}
		return nil
	})
	table.Opener, table.life = fake, t.Context()
	if err := table.closeScene(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if len(went) < 2 || went[0] != "Lasinne" || went[1] != game.GM {
		t.Errorf("these had turns: %q", went)
	}
}
