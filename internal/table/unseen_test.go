package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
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
	play(t, ember(t, openLog(t), beats, fake))
	return answers, briefings
}

func nothing(int, call) {}

const refused = "it takes a roll now"

func TestDoingALotUnseenTakesARoll(t *testing.T) {
	answers, briefings := sneaking(t, 1, 6, nothing)
	for i, want := range []string{
		"The Game Master will settle it. End your turn here.",
		"Doing anything else unseen takes a roll for 3 more turns of yours",
		"It won't take one in 3 more turns of yours, or sooner if something changes.",
		"It won't take one in 2 more turns of yours",
		"It won't take one in 1 more turn of yours",
		"The Game Master will settle it.",
	} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("turn %d: %q, want %q", i+1, answers[i], want)
		}
		if risky := i >= 2 && i <= 4; strings.Contains(briefings[i], "doing any more of it takes a roll") != risky || strings.Contains(answers[i], refused) != risky {
			t.Errorf("turn %d: told %q and answered %q", i+1, briefings[i], answers[i])
		}
	}
}

// often has somebody do so much unseen that more of it takes a roll.
func (t *Table) often(id string) {
	t.unseen[id] = stealth{turns: 4, used: []int{1, 2, 3}, since: len(t.Log.Events())}
}

// One roll holds for a whole turn, and it comes before anything that depends on
// who'd see.
func TestWhoeverRollsBadlyIsSeen(t *testing.T) {
	const did = "Ossara palms a spoon."
	for why, c := range map[string]struct {
		rolls int
		seen  bool
	}{"well": {20, false}, "badly": {1, true}} {
		table := opened(t, wren)
		table.Roll = dice.Roller(func(int) int { return c.rolls })
		table.often("ossara")
		now := &turn{who: "ossara"}
		act := func(text string) (string, error) {
			return table.act(now, "ossara", actArgs{Text: text, Hidden: true})
		}
		if _, err := act(did); err == nil || !strings.Contains(err.Error(), refused) {
			t.Errorf("%s: they weren't warned: %v", why, err)
		}
		if _, err := act(did); err != nil {
			t.Fatal(err)
		}
		if told := now.besides; strings.Contains(told, "Everybody here saw it") != c.seen {
			t.Errorf("%s: they were told %q", why, told)
		}
		table.Roll = dice.Roller(func(int) int { return 21 - c.rolls })
		if _, err := act("Ossara palms a fork."); err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{did, "Ossara palms a fork."} {
			if e := find(t, table.Log, text); e.Witnessed("lasinne") != c.seen || e.Witnessed(wrenID) != c.seen {
				t.Errorf("%s: %s was seen by %q", why, text, e.SeenBy)
			}
		}
		rolls := 0
		for _, e := range table.Log.Events() {
			if e.Kind != game.Roll {
				continue
			}
			rolls++
			if len(e.SeenBy) != 2 || !e.Witnessed("ossara") || !e.Witnessed(game.GM) {
				t.Errorf("%s: the roll was shown to %q", why, e.SeenBy)
			}
		}
		if rolls != 1 {
			t.Errorf("%s: %d rolls in one turn", why, rolls)
		}
	}
}

// Somebody who's seen after all gives away what they'd have given away openly.
func TestBeingSeenIsSettledBeforeWhatItGivesAway(t *testing.T) {
	table := opened(t, wren)
	table.Roll = dice.Roller(func(int) int { return 1 })
	table.often(wrenID)
	now := &turn{who: wrenID, warned: []string{"doing more unseen"}}
	if _, err := table.act(now, wrenID, actArgs{Text: "Wren palms a spoon.", Hidden: true}); err != nil {
		t.Fatal(err)
	}
	if e := find(t, table.Log, "palms a spoon"); campaign.Named(e.Text, "Wren") || !e.Witnessed("ossara") {
		t.Errorf("their name went out, or nobody saw: %+v", e)
	}
}

func TestSomebodyStealthyGetsAwayWithMore(t *testing.T) {
	table := opened(t, wren)
	accord := &Table{Config: Config{Campaign: load(t, "../../campaigns/the-gilded-accord"), Log: table.Log}}
	for _, c := range []struct {
		*Table
		id   string
		want int
	}{{table, "ossara", maxUnseen}, {table, wrenID, maxUnseen}, {accord, "velissande-thoraudenne", maxStealthy}} {
		if got := c.unrolled(c.id); got != c.want {
			t.Errorf("%s can do it %d times, with a bonus of %d", c.id, got, c.lightness(c.id))
		}
	}
	if got := table.watch("ossara"); got != 14 { // Drakkenne's eyes are the sharpest there
		t.Errorf("Ossara has to reach %d", got)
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
