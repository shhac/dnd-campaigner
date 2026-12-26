package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// spender is somebody in the party with things to use, whatever their real sheet
// says.
func spender(t *testing.T, table *Table, id string, counts ...campaign.Counted) {
	t.Helper()
	i := slices.IndexFunc(table.Campaign.Party, func(c campaign.Character) bool { return c.ID == id })
	table.Campaign.Party[i].Sheet.Counts = counts
}

var (
	slots = campaign.Counted{Name: "1st-level spell slots", Of: 2, Back: campaign.Long, Slot: 1}
	big   = campaign.Counted{Name: "2nd-level spell slots", Of: 1, Back: campaign.Long, Slot: 2}
	wind  = campaign.Counted{Name: "Action Surge", Of: 1, Back: campaign.Short}
	heat  = campaign.Counted{Name: "Heat", Rises: true, WithSlots: true, Eases: 2}
	dice6 = campaign.Counted{Name: "Hit Dice", Of: 2, Back: campaign.Long, Sides: 6}
)

type spending struct {
	gm    func(turn int, use call)
	does  func(turn int, use call) // what Ossara does
	until int
}

func (o spending) play(t *testing.T) (*game.Log, map[string][]string) {
	t.Helper()
	log, told := openLog(t), map[string][]string{}
	table := ember(t, log, 1, newFake(t, func(who string, turn int, words string, use call) error {
		if closing(words) {
			return nil
		}
		told[who] = append(told[who], words)
		if who == "Ossara" {
			o.does(turn, use)
			return nil
		}
		if who != game.GM {
			use("pass", m{})
			return nil
		}
		if o.gm != nil {
			o.gm(turn, use)
		}
		if turn >= o.until {
			use("no_roll", m{"who": "Ossara", "why": "Fine."})
			again(use, "end_beat", m{"summary": "Done."})
			return nil
		}
		again(use, "hand_over", handTo("Ossara"))
		return nil
	}))
	table.Roll = func(int) int { return 4 }
	spender(t, table, "ossara", slots, big, wind, heat, dice6)
	play(t, table)
	return log, told
}

// again is the GM doing something it may be stopped once from doing, to be asked
// whether what people used has been carried out.
func again(use call, tool string, with m) {
	if got := use(tool, with); strings.Contains(got, "send this again") {
		use(tool, with)
	}
}

func has(log *game.Log, name string) (int, bool) {
	c, ok := game.Replay(log.Events()).Counts["ossara"][name]
	return c.Now, ok
}

func uses(name string, many ...int) []m {
	one := m{"what": name}
	if len(many) > 0 {
		one["how_many"] = many[0]
	}
	return []m{one}
}

func TestWhatIsUsedUpIsGone(t *testing.T) {
	var answers []string
	log, told := spending{until: 3, does: func(turn int, use call) {
		if turn > 1 {
			return
		}
		act := func(using []m) string { return use("act", m{"text": "Ossara lifts a hand.", "using": using}) }
		answers = append(answers, act(append(uses("1st-level spell slots"), uses("2nd-level spell slots")...)), act(uses("1st-level spell slots", 2)),
			act(uses("Heat")), act(uses("Hit Dice")), act(uses("1st-level spell slots")), act(uses("1st-level spell slots")), act(uses("Action Surge")))
	}}.play(t)
	for i, want := range []string{"1st-level spell slots, 1 of 2 left; Heat goes up to 3; 2nd-level spell slots, 0 of 1 left", "only 1 left", "You have no Heat to use", "You have no Hit Dice to use",
		"0 of 2 left; Heat goes up to 4", "none left of 1st-level spell slots. It takes a night's sleep", "Action Surge, 0 of 1 left"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, want %q", i+1, answers[i], want)
		}
	}
	if deeds := count(log, game.Action); deeds != 3 {
		t.Errorf("%d deeds were done, and those refused shouldn't be", deeds)
	}
	if got := told[game.GM][1]; !strings.Contains(got, "What Ossara has: 1st-level spell slots, 0 of 2 left; 2nd-level spell slots, 0 of 1 left; Action Surge, 0 of 1 left; Heat at 4.") {
		t.Errorf("the GM was told %q", got)
	}
	if got := told["Ossara"][1]; !strings.Contains(got, "What you've used, or that has built up: 1st-level spell slots, 0 of 2 left") {
		t.Errorf("Ossara was told %q", got)
	}
}

func TestAnAttemptUsesThingsUpToo(t *testing.T) {
	log, _ := spending{until: 2, does: func(turn int, use call) {
		use("try", m{"skill": "arcana", "doing": "Ossara reaches for the flame.", "using": uses("1st-level spell slots")})
	}}.play(t)
	if left, _ := has(log, "1st-level spell slots"); left != 1 {
		t.Errorf("%d slots are left", left)
	}
}

func TestTheGameMasterCanCountToo(t *testing.T) {
	var answers []string
	log, _ := spending{until: 2, does: func(int, call) {}, gm: on(1, func(use call) {
		for _, c := range []struct {
			what   string
			change int
		}{{"2nd level slot", -1}, {"action surge", -2}, {"action surge", 1}, {"heat", 3}, {"heat", -1}, {"heat", -9}, {"rage", -1}, {"2nd-level spell slots", 1}, {"heat", 0}} {
			answers = append(answers, use("tally", m{"who": "Ossara", "what": c.what, "change": c.change}))
		}
	})}.play(t)
	for i, want := range []string{"0 of 1 left; Heat goes up to 2", "only 1 of", "can't have that many back", "goes up to 5", "falls to 4", "only 4 of", "They count: 1st-level", "1 of 1 left", "how much"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, want %q", i+1, answers[i], want)
		}
	}
	if now, _ := has(log, "Heat"); now != 4 {
		t.Errorf("getting a slot back changed the heat to %d", now)
	}
}

func TestRests(t *testing.T) {
	var short, long string
	log, _ := spending{until: 4, does: func(turn int, use call) {
		if turn == 1 {
			use("act", m{"text": "Ossara lifts a hand.", "using": append(uses("1st-level spell slots", 2), append(uses("Action Surge"), uses("2nd-level spell slots")...)...)})
		}
	}, gm: func(turn int, use call) {
		switch turn {
		case 2:
			use("hurt", m{"who": "Ossara", "dice": "6", "from": "a fall", "to": []string{"everyone"}})
			use("condition", m{"who": "Ossara", "condition": "poisoned", "turns": 9})
			use("condition", m{"who": "Ossara", "condition": "exhausted"})
			use("condition", m{"who": "Ossara", "condition": "cursed", "notes": "you owe a debt", "until": "it's paid"})
			short = use("rest", m{"who": []string{"Ossara"}})
		case 3:
			long = use("rest", m{"who": []string{"Ossara", "Drakkenne"}, "long": true})
		}
	}}.play(t)
	for _, want := range []string{"Heat falls to 2", "Action Surge, 1 of 1 left", "still exhausted", "still cursed"} {
		if !strings.Contains(short, want) {
			t.Errorf("a short rest said %q, want %q", short, want)
		}
	}
	if strings.Contains(short, "poisoned") || strings.Contains(short, "spell slots") {
		t.Errorf("a short rest said %q", short)
	}
	for _, want := range []string{"1st-level spell slots, 2 of 2 left", "Heat falls to 0", "still cursed", "Drakkenne has 13 of 13"} {
		if !strings.Contains(long, want) {
			t.Errorf("a long rest said %q, want %q", long, want)
		}
	}
	if s := game.Replay(log.Events()); s.Has("ossara", game.Exhausted) || s.Bodies["ossara"].Points.Left != s.Bodies["ossara"].Points.Of {
		t.Errorf("after a night Ossara is %+v", s.Bodies["ossara"])
	}
}

func TestAShortRestSpendsHitDiceOnlyWhileTheyreNeeded(t *testing.T) {
	log, _ := spending{until: 2, does: func(int, call) {}, gm: on(1, func(use call) {
		use("hurt", m{"who": "Ossara", "dice": "6", "from": "a fall", "to": []string{"everyone"}})
		use("rest", m{"who": []string{"Ossara"}})
	})}.play(t)
	points := game.Replay(log.Events()).Bodies["ossara"].Points
	if left, _ := has(log, "Hit Dice"); left != 1 || points.Left == points.Of {
		t.Errorf("%d hit dice are left with %+v, and one was nearly enough", left, points)
	}
}

func TestWhatCannotGoUnseenUsesNothingUp(t *testing.T) {
	answer := ""
	log, _ := spending{until: 4, does: func(turn int, use call) {
		if turn < 3 {
			use("act", m{"text": "Ossara palms a coin.", "hidden": true})
			return
		}
		answer = use("act", m{"text": "Ossara palms a coin.", "hidden": true, "using": uses("1st-level spell slots")})
		use("pass", m{}) // and thinks better of it
	}}.play(t)
	if !strings.Contains(answer, refused) {
		t.Fatalf("Ossara was told %q", answer)
	}
	if _, spent := has(log, "1st-level spell slots"); spent {
		t.Error("a slot was spent on something that never happened")
	}
}

func TestNobodyRestsWhileSomebodyDies(t *testing.T) {
	got := ""
	ordeal{next: []string{"Drakkenne"}, until: 2, gm: on(1, func(use call) {
		felled(use)
		got = use("rest", m{"who": []string{"Drakkenne", "Ossara"}})
	})}.play(t)
	if !strings.Contains(got, "is dying") {
		t.Errorf("the GM was told %q", got)
	}
}
