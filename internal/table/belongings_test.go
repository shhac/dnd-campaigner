package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func now(log *game.Log) game.State { return game.Replay(log.Events()) }

func money(t *testing.T, log *game.Log, id string) int {
	t.Helper()
	c, _ := straightIn(t).Character(id)
	return c.Purse(now(log))["silver mark"]
}

func TestMoneyIsCounted(t *testing.T) {
	var answers []string
	log, told := spending{until: 3, does: func(turn int, use call) {
		if turn == 1 {
			answers = append(answers, use("give", m{"what": "a gold crown and 2 silver marks", "to": "Lasinne"}),
				use("give", m{"what": "99 silver marks", "to": "Lasinne"}),
				use("give", m{"what": "99 silver marks", "to": "Lasinne"}),
				use("give", m{"what": "3 silver marks", "to": "Mardvex"}),
				use("give", m{"what": "3 silver marks"}))
		}
	}, gm: on(2, func(use call) {
		use("change_hands", m{"what": "5 silver marks", "into": "Ossara", "to": []string{"everyone"}})
	})}.play(t)
	if left := money(t, log, "ossara"); left != 28-12-3+5 {
		t.Errorf("Ossara has %d marks", left)
	}
	for i, want := range []string{"Ossara has 1 gold crown, 6 silver marks now", "hasn't that much", "hasn't that much", "nobody called Mardvex", "1 gold crown, 3 silver marks now"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, without %q", i, answers[i], want)
		}
	}
	if all := strings.Join(told["Ossara"], "\n"); !strings.Contains(all, "besides what's on your sheet: 1 gold crown, 8 silver marks") {
		t.Errorf("Ossara wasn't told what she has: %s", all)
	}
}

func TestThingsAreKeptTrackOf(t *testing.T) {
	var answers []string
	log, _ := spending{until: 4, does: func(turn int, use call) {
		if turn == 1 {
			answers = append(answers, use("give", m{"what": "the brass key", "to": "Lasinne"}))
		}
		if turn == 3 {
			answers = append(answers, use("give", m{"what": "a key", "to": "Lasinne"}), use("give", m{"what": "brass key", "to": "Lasinne"}), use("give", m{"what": "brass key", "to": "Lasinne"}))
		}
	}, gm: on(2, func(use call) {
		use("change_hands", m{"what": "a brass key", "into": "Ossara", "notes": "You know the maker.", "to": []string{"everyone"}})
	})}.play(t)
	if !strings.Contains(answers[0], "has no brass key") || strings.Contains(answers[1], "no key") || !strings.Contains(answers[2], "has no brass key") || !strings.Contains(answers[3], "has no brass key") {
		t.Errorf("Ossara was told %q", answers)
	}
	s := now(log)
	if got, ok := s.Holds("lasinne", "key"); !ok || got.Notes != "" {
		t.Errorf("Lasinne has %+v, and what Ossara could tell about it is hers", got)
	}
	if _, still := s.Holds("ossara", "key"); still {
		t.Error("Ossara gave the key away and has it")
	}
}

func TestWhoeverIsRobbedFindsOutWhenTheyReachForIt(t *testing.T) {
	var answers []string
	robbed := false
	log, told := spending{until: 6, does: func(_ int, use call) {
		use("say", m{"text": "Well."})
		if robbed {
			answers = append(answers, use("give", m{"what": "the brass key", "to": "Lasinne"}), use("give", m{"what": "9 silver marks", "to": "Lasinne"}))
		}
	}, gm: func(turn int, use call) {
		switch turn {
		case 2:
			use("change_hands", m{"what": "the brass key", "into": "Ossara", "to": []string{"everyone"}})
		case 3:
			use("change_hands", m{"what": "the brass key", "from": "Ossara", "into": "Lasinne", "to": []string{"Lasinne"}})
			use("change_hands", m{"what": "25 silver marks", "from": "Ossara", "into": "Lasinne", "to": []string{"Lasinne"}})
			robbed = true
		}
	}}.play(t)
	if len(answers) < 4 {
		t.Fatalf("Ossara only tried %d times", len(answers)/2)
	}
	for i, want := range []string{"finds the brass key gone", "finds money gone", "has no brass key", "hasn't that much"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, without %q", i, answers[i], want)
		}
	}
	still, all := 0, strings.Join(told["Ossara"], "\n")
	for _, words := range told["Ossara"] {
		if strings.Contains(words, "besides what's on your sheet: brass key.") {
			still++
		}
	}
	if still < 2 || strings.Contains(all, "from you, to Lasinne") {
		t.Errorf("Ossara was told: %s", all)
	}
	if left := money(t, log, "ossara"); left != 3 {
		t.Errorf("Ossara has %d marks", left)
	}
	for _, e := range log.Events() {
		if e.Kind == game.Hand && e.Exchange.Missed && e.Witnessed("lasinne") {
			t.Error("Lasinne saw that Ossara knows")
		}
	}
}

func TestSomebodyRobbedCanStillSpendWhatTheyHaveLeft(t *testing.T) {
	var answers []string
	log, _ := spending{until: 3, does: func(turn int, use call) {
		if turn == 1 {
			use("say", m{"text": "Well."})
			return
		}
		if len(answers) == 0 {
			answers = append(answers, use("give", m{"what": "2 silver marks", "to": "Lasinne"}), use("give", m{"what": "flint and steel", "to": "Lasinne"}))
		}
	}, gm: on(2, func(use call) {
		use("change_hands", m{"what": "20 silver marks", "from": "Ossara", "into": "Lasinne", "to": []string{"Lasinne"}})
	})}.play(t)
	if len(answers) != 2 || strings.Contains(strings.Join(answers, " "), "gone") {
		t.Errorf("Ossara was told %q", answers)
	}
	if left := money(t, log, "ossara"); left != 28-20-2 {
		t.Errorf("Ossara has %d marks", left)
	}
	if _, has := now(log).Holds("lasinne", "flint and steel"); !has {
		t.Error("Lasinne wasn't given what Ossara has had all along")
	}
}

func TestSomethingSmallCanBeGivenThoughNobodyWroteItDown(t *testing.T) {
	var answers []string
	log, told := spending{until: 3, does: func(turn int, use call) {
		if turn == 1 {
			for range 3 {
				answers = append(answers, use("give", m{"what": "a horn button", "to": "Lasinne"}))
			}
		}
		if turn == 2 {
			for range 2 {
				answers = append(answers, use("give", m{"what": "the button", "to": "Lasinne"}))
			}
		}
	}}.play(t)
	for i, want := range []string{"has no horn button", "gives Lasinne the horn button", "has no horn button", "has no button", "has no button"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, without %q", i, answers[i], want)
		}
	}
	if _, has := now(log).Holds("lasinne", "button"); !has {
		t.Error("Lasinne wasn't given it")
	}
	if all := strings.Join(told[game.GM], "\n"); !strings.Contains(all, "Nobody had written down") {
		t.Errorf("the GM wasn't told: %s", all)
	}
	table := ember(t, log, 1, nil)
	for _, e := range log.Events() {
		if e.Kind == game.Hand && strings.Contains(table.tell("lasinne", e), "written down") {
			t.Error("Lasinne was told that nobody had known of it")
		}
	}
}
