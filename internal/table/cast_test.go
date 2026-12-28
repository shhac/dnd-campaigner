package table

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// order is who did something others could notice, in order.
func order(log *game.Log) string {
	var all []string
	for _, e := range log.Events() {
		if e.Kind == game.Speech || e.Kind == game.Action {
			all = append(all, e.Actor)
		}
	}
	return strings.Join(all, " ")
}

func TestSomeoneSpokenToAnswersBeforeTheGM(t *testing.T) {
	gmTurns := 0
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == game.GM:
			if gmTurns++; gmTurns == 1 {
				use("enter", m{"who": "Currodze", "as": "the innkeeper"})
				use("hand_over", handTo("Ossara"))
				return nil
			}
			use("end_beat", m{"summary": "Done."})
		case who == "Currodze":
			use("say", m{"text": "Ossara, not so loud."})
		case turn == 1:
			use("say", m{"text": "Innkeeper! What's in the cellar?"})
			use("say", m{"text": "You, the innkeeper, I mean."})
		default:
			use("say", m{"text": "Fine, innkeeper."})
		}
		return nil
	})
	log := openLog(t)
	play(t, ember(t, log, 1, fake))
	if got := order(log); got != "ossara ossara cast/currodze ossara" {
		t.Errorf("%s", got)
	}
}

func TestACueIsAnsweredInsideTheGMsTurn(t *testing.T) {
	var heard, after string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == "the barley man":
			use("say", m{"text": "It's my share."})
		case who == game.GM && turn > 1:
			use("hand_over", handTo("Ossara"))
		case who == game.GM:
			if refused := use("enter", m{"who": "the barley man", "as": "a man with a sack"}); !strings.Contains(refused, "brief") {
				t.Errorf("someone with no page needs a brief: %s", refused)
			}
			use("enter", m{"who": "the barley man", "as": "a man with a sack", "brief": "You want your share."})
			heard = use("cue", m{"who": "the barley man", "prompt": "They reach for the sack."})
			after = use("narrate", m{"text": "He holds on.", "to": []string{"everyone"}})
			for range maxCues - 1 {
				use("cue", m{"who": "a man with a sack", "prompt": "Again."})
			}
			if refused := use("cue", m{"who": "a man with a sack", "prompt": "Again."}); !strings.Contains(refused, "plenty") {
				t.Errorf("no limit: %s", refused)
			}
			use("hand_over", handTo("Ossara"))
		}
		return nil
	})
	play(t, ember(t, openLog(t), 1, fake))
	if !strings.Contains(heard, "a man with a sack: “It's my share.”") || !strings.Contains(after, "a man with a sack") {
		t.Errorf("heard %q, then %q", heard, after)
	}
	if party := fake.given["Ossara"].String(); !strings.Contains(party, "It's my share.") || strings.Contains(party, "the barley man") {
		t.Error("the party should hear him, by what they call him")
	}
}

func TestTheGMCantTakeAPartyNameOrMixPeopleUp(t *testing.T) {
	fake := newFake(t, func(who string, turn int, _ string, use call) error {
		if who != game.GM || turn > 1 {
			return nil
		}
		use("enter", m{"who": "Marrok", "as": "the guard", "brief": "You are bored."})
		for name, a := range map[string]m{
			"a party member": {"who": "Lasinne", "as": "a healer", "brief": "x"},
			"their name":     {"who": "Someone", "as": "Lasinne", "brief": "x"},
			"a taken name":   {"who": "Teyo", "as": "The Guard", "brief": "x"},
			"no name":        {"who": " ", "as": "a guard", "brief": "x"},
		} {
			if got := use("enter", a); strings.Contains(got, "is in play, known") {
				t.Errorf("%s: %s", name, got)
			}
		}
		use("exit", m{"who": "Marrok"})
		if got := use("cue", m{"who": "Marrok", "prompt": "?"}); !strings.Contains(got, "isn't in play") {
			t.Errorf("he had gone: %s", got)
		}
		use("hand_over", handTo("Ossara"))
		return nil
	})
	play(t, ember(t, openLog(t), 1, fake))
}

func TestSomeoneWhoKeepsFailingStopsTheTable(t *testing.T) {
	fake := newFake(t, func(who string, _ int, _ string, use call) error {
		if who == "Marrok" {
			return errors.New("no connection")
		}
		use("enter", m{"who": "Marrok", "as": "the guard", "brief": "You are bored."})
		use("cue", m{"who": "Marrok", "prompt": "They wait."})
		if got := use("narrate", m{"text": "On we go.", "to": []string{"everyone"}}); !strings.Contains(got, "isn't your turn") {
			t.Errorf("play went on: %s", got)
		}
		return nil
	})
	if err := ember(t, openLog(t), 1, fake).Play(t.Context()); err == nil || !strings.Contains(err.Error(), "the guard's session stopped twice") {
		t.Errorf("%v", err)
	}
	if fake.opened["Marrok"] != 2 {
		t.Errorf("opened %d times", fake.opened["Marrok"])
	}
}

func TestWhoPlaysWhom(t *testing.T) {
	model := func(name string) seat.Model { return seat.Model{Engine: "claude", Name: name} }
	table := ember(t, openLog(t), 1, newFake(t, nil))
	table.GM, table.Player, table.NPC = model("a"), model("b"), model("c")
	table.Own = map[string]seat.Model{"lasinne": model("d"), "cast/currodze": model("e")}
	var got []string
	for _, id := range []string{game.GM, "ossara", "lasinne", "cast/takkele", "cast/currodze"} {
		got = append(got, table.spec(&chair{id: id}).Model.Name)
	}
	if !slices.Equal(got, []string{"a", "b", "d", "c", "e"}) {
		t.Errorf("%v", got)
	}
}

func TestWordsBelongToWhoeverSpeaks(t *testing.T) {
	for text, want := range map[string]bool{
		`"The foot," she says.`:                         false,
		`She points. "The left one hurts."`:             true,
		`“It was slow, before,” the man says.`:          true,
		`The sign says *No water after dark*.`:          false,
		`They call it "the Mark" here, and mean it.`:    false,
		`Nobody speaks. Boots scrape on the wet stone.`: false,
	} {
		if spoken.MatchString(text) != want {
			t.Errorf("speech in narration, %q: want %v", text, want)
		}
	}
	for text, want := range map[string]string{
		"*Under the noise of the rain* I know.": "[Under the noise of the rain] I know.",
		"My brother... *He stops.* No.":         "My brother... [He stops.] No.",
		"My brother, [looks at the door] well.": "My brother, [looks at the door] well.",
		"I *said* no.":                          "I *said* no.",
		"That is *not my* problem.":             "That is *not my* problem.",
		"*sighs* Fine. *He nods.* Go on.":       "[sighs] Fine. [He nods.] Go on.",
		"Fine. *Shrugs once more.*":             "Fine. [Shrugs once more.]",
		"*Never* do that. *Now*, please.":       "*Never* do that. *Now*, please.",
		"*looks away from her*":                 "",
	} {
		if words, told := spokenOnly(text); words != want || told != "" {
			t.Errorf("%q was said as %q, and they were told %q", text, words, told)
		}
	}
	long := "goes to the window, and stands looking down into the lane until the cart has gone by and it's quiet again"
	for text, want := range map[string]string{
		"No. *" + long + "* No.":                                   "No. No.",
		"One. *He nods.* Two. *He sits.* Three. *He gets up.* So.": "One. [He nods.] Two. [He sits.] Three. So.",
	} {
		if words, told := spokenOnly(text); words != want || !strings.Contains(told, "Do the rest by itself") {
			t.Errorf("%q was said as %q, and they were told %q", text, words, told)
		}
	}
}

func TestSomeoneCuedInTwoTurnsKeepsTheirSession(t *testing.T) {
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == "the barley man":
			use("say", m{"text": "Mine."})
		case who != game.GM:
			use("act", m{"text": "Waits."})
		case turn == 1:
			use("enter", m{"who": "the barley man", "as": "a man with a sack", "brief": "You want your share."})
			use("cue", m{"who": "the barley man", "prompt": "They reach for the sack."})
			use("hand_over", handTo("Ossara"))
		case turn == 2:
			use("cue", m{"who": "the barley man", "prompt": "They reach again."})
			use("hand_over", handTo("Ossara"))
		default:
			use("end_beat", m{"summary": "Done."})
		}
		return nil
	})
	play(t, ember(t, openLog(t), 1, fake))
	if fake.turns["the barley man"] < 2 || fake.opened["the barley man"] != 1 {
		t.Errorf("the barley man had %d turns in %d sessions", fake.turns["the barley man"], fake.opened["the barley man"])
	}
}

func TestSomebodyCanWriteWordsDownAsTheyAct(t *testing.T) {
	table := opened(t)
	for text, fine := range map[string]bool{
		"Ossara writes “Turn up your sleeve and look” under her name.": true,
		"Ossara shrugs. “I never said a thing about it.”":              false,
	} {
		if _, err := table.act(&turn{who: "ossara"}, "ossara", actArgs{Text: text}); (err == nil) != fine {
			t.Errorf("%s: %v", text, err)
		}
	}
}
