package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// confession is a game in which Ossara keeps trying to tell a secret, with every
// die landing on the same number. It gives back what her tools answered.
func confession(t *testing.T, die int, prepare func(*Table)) (*Table, []string) {
	t.Helper()
	var answers []string
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		switch {
		case closing(heard):
			return nil
		case who == game.GM && turn%2 == 1:
			use("hand_over", handTo("Ossara"))
			return nil
		case who == game.GM:
			use("end_beat", m{"summary": "Done.", "took": 1})
			return nil
		case who != "Ossara":
			use("pass", m{})
			return nil
		}
		if turn == 1 {
			use("keep", m{"name": "The map", "what": "She burnt it.", "why": "They'd never forgive her.", "above_all": "Lasinne, whose it was"})
		}
		answers = append(answers, use("say", m{"text": "I burnt it.", "reveals": []string{"the map"}}))
		answers = append(answers, use("say", m{"text": "I did burn it.", "reveals": []string{"the map"}}))
		use("pass", m{})
		return nil
	})
	table := ember(t, openLog(t), 3, fake)
	table.Roll = func(int) int { return die }
	if prepare != nil {
		prepare(table)
	}
	play(t, table)
	return table, answers
}

func TestASecretIsHardToTellAndGetsEasier(t *testing.T) {
	table, answers := confession(t, 15, nil)
	want := []string{"can't get it out", "already couldn't", "can't get it out", "already couldn't", "Said.", "Said."} // 18, then 16, then 14
	if len(answers) != len(want) {
		t.Fatalf("there were %d answers: %q", len(answers), answers)
	}
	for i := range want {
		if !strings.Contains(answers[i], want[i]) {
			t.Errorf("answer %d was %q, not %q", i, answers[i], want[i])
		}
	}
	spoken := 0
	for _, e := range table.Log.Events() {
		if e.Kind == game.Speech {
			spoken++
		}
		if e.Kind == game.Inner && (len(e.SeenBy) != 1 || e.SeenBy[0] != "ossara") {
			t.Errorf("%v learnt of her private roll", e.SeenBy)
		}
	}
	if rolls := count(table.Log, game.Inner); spoken != 2 || rolls != 3 {
		t.Errorf("%d things were said and there were %d rolls, not 2 and 3: once they know, it isn't hard to say again", spoken, rolls)
	}
	if told := table.secretive("ossara"); !strings.Contains(told, "these have learnt it") || !strings.Contains(told, "Lasinne") {
		t.Errorf("Ossara was reminded %q", told)
	}
	if told := table.secretive("lasinne"); strings.Contains(told, "The map") {
		t.Errorf("Lasinne was reminded %q", told)
	}
}

func TestOnlyWhoeverIsNamedMakesItHarder(t *testing.T) {
	_, answers := confession(t, 18, nil)
	if len(answers) == 0 || answers[0] != "Said." {
		t.Errorf("18 should be just enough: %q", answers)
	}
}

func TestThePersonWatchingCanHaveSomebodyTell(t *testing.T) {
	table, answers := confession(t, 1, func(table *Table) {
		if err := table.arrival(); err != nil {
			t.Fatal(err)
		}
		if err := table.Nudge("ossara", "Tell them about the map."); err != nil {
			t.Fatal(err)
		}
	})
	if len(answers) == 0 || answers[0] != "Said." || count(table.Log, game.Inner) != 0 {
		t.Errorf("she was nudged into telling, but heard %q", answers)
	}
}

// Somebody who isn't known to be there must not be given away by how hard a
// secret is to tell, or by who is said to know it.
func TestASecretDoesntGiveAwayWhoIsListening(t *testing.T) {
	table := ember(t, openLog(t), 1, nil)
	const lurker = "cast/currodze"
	secret := game.Secret{Name: "The map", What: "She burnt it.", Why: "Shame."}
	record := func(e game.Event) {
		t.Helper()
		if _, err := table.Log.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	record(game.Event{Kind: game.Arrival, Who: []string{"ossara", "lasinne"}, Place: "the inn", SeenBy: []string{game.GM, "ossara", "lasinne"}})
	record(game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{lurker}, Name: "Currodze", Voice: "a shadow", Place: "the inn", SeenBy: []string{game.GM, lurker}})
	record(game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"lasinne"}, Place: "the yard", SeenBy: []string{game.GM, "lasinne"}})
	record(game.Event{Kind: game.Kept, Actor: "ossara", Secret: &secret, SeenBy: []string{game.GM, "ossara"}})
	if there := table.noticed("ossara", []string{game.GM, "ossara", lurker}); len(there) != 0 {
		t.Errorf("Ossara knows that %v is there", there)
	}
	record(game.Event{Kind: game.Speech, Actor: "ossara", Text: "I burnt it.", Reveals: []string{"The map"}, SeenBy: []string{game.GM, "ossara", lurker}})
	record(game.Event{Kind: game.Speech, Actor: lurker, Voice: "a shadow", Text: "Boo.", SeenBy: []string{game.GM, "ossara", lurker}})
	if told := table.secretive("ossara"); strings.Contains(told, "shadow") || strings.Contains(told, "Currodze") || !strings.Contains(told, "Lasinne") {
		t.Errorf("Ossara thinks she told only Lasinne, but was reminded %q", told)
	}
	if told := strings.Join(table.secrecy(table.state()), " "); !strings.Contains(told, "(a shadow found out in play)") {
		t.Errorf("the Game Master was told %q", told)
	}
}

func TestAnOwnerIsOnlyToldWhatTheySawFoundOut(t *testing.T) {
	for _, aware := range []bool{false, true} {
		fake := newFake(t, func(who string, turn int, heard string, use call) error {
			switch {
			case closing(heard):
				return nil
			case who != game.GM:
				use("keep", m{"name": "The map", "what": "She burnt it.", "why": "Shame."})
				use("pass", m{})
				return nil
			case turn > 1:
				use("found_out", m{"who": []string{"Lasinne"}, "whose": "Ossara", "secret": "the map", "owner_knows": aware})
				use("end_beat", m{"summary": "Done.", "took": 1})
				return nil
			}
			use("hand_over", handTo("Ossara"))
			return nil
		})
		table := ember(t, openLog(t), 1, fake)
		play(t, table)
		if gm := strings.Join(table.secrecy(table.state()), " "); !strings.Contains(gm, "“The map” (Lasinne") {
			t.Errorf("the Game Master was told %q", gm)
		}
		if told := table.secretive("ossara"); strings.Contains(told, "learnt it: Lasinne") != aware {
			t.Errorf("when it's %v that she saw, Ossara was reminded %q", aware, told)
		}
	}
}
