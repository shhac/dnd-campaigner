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
	const early = "Ossara has just been spoken to by Drakkenne"
	spoken := func(t *Table) { t.spokenTo["ossara"] = "drakkenne" }
	says(t, waits(t, spoken, func(use call) []string {
		return []string{use("move", m{"who": []string{"Drakkenne"}, "place": "the mill"}), use("move", m{"who": []string{"Drakkenne"}, "place": "the mill"}), use("move", m{"who": []string{"Drakkenne"}, "place": "the mill"})}
	}), early, "Where Drakkenne goes is up to them", "now at the mill")
	says(t, waits(t, spoken, func(use call) []string {
		return []string{use("move", m{"who": []string{"Drakkenne", "Ossara"}, "place": "the mill", "why": "The ground gives way.", "taken": true})}
	}), "now at the mill")
	says(t, waits(t, spoken, func(use call) []string {
		return []string{use("rest", m{"who": []string{"Drakkenne", "Ossara"}})}
	}), early)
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
		table.spokenTo["ossara"] = id
		return []string{use("exit", m{"who": "the hatter"}), use("exit", m{"who": "the hatter"})}
	})
	says(t, answers, "Ossara has just been spoken to by the hatter", "out of play")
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
