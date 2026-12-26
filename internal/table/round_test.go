package table

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// chatter is a game in which Drakkenne and Lasinne never stop talking to each
// other, and Ossara and Verdakho never have anything to say. It returns the
// order of turns, and what each was told.
func chatter(t *testing.T, whisper bool, next []string, gm func(turn int, use call)) (order, told []string) {
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		if closing(heard) {
			return nil
		}
		order, told = append(order, who), append(told, heard)
		if who == game.GM {
			gm(turn, use)
			if turn > 3 {
				use("end_beat", m{"summary": "Done."})
			}
			use("hand_over", handTo(next...))
			return nil
		}
		other, talks := map[string]string{"Drakkenne": "Lasinne", "Lasinne": "Drakkenne"}[who]
		if !talks {
			use("pass", m{})
			return nil
		}
		say := m{"text": "And you, " + other + "?"}
		if whisper {
			say["to"] = []string{other}
		}
		use("say", say)
		return nil
	})
	play(t, ember(t, openLog(t), 1, fake))
	return order, told
}

func TestAConversationLetsTheOthersIn(t *testing.T) {
	for _, whisper := range []bool{false, true} {
		order, told := chatter(t, whisper, []string{"Drakkenne", "Verdakho"}, nothing)
		want := []string{
			game.GM, "Drakkenne", "Lasinne", "Drakkenne", "Lasinne", "Ossara", // four turns of talk, and then whoever has been silent
			game.GM, "Drakkenne", "Lasinne", "Verdakho", "Drakkenne", "Lasinne", game.GM, // a reply comes first, and only one cuts in, so they aren't broken up again
		}
		if len(order) < len(want) || !slices.Equal(order[:len(want)], want) {
			t.Fatalf("whispering %v: %v", whisper, order)
		}
		if !strings.Contains(told[5], "cut in") || strings.Contains(told[5], "And you, Lasinne") != !whisper {
			t.Errorf("whispering %v: Ossara was told %q", whisper, told[5])
		}
		if strings.Contains(told[9], "cut in") {
			t.Errorf("Verdakho was handed the turn, so shouldn't have been offered one: %q", told[9])
		}
		if !strings.Contains(told[6], "is waiting on: Drakkenne.") || !strings.Contains(told[6], "after whoever you hand over to: Verdakho.") {
			t.Errorf("the GM was told %q", told[6])
		}
	}
}

func TestOnlySomebodyWhoIsThereCutsIn(t *testing.T) {
	order, _ := chatter(t, false, []string{"Drakkenne"}, func(turn int, use call) {
		if turn == 1 {
			use("move", m{"who": []string{"Ossara", "Verdakho"}, "place": "the yard"})
		}
	})
	if want := []string{game.GM, "Drakkenne", "Lasinne", "Drakkenne", "Lasinne", game.GM}; !slices.Equal(order[:6], want) {
		t.Errorf("%v", order)
	}
}

func TestTheGMIsNeverKeptOutOfAConversation(t *testing.T) {
	order, _ := chatter(t, false, []string{"Drakkenne"}, nothing)
	since := 0
	for _, who := range order {
		if since++; who == game.GM {
			since = 0
		}
		if since > maxSilent+1 {
			t.Fatalf("the GM waited %d turns: %v", since, order)
		}
	}
}

func TestWhoGoesNext(t *testing.T) {
	o := lineup{queue: []string{"a", "b", "c"}, turns: map[string]int{}}
	take := func(want, told string) {
		t.Helper()
		if id, extra := o.next(); id != want || extra != told {
			t.Fatalf("%s went, told %q. Want %s, told %q", id, extra, want, told)
		}
	}
	take("a", "")
	if !o.follow([]string{"c"}) {
		t.Error("c couldn't answer")
	}
	take("c", "")
	o.letIn("d")
	take("d", cutIn)
	o.follow([]string{"c"})
	take("c", "")
	if o.follow([]string{"c"}) {
		t.Error("c answered with no turns left")
	}
	o.letIn("b")
	take("b", "") // it was their turn anyway
	if len(o.queue) != 0 || o.cuts != 2 {
		t.Errorf("%+v", o)
	}
}

func TestSomebodyAskedForWhoCannotActDoesNotHoldUpTheGM(t *testing.T) {
	var order []string
	var table *Table
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		order = append(order, who)
		if who != game.GM {
			return table.Ask("ossara")
		}
		if turn == 1 {
			use("condition", m{"who": "Ossara", "condition": "asleep", "until": "dawn"})
		}
		if turn == 2 {
			use("end_beat", m{"summary": "Done."})
		}
		use("hand_over", handTo("Drakkenne"))
		return nil
	})
	table = ember(t, openLog(t), 1, fake)
	if err := table.Ask("ossara"); err != nil {
		t.Fatal(err)
	}
	play(t, table)
	if slices.Contains(order, "Ossara") {
		t.Errorf("Ossara played while asleep: %v", order)
	}
}

func TestAQuestionIsPutWhenTheTurnToAnswerItComes(t *testing.T) {
	var table *Table
	briefed := ""
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == game.GM && turn == 1:
			use("hand_over", m{"turns": []m{
				{"who": "Drakkenne", "prompt": "Do you drink?", "decision": false},
				{"who": "Ossara", "prompt": "Do you go?", "decision": true, "plan": "going out"},
				{"who": "Verdakho", "prompt": "Do you hide?", "decision": false},
			}})
		case who == game.GM:
			briefed = told
			use("no_roll", m{"who": "Ossara", "why": "Nobody's looking."})
			use("end_beat", m{"summary": "Done."})
		case who == "Drakkenne":
			use("say", m{"text": "Cheers."})
		}
		return nil
	})
	log := openLog(t)
	table = ember(t, log, 1, fake)
	takenBy(table, "ossara", func(journal bool, use call) {
		if !journal {
			use("try", m{"skill": "stealth", "doing": "Ossara slips out."})
			return
		}
		use("pass", m{})
	})
	if err := table.Sit("ossara"); err != nil {
		t.Fatal(err)
	}
	play(t, table)
	var got []string
	for _, e := range log.Events() {
		switch e.Kind {
		case game.Prompt, game.Speech, game.Attempt, game.Inner:
			got = append(got, e.Text)
		}
	}
	// A person's attempt is settled before anybody else goes, and they aren't told
	// how willing they are.
	if want := []string{"Do you drink?", "Cheers.", "Do you go?", "Ossara slips out."}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if !strings.Contains(briefed, "Verdakho will hear what you asked when that turn comes: “Do you hide?”") {
		t.Errorf("the GM was told %q", briefed)
	}
}

func TestNobodyGoesTwiceWhileAnAttemptIsUnsettled(t *testing.T) {
	var order []string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		order = append(order, who)
		switch who {
		case game.GM:
			if turn > 1 {
				use("no_roll", m{"who": "Drakkenne", "why": "It's a step."})
				use("end_beat", m{"summary": "Done."})
				return nil
			}
			use("hand_over", handTo("Drakkenne", "Lasinne"))
		case "Drakkenne":
			use("say", m{"text": "Catch me, Lasinne!"})
			use("try", m{"skill": "acrobatics", "doing": "Drakkenne jumps."})
		default:
			use("say", m{"text": "No, Drakkenne!"})
		}
		return nil
	})
	play(t, ember(t, openLog(t), 1, fake))
	if want := []string{game.GM, "Drakkenne", "Lasinne", game.GM}; !slices.Equal(order, want) {
		t.Errorf("%v", order)
	}
}

func TestSomebodySpokenToGetsTheChanceToAnswer(t *testing.T) {
	var answers []string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == "Currodze":
			use("say", m{"text": "Where's your cap, Ossara?"})
		case who == game.GM && turn == 1:
			use("enter", m{"who": "Currodze", "as": "the hatter", "known_for": "a hatter", "here_because": "looking for a cap"})
			use("describe", m{"place": game.OpeningPlace, "what": "A square."})
			use("aim", m{"what": "Get by."})
			use("cue", m{"who": "Currodze", "prompt": "They're bareheaded."})
			answers = append(answers, use("cue", m{"who": "Currodze", "prompt": "And you've a present."}))
			use("hand_over", handTo("Ossara"))
		case who == game.GM && turn == 2:
			answers = append(answers, use("cue", m{"who": "Currodze", "prompt": "Ask again."}))
			answers = append(answers, use("pass_time", m{"minutes": 5}), use("pass_time", m{"minutes": 5}))
			use("hand_over", handTo("Drakkenne"))
		case who == game.GM:
			use("introduce", m{"who": "the hatter", "seems": "Curt. They keep asking after caps."})
			answers = append(answers, use("end_beat", m{"summary": "Done.", "took": 1}))
		case who == "Ossara":
			use("pass", m{}) // which is an answer of a kind
		case who == "Drakkenne":
			use("say", m{"text": "What do you make of that, Verdakho?"})
		default:
			use("say", m{"text": "Nothing much."})
		}
		return nil
	})
	fake.careful = true
	table := ember(t, openLog(t), 1, fake)
	play(t, table)
	for i, want := range []string{"Ossara has just been asked something by the hatter", "Where's your cap", "Ossara has just been asked something", "5 minutes later", "last scene"} {
		if i >= len(answers) || !strings.Contains(answers[i], want) {
			t.Fatalf("answer %d should say %q: %q", i, want, answers)
		}
	}
}

func TestAPersonWhoTriesALotDoesNotUseTheSceneUp(t *testing.T) {
	var table *Table
	longest, tried := 0, 0
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if who != game.GM || closing(told) {
			return nil
		}
		longest = max(longest, table.rounds)
		if turn > 1 {
			use("no_roll", m{"who": "Ossara", "why": "It's easy."})
		}
		if turn > 4 {
			use("end_beat", m{"summary": "Done."})
			return nil
		}
		use("hand_over", handTo("Ossara", "Drakkenne"))
		return nil
	})
	table = ember(t, openLog(t), 1, fake)
	takenBy(table, "ossara", func(journal bool, use call) {
		if journal {
			use("pass", m{})
			return
		}
		tried++
		use("try", m{"skill": "stealth", "doing": "Ossara slips out.", "hidden": tried < 3})
	})
	if err := table.Sit("ossara"); err != nil {
		t.Fatal(err)
	}
	play(t, table)
	if tried != 4 || longest > 1 {
		t.Errorf("after %d tries the scene had gone %d rounds", tried, longest)
	}
}

func TestAQuestionIsPutOnlyOnce(t *testing.T) {
	briefed := ""
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == game.GM && turn == 1:
			use("hand_over", m{"turns": []m{
				{"who": "Drakkenne", "prompt": "Do you drink?", "decision": false},
				{"who": "Ossara", "prompt": "Do you go?", "decision": false},
				{"who": "Verdakho", "prompt": "Do you hide?", "decision": false},
			}})
		case who == game.GM && turn == 2:
			briefed = told
			use("no_roll", m{"who": "Ossara", "why": "Nobody's looking."})
			use("hand_over", m{"turns": []m{{"who": "Drakkenne", "prompt": "And now?", "decision": false}}})
		case who == game.GM:
			use("end_beat", m{"summary": "Done."})
		case who == "Drakkenne" && turn == 1:
			use("say", m{"text": "Cheers, Lasinne."})
		case who == "Lasinne" && turn == 1:
			use("say", m{"text": "And you, Drakkenne."})
		case who == "Ossara" && turn == 1:
			use("say", m{"text": "Stay there, Lasinne."})
			use("try", m{"skill": "stealth", "doing": "Ossara slips out.", "hidden": true})
		default:
			use("pass", m{})
		}
		return nil
	})
	log := openLog(t)
	play(t, ember(t, log, 1, fake))
	var asked []string
	for _, e := range log.Events() {
		if e.Kind == game.Prompt {
			asked = append(asked, e.Text)
		}
	}
	if want := []string{"Do you drink?", "Do you go?", "And now?", "Do you hide?"}; !slices.Equal(asked, want) {
		t.Errorf("%q", asked)
	}
	if fake.turns["Verdakho"] < 1 || !strings.Contains(briefed, "Verdakho will hear what you asked when that turn comes: “Do you hide?”") || !strings.Contains(briefed, "whoever you hand over to: Lasinne, Verdakho.") {
		t.Errorf("Verdakho had %d turns, and the GM was told %q", fake.turns["Verdakho"], briefed)
	}
}

func TestAQuestionIsHeardEvenIfItsSceneRunsOut(t *testing.T) {
	asked := ""
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if who == game.GM && !closing(told) {
			h := hand("Ossara", false)
			h["prompt"] = fmt.Sprintf("What about number %d?", turn)
			use("hand_over", m{"turns": []m{h}})
			if strings.Contains(told, "This scene has run long") && asked == "" {
				asked = fmt.Sprintf("number %d?", turn)
			}
		}
		if who == "Ossara" && !closing(told) {
			use("act", m{"text": "Ossara shrugs."})
		}
		return nil
	})
	play(t, ember(t, openLog(t), 2, fake))
	if asked == "" || !strings.Contains(fake.given["Ossara"].String(), asked) {
		t.Errorf("Ossara never heard %q", asked)
	}
}

func TestALongSceneThatTheGMEndsIsClosedOnce(t *testing.T) {
	ended := false
	fake := newFake(t, func(who string, _ int, told string, use call) error {
		if who != game.GM || closing(told) {
			return nil
		}
		if strings.Contains(told, "This scene has run long") && !ended {
			ended = true
			use("end_beat", m{"summary": "They leave."})
		}
		use("hand_over", handTo("Ossara"))
		return nil
	})
	log := openLog(t)
	play(t, ember(t, log, 2, fake))
	var ends []int
	for i, e := range log.Events() {
		if e.Kind == game.Beat {
			ends = append(ends, i)
		}
	}
	if len(ends) != 2 || log.Events()[ends[0]].Text != "They leave." {
		t.Fatalf("scenes ended at %v", ends)
	}
	if !slices.ContainsFunc(log.Events()[ends[0]:ends[1]], func(e game.Event) bool { return e.Kind == game.Prompt }) {
		t.Error("the next scene ended before anybody had a turn in it")
	}
}

// Whoever still had a turn coming has it in the scene it was for.
func TestNobodyIsOwedATurnFromAnotherScene(t *testing.T) {
	table := watched(t)
	table.owed = []string{"lasinne"}
	if got := table.owing([]string{"ossara"}); !slices.Equal(got, []string{"ossara", "lasinne"}) {
		t.Errorf("in the same scene: %v", got)
	}
	table.sceneOver()
	if got := table.owing([]string{"ossara"}); !slices.Equal(got, []string{"ossara"}) {
		t.Errorf("in the next: %v", got)
	}
}
