package table

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestEveryModelIsAskedWhatItWasLikeOnceTheSessionIsSaved(t *testing.T) {
	fake := newFake(t, around("Ossara"))
	log := openLog(t)
	table := ember(t, log, 1, fake)
	const secret = "I never knew where the door was"
	fake.words = func(who, told string) string {
		if !strings.Contains(told, debriefPrompt) {
			return ""
		}
		if game.Replay(log.Events()).Open {
			t.Errorf("%s was asked before the session was saved", who)
		}
		return secret + ", said " + who
	}
	takenBy(table, "ossara", func(journal bool, use call) {
		if journal {
			use("journal", m{"text": "A long day."})
			return
		}
		use("pass", m{})
	})
	if err := table.Sit("ossara"); err != nil {
		t.Fatal(err)
	}
	kept := map[string]string{}
	table.Debrief = func(who, said string) error {
		if kept[who] != "" {
			t.Errorf("%s was asked twice", who)
		}
		kept[who] = said
		return nil
	}
	play(t, table)
	if len(kept) != len(table.Campaign.Starting) || !strings.HasPrefix(kept["The Game Master"], secret) {
		t.Errorf("heard from %v", kept) // the Game Master, and all of the party but the person's
	}
	if _, asked := kept["Ossara"]; asked || fake.turns["Ossara"] != 0 {
		t.Error("a person was asked, or a model in their place")
	}
	saved, err := json.Marshal(log.Events())
	if err != nil || strings.Contains(string(saved), secret) {
		t.Errorf("what somebody said about the game is in it: %v", err)
	}
}

func TestNobodyIsAskedWhatItWasLikeUnlessTheOwnerWants(t *testing.T) {
	fake := newFake(t, around("Ossara"))
	fake.words = func(who, told string) string {
		if strings.Contains(told, debriefPrompt) {
			t.Errorf("%s was asked", who)
		}
		return ""
	}
	play(t, ember(t, openLog(t), 1, fake))
}

func TestASessionIsWholeEvenIfNobodyAnswers(t *testing.T) {
	log := openLog(t)
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if strings.Contains(told, debriefPrompt) {
			return errors.New("the line went dead")
		}
		return around("Ossara")(who, turn, told, use)
	})
	table := ember(t, log, 1, fake)
	heard := 0
	table.Debrief = func(_, said string) error {
		heard++
		if !strings.Contains(said, "the line went dead") {
			t.Errorf("kept %q", said)
		}
		return nil
	}
	play(t, table)
	if heard == 0 || game.Replay(log.Events()).Open {
		t.Errorf("heard from %d, and the session is open: %v", heard, game.Replay(log.Events()).Open)
	}
}
