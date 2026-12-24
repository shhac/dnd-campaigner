package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestAnIntroductionIsNotRepeatedWordForWord(t *testing.T) {
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		if closing(heard) || who != game.GM || turn > 1 {
			return nil
		}
		same := m{"who": "the tall man", "known_for": "a stranger", "here_because": "looking at the well"}
		use("enter", m{"who": "Mardvex", "as": "the tall man", "brief": "You're the thief.", "known_for": "a stranger", "here_because": "looking at the well", "place": game.OpeningPlace})
		use("introduce", same)
		use("introduce", m{"who": "the tall man", "known_for": "a stranger", "here_because": "running away"})
		use("introduce", same)
		use("hand_over", handTo("Ossara"))
		use("end_beat", m{"summary": "Done.", "took": 1})
		return nil
	})
	log := openLog(t)
	play(t, ember(t, log, 1, fake))
	var why []string
	for _, e := range log.Events() {
		if e.Kind == game.Introduced && game.Outside(e.Who[0]) {
			why = append(why, e.Here)
		}
	}
	if want := []string{"looking at the well", "running away", "looking at the well"}; !slices.Equal(why, want) {
		t.Errorf("%q", why)
	}
}

func TestNobodyIsLeftToWonderWhoSomebodyIsOrWhatTheyreDoing(t *testing.T) {
	var answers []string
	told := ""
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		try := func(tool string, a m) { answers = append(answers, use(tool, a)) }
		switch {
		case closing(heard):
			return nil
		case who == "Ossara":
			told = heard
			use("pass", m{})
			return nil
		case who != game.GM:
			use("pass", m{})
			return nil
		case turn > 2:
			use("end_beat", m{"summary": "Done.", "took": 1})
			return nil
		case turn == 2:
			use("end_beat", m{"summary": "Done.", "took": 1})
			try("hand_over", handTo("Ossara"))
			use("aim", m{"what": "Get out alive."})
			try("cue", m{"who": "Mardvex", "prompt": "They've seen you."})
			use("narrate", m{"text": "It's an hour later.", "to": []string{"everyone"}})
			try("hand_over", handTo("Ossara"))
			return nil
		}
		use("describe", m{"place": game.OpeningPlace, "what": "A square with a well."})
		try("hand_over", handTo("Ossara"))
		use("aim", m{"what": "Find the thief before dark."})
		use("enter", m{"who": "Mardvex", "as": "the tall man", "brief": "You're the thief."})
		try("cue", m{"who": "Mardvex", "prompt": "They've seen you."})
		try("introduce", m{"who": "the tall man", "known_for": "Mardvex, a thief"})
		try("introduce", m{"who": "the tall man", "here_because": "looking at the well"})
		try("introduce", m{"who": "the tall man", "known_for": "a stranger", "here_because": "looking at the well"})
		try("cue", m{"who": "Mardvex", "prompt": "They've seen you."})
		try("hand_over", handTo("Ossara"))
		return nil
	})
	fake.careful = true
	log := openLog(t)
	play(t, ember(t, log, 2, fake))
	for i, want := range []string{"what Ossara would be trying to do", `who "the tall man" is`, "don't use the name Mardvex", "Say in known_for", "They'll know", "lets the moment go by", "Over to", "even if it's the same", "hasn't opened yet", "Over to"} {
		if i >= len(answers) || !strings.Contains(answers[i], want) {
			t.Fatalf("answer %d should say %q: %q", i, want, answers)
		}
	}
	if !strings.Contains(told, "how you deal with it is up to you: Get out alive.") {
		t.Errorf("Ossara was told %q", told)
	}
	for _, e := range log.Events() {
		if e.Kind == game.Introduced && (e.Witnessed(e.Who[0]) || !e.Witnessed("ossara")) {
			t.Errorf("an introduction is for everyone else there: %+v", e)
		}
	}
}
