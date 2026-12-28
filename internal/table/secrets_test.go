package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// confession is a game in which Ossara keeps saying what she shouldn't, each time
// in one of these ways. It gives back what her tools answered.
func confession(t *testing.T, prepare func(*Table), ways ...m) (*Table, []string) {
	t.Helper()
	var answers []string
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		switch {
		case closing(heard):
			return nil
		case who == game.GM && turn == 1:
			use("hand_over", handTo("Ossara"))
			return nil
		case who == game.GM:
			use("end_beat", m{"summary": "Done.", "took": 1})
			return nil
		case who != "Ossara" || turn > 1:
			use("pass", m{})
			return nil
		}
		use("keep", m{"name": "The map", "what": "She burnt it.", "why": "They'd never forgive her.", "above_all": "Lasinne, whose it was"})
		use("torn", m{"over": "Going along with a plan"})
		for _, way := range ways {
			answers = append(answers, use("say", way))
		}
		use("pass", m{})
		return nil
	})
	table := ember(t, openLog(t), 1, fake)
	if prepare != nil {
		prepare(table)
	}
	play(t, table)
	return table, answers
}

func TestTellingASecretIsAChoiceMadeKnowingTheStakes(t *testing.T) {
	bare := m{"text": "I burnt it.", "reveals": []string{"the map"}}
	meant := m{"text": "I burnt it.", "reveals": []string{"the map"}, "moved_by": movedBy[1], "because": "Lasinne took the blame"}
	table, answers := confession(t, nil, m{"text": "What map?", "reveals": []string{}}, meant, bare, meant, bare)
	want := []string{"Said.", "Why you keep it: They'd never forgive her.\nAbove all from: Lasinne, whose it was.\nWho'd hear, and doesn't know: ", "Say in moved_by", "Said.", "Said."}
	for i := range want {
		if i >= len(answers) || !strings.Contains(answers[i], want[i]) {
			t.Fatalf("answer %d should say %q: %q", i, want[i], answers)
		}
	}
	for _, name := range []string{"Lasinne", "Verdakho", "Drakkenne"} {
		if !strings.Contains(answers[1], name) {
			t.Errorf("she wasn't told that %s would hear: %q", name, answers[1])
		}
	}
	spoken := 0
	for _, e := range table.Log.Events() {
		if e.Kind == game.Speech {
			spoken++
		}
		if e.Kind == game.Inner && e.Roll == nil && (len(e.SeenBy) != 1 || e.SeenBy[0] != "ossara" || !strings.Contains(e.Text, "took the blame")) {
			t.Errorf("why she told should be hers alone: %+v", e)
		}
	}
	if spoken != 3 || count(table.Log, game.Inner) != 2 {
		t.Errorf("%d things were said and %d reasons noted, not 3 and 1: once they know, there's nothing to weigh", spoken, count(table.Log, game.Inner)-1)
	}
	if told := table.secretive("ossara"); !strings.Contains(told, "these have learnt it") || !strings.Contains(told, "Lasinne") {
		t.Errorf("Ossara was reminded %q", told)
	}
	if told := table.secretive("lasinne"); strings.Contains(told, "The map") {
		t.Errorf("Lasinne was reminded %q", told)
	}
}

func TestSomebodyIsStoppedOnceForAllThatALineGivesAway(t *testing.T) {
	table := watched(t)
	table.turn = &turn{who: "ossara"}
	for _, name := range []string{"The map", "The debt"} {
		if _, err := table.keep("ossara", keepArgs{Name: name, What: "She burnt " + name + ".", Why: "They'd never forgive her."}); err != nil {
			t.Fatal(err)
		}
	}
	both := telling{Reveals: []string{"The map", "The debt"}}
	heard := table.hears("ossara", nil)
	_, err := table.letSlip(table.turn, "ossara", both, heard)
	if err == nil || !strings.Contains(err.Error(), "burnt The map") || !strings.Contains(err.Error(), "burnt The debt") || !strings.Contains(err.Error(), "say why in moved_by") {
		t.Fatalf("she was told %v", err)
	}
	both.MovedBy, both.Because = movedBy[0], "They'll need to know"
	if _, err := table.letSlip(table.turn, "ossara", both, heard); err != nil {
		t.Errorf("she'd said why, and was stopped again: %v", err)
	}
	if count(table.Log, game.Inner) != 2 {
		t.Errorf("%d reasons were noted", count(table.Log, game.Inner))
	}
}

func TestThePersonWatchingCanHaveSomebodyTell(t *testing.T) {
	_, answers := confession(t, func(table *Table) {
		if err := table.arrival(); err != nil {
			t.Fatal(err)
		}
		if err := table.Nudge("ossara", "Tell them about the map."); err != nil {
			t.Fatal(err)
		}
	}, m{"text": "I burnt it.", "reveals": []string{"the map"}})
	if len(answers) == 0 || answers[0] != "Said." {
		t.Errorf("she was nudged into telling, but heard %q", answers)
	}
}

func TestSomebodyOutsideThePartyRollsToTell(t *testing.T) {
	for _, c := range []struct {
		die     int
		tightly string
		won     bool
		want    string
	}{
		{11, earned, false, "think better of it"}, {12, earned, false, "Said."},
		{17, never, false, "think better of it"}, {18, never, false, "Said."},
		{1, never, true, "Said."},
	} {
		var answers []string
		fake := newFake(t, func(who string, turn int, heard string, use call) error {
			switch {
			case closing(heard):
				return nil
			case who == "Currodze":
				for range 2 {
					answers = append(answers, use("say", m{"text": "It was the clerk.", "gives_away": "who did it", "how_tightly": c.tightly}))
				}
				use("pass", m{})
				return nil
			case who != game.GM:
				use("pass", m{})
				return nil
			case turn == 1:
				use("enter", m{"who": "Currodze", "as": "the woman at the crates"})
				if got := use("cue", m{"who": "Currodze", "prompt": "They've asked who did it.", "won_over": c.won}); strings.Contains(got, "Telling") {
					t.Errorf("the Game Master was told of a private roll: %q", got)
				}
				use("hand_over", handTo("Ossara"))
				return nil
			}
			use("end_beat", m{"summary": "Done.", "took": 1})
			return nil
		})
		table := ember(t, openLog(t), 1, fake)
		table.Roll = func(int) int { return c.die }
		play(t, table)
		if len(answers) != 2 || !strings.Contains(answers[0], c.want) {
			t.Errorf("%+v: heard %q", c, answers)
		}
		if rolls := count(table.Log, game.Inner); (rolls == 0) != c.won || rolls > 1 {
			t.Errorf("%+v: rolled %d times, and a second try in one scene shouldn't", c, rolls)
		}
	}
}

// Somebody brought in to tell the party something isn't stopped from telling it,
// and is as careful as anybody about the rest.
func TestWhatSomebodyCameToTellNeedsNoRoll(t *testing.T) {
	for _, c := range []struct {
		tells, cued, tightly, want string
	}{
		{"who did it", "", came, "Said."},
		{"who did it", "", earned, "think better of it"},
		{"", "", came, "think better of it"},
		{"", "who did it", came, "Said."},
		{"who did it", "who did it, and when", came, "Said."},
		{"", "who did it", earned, "think better of it"},
	} {
		var answer, heardFirst string
		fake := newFake(t, func(who string, turn int, heard string, use call) error {
			switch {
			case closing(heard):
				return nil
			case who == "Currodze":
				heardFirst = heard
				answer = use("say", m{"text": "It was the clerk.", "gives_away": "who did it", "how_tightly": c.tightly})
				use("pass", m{})
				return nil
			case who != game.GM:
				use("pass", m{})
				return nil
			case turn == 1:
				use("enter", m{"who": "Currodze", "as": "the woman at the crates", "here_to_tell": c.tells})
				use("enter", m{"who": "Currodze", "as": "the woman with the crowbar"})
				use("cue", m{"who": "Currodze", "prompt": "They're waiting.", "here_to_tell": c.cued})
				use("hand_over", handTo("Ossara"))
				return nil
			}
			use("end_beat", m{"summary": "Done.", "took": 1})
			return nil
		})
		table := ember(t, openLog(t), 1, fake)
		table.Roll = func(int) int { return 1 }
		play(t, table)
		if !strings.Contains(answer, c.want) {
			t.Errorf("%+v: heard %q", c, answer)
		}
		if told := strings.Contains(fake.given["Currodze"].String(), "came here to tell them, once and no more: who did it."); told != (c.tells != "") || strings.Contains(heardFirst, "come here to tell them") {
			t.Errorf("%+v: was told that they'd come to say it: %v, and then %q", c, told, heardFirst)
		}
		if told := strings.Contains(heardFirst, "could tell them now: who did it. You know that, and you decide"); told != (c.cued != "" && c.tells == "") {
			t.Errorf("%+v: was told that it's their moment: %v", c, told)
		}
		if told := strings.Contains(heardFirst, "your moment to tell them what you came here to."); told != (c.cued != "" && c.tells != "") {
			t.Errorf("%+v: was told only that it's time: %v", c, told)
		}
	}
}

func TestTheSameNewsInOtherWordsIsTheSame(t *testing.T) {
	const debt = "You never signed it. It's your brother's debt, and he's dead."
	for other, want := range map[string]bool{
		debt: true,
		"It's your brother's debt, he's dead, and you never signed it at all.": true,
		"The mill has burned down.":                                   false,
		"Your brother is alive, and he's at the mill with the sheep.": false,
		"": false,
	} {
		if sameNews(debt, other) != want || sameNews(other, debt) != want {
			t.Errorf("%q: want %v", other, want)
		}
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

func TestSecretsAreToldInFullOnlyWhenSomethingHasChanged(t *testing.T) {
	table := opened(t)
	keeps := func(name string) game.Event {
		return game.Event{Kind: game.Kept, Actor: "ossara", Secret: &game.Secret{Name: name, What: "She burnt it.", Why: "They'd never forgive her."}, SeenBy: []string{game.GM, "ossara"}}
	}
	happen(t, table, keeps("The map"))
	full, again := table.secretive("ossara"), table.secretive("ossara")
	if !strings.Contains(full, "never forgive her") || strings.Contains(again, "never forgive her") || !strings.Contains(again, "“The map”") {
		t.Errorf("told %q, then %q", full, again)
	}
	happen(t, table, keeps("The key"))
	if told := table.secretive("ossara"); !strings.Contains(told, "never forgive her") {
		t.Errorf("with a new one, told %q", told)
	}
	table.leave()
	if told := table.secretive("ossara"); !strings.Contains(told, "never forgive her") {
		t.Errorf("a new conversation was told %q", told)
	}
}

// Told every turn what they've come to say, somebody says it every turn.
func TestWhatSomebodyCameToTellIsToldOnce(t *testing.T) {
	const id = "cast/currodze"
	comes := func(tells string) game.Event {
		return game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{id}, Name: "Currodze", Voice: "a shadow", Tells: tells, Place: game.OpeningPlace, SeenBy: []string{game.GM, id}}
	}
	table := opened(t, comes("The mill is on fire."))
	if told := table.secretive(id); told != "" || !strings.Contains(table.asThingsStand(id), "The mill is on fire.") {
		t.Errorf("before their conversation begins, which has it, they're told %q", told)
	}
	table.chairs[id] = &chair{id: id, seat: person{table, id}}
	if told := table.secretive(id); told != "" {
		t.Errorf("told again: %q", told)
	}
	happen(t, table, comes("The fire is out."))
	if told := table.secretive(id); !strings.Contains(told, "The fire is out.") {
		t.Errorf("told nothing of what's new: %q", told)
	}
	if told := table.secretive(id); told != "" {
		t.Errorf("told that again: %q", told)
	}
}

// Somebody who has already said why isn't asked again, unless it would reach the very
// person they're keeping it from.
func TestSomebodyWhoSaysWhyIsntStopped(t *testing.T) {
	for above, stopped := range map[string]bool{"": false, "Lasinne, whose it was": true, "Tsveri, who'd laugh": false} {
		table := opened(t, game.Event{Kind: game.Kept, Actor: "ossara", Secret: &game.Secret{Name: "The map", What: "She burnt it.", Why: "Shame.", Above: above}, SeenBy: []string{game.GM, "ossara"}})
		now := &turn{who: "ossara"}
		line := telling{Reveals: []string{"The map"}, MovedBy: movedBy[1], Because: "They took the blame"}
		if _, err := table.letSlip(now, "ossara", line, withGM(four)); (err != nil) != stopped {
			t.Errorf("kept above all from %q: %v", above, err)
		}
		if _, err := table.letSlip(now, "ossara", line, withGM(four)); err != nil {
			t.Errorf("kept above all from %q, and stopped twice: %v", above, err)
		}
	}
}

// Somebody told that the one thing they're hiding is no secret has nothing left to
// hold out for.
func TestWhatSomebodyCouldTellIsTheirsToDecide(t *testing.T) {
	const what = "who poisoned the well"
	if told := couldTell(what); !strings.Contains(told, "you decide whether") || !strings.Contains(told, "put them off or lie") || strings.Contains(told, "no secret") {
		t.Errorf("told %q", told)
	}
	if told := cameFor(what); !strings.Contains(told, "How you say it, and when, is up to you") || strings.Contains(told, "no secret") {
		t.Errorf("somebody who came to say it was told %q", told)
	}
}
