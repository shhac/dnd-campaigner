package table

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestAPromiseIsRememberedUntilSomethingComesOfIt(t *testing.T) {
	var answers []string
	told := map[string][]string{}
	number := regexp.MustCompile(`Promise (\d+), by`)
	fake := newFake(t, func(who string, turn int, now string, use call) error {
		told[who] = append(told[who], now)
		switch {
		case closing(now):
		case who == "Verdakho":
			answers = append(answers,
				use("say", m{"text": "I'll have you home by Tuesday.", "promising": "I'll kill him", "promised_to": []string{"Ossara"}}),
				use("say", m{"text": "I'll have you home by Tuesday.", "promising": "I’ll have you home by Tuesday"}),
				use("say", m{"text": "I'll have you home by Tuesday.", "promising": "I’ll have you home by Tuesday", "promised_to": []string{"Ossara"}}))
		case who != game.GM:
			use("say", m{"text": "I'll carry the lamp, then."})
		case turn == 1:
			use("move", m{"who": []string{"Drakkenne"}, "place": "the loft"})
			use("hand_over", handTo("Verdakho", "Ossara"))
		case turn == 2:
			answers = append(answers,
				use("promise", m{"who": "Ossara", "words": "I'll carry the goat", "to": []string{"Verdakho"}}),
				use("promise", m{"who": "Ossara", "words": "carry the lamp", "to": []string{"Drakkenne"}}),
				use("promise", m{"who": "Ossara", "words": "carry the lamp", "to": []string{"Verdakho"}}),
				use("promise", m{"who": "Ossara", "words": "carry the lamp", "to": []string{"Verdakho"}}))
			use("hand_over", handTo("Ossara", "Drakkenne"))
		default:
			which := number.FindStringSubmatch(now)
			if which == nil {
				t.Fatalf("the GM wasn't reminded:\n%s", now)
			}
			answers = append(answers,
				use("promise_over", m{"which": 1, "how": "kept", "known_to": []string{"Ossara"}}),
				use("promise_over", m{"which": atoi(t, which[1]), "how": "kept", "known_to": []string{"Drakkenne"}}),
				use("promise_over", m{"which": atoi(t, which[1]), "how": "kept", "known_to": []string{"Ossara", "Drakkenne"}}))
			use("end_beat", m{"summary": "Done."})
		}
		return nil
	})
	log := openLog(t)
	table := ember(t, log, 1, fake)
	play(t, table)
	for i, want := range []string{"only words that are in text", "Say who you're promising", "it'll be remembered", "hasn't said that", "can't have heard it", "It'll be remembered", "remembered already", "No promise by that number", "None of them knew", "They'll remember"} {
		if i >= len(answers) || !strings.Contains(answers[i], want) {
			t.Fatalf("answer %d isn't %q: %q", i, want, answers)
		}
	}
	if last := told["Ossara"][1]; !strings.Contains(last, "Verdakho promised you: “I’ll have you home by Tuesday”") || !strings.Contains(last, "You promised Verdakho: “carry the lamp”") {
		t.Errorf("Ossara wasn't reminded:\n%s", last)
	}
	if strings.Contains(strings.Join(told["Drakkenne"], ""), "home by Tuesday") {
		t.Error("somebody who wasn't there was told")
	}
	kept := func(id string) bool {
		return slices.ContainsFunc(table.known(id).Promises, func(p game.Promise) bool { return p.How == game.PromiseKept })
	}
	if !kept("ossara") || kept("verdakho") {
		t.Error("the wrong people know that it was kept")
	}
}

// Before a scene ends, the GM is asked once how somebody who said a lot seems.
func TestTheGMSaysHowPeopleSeem(t *testing.T) {
	var answers []string
	fake := newFake(t, func(who string, turn int, now string, use call) error {
		switch {
		case closing(now):
		case who == "Pell":
			use("say", m{"text": "Evening."})
			use("say", m{"text": "You'll want the back stair."})
		case who != game.GM:
			use("say", m{"text": "Thank you."})
		case turn == 1:
			use("enter", stranger("Pell", "the lamplighter", nil))
			use("introduce", m{"who": "the lamplighter", "known_for": "the lamplighter on this street"})
			use("cue", m{"who": "Pell", "prompt": "They look up."})
			use("hand_over", handTo("Ossara"))
		default:
			answers = append(answers,
				use("end_beat", m{"summary": "Done."}),
				use("introduce", m{"who": "the lamplighter", "seems": "Pell likes you."}),
				use("introduce", m{"who": "the lamplighter", "seems": "Kindly. They held the lamp for you."}),
				use("end_beat", m{"summary": "Done."}))
		}
		return nil
	})
	table := ember(t, openLog(t), 1, fake)
	play(t, table)
	for i, want := range []string{"How does the party find the lamplighter", "don't use the name Pell", "They'll know", "last scene"} {
		if !strings.Contains(answers[i], want) {
			t.Fatalf("answer %d isn't %q: %q", i, want, answers)
		}
	}
	if about := table.known("ossara").About["cast/pell"]; about.Seems != "Kindly. They held the lamp for you." || about.Known != "the lamplighter on this street" {
		t.Errorf("Ossara has %+v", about)
	}
}

func TestAJournalKeepsQuestionsOnlyAboutPeopleMet(t *testing.T) {
	fake := newFake(t, func(who string, turn int, now string, use call) error {
		switch {
		case closing(now) && who == "Ossara":
			use("journal", m{"text": "A long day.", "wondering": []m{{"about": "Verdakho", "what": "Who taught him that?"}, {"about": "Tsveri", "what": "Where is she?"}, {"about": "Ossara", "what": "Who am I?"}}})
		case closing(now) && who != game.GM:
			use("journal", m{"text": "A long day."})
		case closing(now):
			use("note", m{"text": "Fine."})
		case who != game.GM:
			use("say", m{"text": "Come on, then."})
		case turn == 1:
			use("hand_over", handTo("Verdakho", "Ossara"))
		default:
			use("end_beat", m{"summary": "Done."})
		}
		return nil
	})
	table := ember(t, openLog(t), 1, fake)
	play(t, table)
	if got := table.known("ossara").Wondering["ossara"]; !slices.Equal(got, []game.Question{{About: "verdakho", What: "Who taught him that?"}}) {
		t.Errorf("kept %v", got)
	}
	if got := table.known("verdakho").Wondering; len(got) > 0 {
		t.Errorf("somebody else knows of %v", got)
	}
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
