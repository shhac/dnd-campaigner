package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// sneaking has Ossara try something hidden on every turn, and returns what she
// was answered and told each time. The GM does something of its own first on
// each of its turns.
func sneaking(t *testing.T, beats, turns int, gm func(turn int, use call)) (answers, briefings []string) {
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == game.GM:
			if turn > 1 {
				use("no_roll", m{"who": "Ossara", "why": "It works."})
			}
			gm(turn, use)
			if len(answers) >= turns {
				use("end_beat", m{"summary": "Done."})
			}
			use("hand_over", handTo("Ossara"))
		case who == "Ossara" && len(answers) < turns:
			briefings = append(briefings, told)
			answers = append(answers, use("try", m{"skill": "stealth", "doing": "Ossara palms a spoon.", "hidden": true}))
			use("pass", m{})
		default:
			use("pass", m{})
		}
		return nil
	})
	if err := ember(t, openLog(t), beats, fake).Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	return answers, briefings
}

func nothing(int, call) {}

const refused = "You've done so much unseen lately"

func TestNobodyCanKeepDoingThingsUnseen(t *testing.T) {
	answers, briefings := sneaking(t, 1, 6, nothing)
	for i, want := range []string{
		"The Game Master will settle it. End your turn here.",
		"You can't do anything else unseen for 3 more turns of yours",
		"You can again in 3 more turns of yours, or sooner if something changes.",
		"You can again in 2 more turns of yours",
		"You can again in 1 more turn of yours",
		"The Game Master will settle it.",
	} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("turn %d: %q, want %q", i+1, answers[i], want)
		}
		if blocked := i >= 2 && i <= 4; strings.Contains(briefings[i], "Anything you do this turn will be noticed") != blocked || strings.Contains(answers[i], refused) != blocked {
			t.Errorf("turn %d: told %q and answered %q", i+1, briefings[i], answers[i])
		}
	}
}

func TestSomethingChangingLetsThemHideAgain(t *testing.T) {
	for why, c := range map[string]struct {
		gm   func(use call)
		want bool // refused
	}{
		"nothing":               {func(call) {}, true},
		"a new scene":           {func(use call) { use("end_beat", m{"summary": "Later."}) }, false},
		"another place":         {func(use call) { use("move", m{"who": []string{"Ossara", "Lasinne"}, "place": "the yard"}) }, false},
		"a fight":               {func(use call) { use("roll", m{"dice": "1d6", "for": "a thrown pot", "seen_by": []string{"Ossara"}}) }, false},
		"dice they can't see":   {func(use call) { use("roll", m{"dice": "1d6", "for": "the cellar"}) }, true},
		"somebody else leaving": {func(use call) { use("move", m{"who": []string{"Lasinne"}, "place": "the yard"}) }, true},
		"nobody left to notice": {func(use call) {
			use("move", m{"who": []string{"Drakkenne", "Lasinne", "Verdakho"}, "place": "the yard"})
		}, false},
	} {
		answers, _ := sneaking(t, 2, 3, func(turn int, use call) {
			if turn == 3 {
				c.gm(use)
			}
		})
		if got := strings.Contains(answers[2], refused); got != c.want {
			t.Errorf("%s: answered %q", why, answers[2])
		}
	}
}

func TestHidingFromNobodyIsNotCounted(t *testing.T) {
	alone, _ := sneaking(t, 1, 5, func(turn int, use call) {
		if turn == 1 {
			use("move", m{"who": []string{"Ossara"}, "place": "the cellar"})
		}
	})
	for i, a := range alone {
		if strings.Contains(a, "unseen") {
			t.Errorf("turn %d, alone: %q", i+1, a)
		}
	}
}
