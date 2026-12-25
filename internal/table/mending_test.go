package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

var (
	kit   = campaign.Counted{Name: "Healer's kit", Of: 3}
	pool  = campaign.Counted{Name: "Lay on Hands", Of: 9, Back: campaign.Long}
	cures = []campaign.Cure{
		{Name: "Healer's kit", Uses: "Healer's kit", Dice: "1d6", Plus: 1, Theirs: true, Once: true, Most: 1},
		{Name: "Lay on Hands", Uses: "Lay on Hands", Pool: true, Most: 1},
		{Name: "Cure Wounds", Slot: 1, Dice: "1d8", Plus: 1, Most: 1},
		{Name: "Second Wind", Uses: "Action Surge", Dice: "1d10", Self: true, Most: 1},
	}
)

// healer plays a scene in which Lasinne treats people, after the GM has done
// something first. Every die comes up 2.
func healer(t *testing.T, gm func(turn int, use call), does func(turn int, use call)) trial {
	t.Helper()
	got := trial{log: openLog(t), told: map[string][]string{}}
	table := ember(t, got.log, 1, newFake(t, func(who string, turn int, words string, use call) error {
		if closing(words) {
			return nil
		}
		got.told[who] = append(got.told[who], words)
		switch who {
		case "Lasinne":
			does(turn, use)
		case game.GM:
			gm(turn, use)
			if turn > 2 {
				again(use, "end_beat", m{"summary": "Done."})
				return nil
			}
			again(use, "hand_over", handTo("Lasinne"))
		default:
			use("pass", m{})
		}
		return nil
	}))
	table.Roll = func(int) int { return 2 }
	spender(t, table, "lasinne", kit, pool, slots, big, wind, heat, campaign.Counted{Name: "Wound Sense", Of: 1, Back: campaign.Long})
	i := slices.IndexFunc(table.Campaign.Party, func(c campaign.Character) bool { return c.ID == "lasinne" })
	table.Campaign.Party[i].Sheet.Cures = cures
	play(t, table)
	return got
}

func treat(with, who string) m {
	return m{"text": "Lasinne tends to somebody.", "healing": []m{{"with": with, "who": who}}}
}

func bruised(names ...string) func(int, call) {
	return on(1, func(use call) {
		for _, name := range names {
			use("hurt", m{"who": name, "dice": "7", "from": "a beam", "to": []string{"everyone"}})
		}
	})
}

func TestHealingGivesHitPointsBack(t *testing.T) {
	var answers []string
	p := healer(t, bruised("Drakkenne", "Ossara"), on(1, func(use call) {
		answers = append(answers, use("act", treat("Healer's kit", "Drakkenne")), use("act", treat("Healer's kit", "Drakkenne")), use("act", treat("Cure Wounds", "Ossara")))
	}))
	s := p.state()
	// 2+1 and their one hit die, and 2+1 from the spell
	if got := s.Bodies["drakkenne"].Points; got.Left != 13-7+4 {
		t.Errorf("Drakkenne has %s", got)
	}
	if got := s.Bodies["ossara"].Points; got.Left != 8-7+3 {
		t.Errorf("Ossara has %s", got)
	}
	if n := s.Counts["lasinne"]["Healer's kit"].Now; n != 2 {
		t.Errorf("%d uses of the kit are left, and the second did nothing", n)
	}
	if n := s.Counts["lasinne"]["Heat"].Now; n != 1 {
		t.Errorf("the spell left them at heat %d", n)
	}
	for i, want := range []string{"Drakkenne: better, though not all the way.", "until they've had a rest, so none of it was used", "1st-level spell slots, 1 of 2 left"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, want %q", i+1, answers[i], want)
		}
		if strings.Contains(answers[i], "of 13") || strings.Contains(answers[i], "of 8") {
			t.Errorf("Lasinne was told somebody else's hit points: %q", answers[i])
		}
	}
	if got := strings.Join(p.told[game.GM], "\n"); !strings.Contains(got, "4 hit points back, from Lasinne's care. 10 of 13 left.") || strings.Contains(got, "nothing the table keeps has changed") {
		t.Errorf("the GM was told %q", got)
	}
}

func TestAPoolGivesWhatIsNeeded(t *testing.T) {
	p := healer(t, bruised("Drakkenne", "Ossara"), on(1, func(use call) {
		use("act", treat("Lay on Hands", "Drakkenne"))
		use("act", treat("Lay on Hands", "Ossara"))
	}))
	s := p.state()
	if a, b, left := s.Bodies["drakkenne"].Points.Left, s.Bodies["ossara"].Points.Left, s.Counts["lasinne"]["Lay on Hands"].Now; a != 13 || b != 3 || left != 0 {
		t.Errorf("Drakkenne %d, Ossara %d, %d left in the pool", a, b, left)
	}
}

func TestHealingThatCannotBeDone(t *testing.T) {
	var answers []string
	p := healer(t, bruised("Drakkenne"), on(1, func(use call) {
		answers = append(answers, use("act", treat("Second Wind", "Drakkenne")), use("act", treat("Cure Wounds", "Nobody")), use("act", m{"text": "Lasinne opens the kit.", "using": uses("Healer's kit")}),
			use("act", treat("Healer's kit", "Verdakho")))
	}))
	for i, want := range []string{"helps only you", "isn't one person in play", "in healing instead", "no hit points to get back"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, want %q", i+1, answers[i], want)
		}
	}
	if len(p.state().Counts["lasinne"]) != 0 {
		t.Errorf("something was used: %+v", p.state().Counts["lasinne"])
	}
}

func TestSomebodyDownIsBroughtRound(t *testing.T) {
	p := healer(t, on(1, felled), on(1, func(use call) { use("act", treat("Cure Wounds", "Ossara")) }))
	if s := p.state(); s.Down("ossara") {
		t.Errorf("Ossara is still down: %+v", s.Bodies["ossara"])
	}
}

func TestHealingUnnoticedNamesNobody(t *testing.T) {
	p := healer(t, bruised("Drakkenne"), func(turn int, use call) {
		if turn == 1 {
			a := treat("Cure Wounds", "Drakkenne")
			a["hidden"] = true
			use("act", a)
		}
	})
	for _, e := range p.log.Events() {
		if e.Kind == game.Hurt && e.Cure != "" && (e.Witnessed("ossara") || !e.Witnessed("drakkenne") || e.Text != "a sudden ease") {
			t.Errorf("%q was known to %v", e.Text, e.SeenBy)
		}
	}
	if got := strings.Join(p.told["Drakkenne"], ""); strings.Contains(got, "Lasinne's care") || strings.Contains(got, "Cure Wounds") {
		t.Errorf("Drakkenne was told %q", got)
	}
}

func TestSomebodyOutsideThePartyIsLeftToTheGM(t *testing.T) {
	answer := ""
	p := healer(t, on(1, func(use call) { use("enter", m{"who": "Vesh", "as": "the porter", "brief": "Carries bags."}) }), on(1, func(use call) {
		answer = use("act", treat("Healer's kit", "the porter"))
	}))
	if !strings.Contains(answer, "the Game Master says how they do") || p.state().Counts["lasinne"]["Healer's kit"].Now != 2 {
		t.Errorf("%q, %+v", answer, p.state().Counts["lasinne"])
	}
}

func TestTheGMIsAskedAfterWhatWasPaidFor(t *testing.T) {
	for _, c := range []struct {
		why   string
		gm    func(use call)
		asked bool
	}{
		{"nothing was done", func(use call) {
			use("narrate", m{"text": "It glimmers.", "to": []string{"everyone"}})
		}, true},
		{"a condition was given", func(use call) {
			use("condition", m{"who": "Ossara", "condition": "warded", "notes": "Harder to hit.", "minutes": 60})
		}, false},
	} {
		asked := 0
		log, _ := spending{until: 9, does: on(1, func(use call) {
			use("act", m{"text": "Ossara lifts a hand.", "using": uses("1st-level spell slots")})
		}), gm: func(turn int, use call) {
			if turn != 2 {
				if turn > 2 {
					use("end_beat", m{"summary": "Done."})
				}
				return
			}
			c.gm(use)
			for range 2 {
				if got := use("hand_over", handTo("Ossara")); strings.Contains(got, "nothing the table keeps has changed") {
					asked++
				}
			}
		}}.play(t)
		if want := map[bool]int{true: 1}[c.asked]; asked != want {
			t.Errorf("%s: asked %d times, want %d", c.why, asked, want)
		}
		if n := count(log, game.Action); n == 0 {
			t.Errorf("%s: nothing was done", c.why)
		}
	}
}

func TestSomethingThatLastsAnHourEndsByTheClock(t *testing.T) {
	p := ordeal{next: []string{"Drakkenne"}, until: 3, gm: func(turn int, use call) {
		switch turn {
		case 1:
			use("condition", m{"who": "Drakkenne", "condition": "warded", "notes": "Harder to hit.", "minutes": 60})
			use("condition", m{"who": "Ossara", "condition": "hexed", "notes": "Unlucky.", "minutes": 200})
			use("pass_time", m{"minutes": 30})
		case 2:
			use("pass_time", m{"minutes": 30})
		}
	}}.play(t)
	if s := p.state(); s.Has("drakkenne", "warded") || !s.Has("ossara", "hexed") {
		t.Errorf("Drakkenne: %+v, Ossara: %+v", s.Bodies["drakkenne"], s.Bodies["ossara"])
	}
	if told := p.told["Drakkenne"]; !strings.Contains(told[0], "You're warded, until ") || !strings.Contains(strings.Join(told[1:], ""), "You are no longer warded") {
		t.Errorf("Drakkenne was told %q", told)
	}
}

func TestExtraHitPointsGoFirst(t *testing.T) {
	var answers []string
	p := ordeal{next: []string{"Drakkenne"}, until: 2, gm: on(1, func(use call) {
		lend := func(n string) string {
			return use("heal", m{"who": "Drakkenne", "dice": n, "from": "a rallying shout", "extra": true, "to": []string{"everyone"}})
		}
		answers = append(answers, lend("5"), lend("4"), use("hurt", m{"who": "Drakkenne", "dice": "3", "from": "a stone", "to": []string{"everyone"}}), use("hurt", m{"who": "Drakkenne", "dice": "3", "from": "a stone", "to": []string{"everyone"}}))
	})}.play(t)
	for i, want := range []string{"13 of 13, and 5 extra", "don't add up", "loses 3 and has 13 of 13, and 2 extra left", "loses 3 and has 12 of 13 left"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, want %q", i+1, answers[i], want)
		}
	}
	if got := p.state().Bodies["drakkenne"].Points; got.Left != 12 || got.Extra != 0 {
		t.Errorf("Drakkenne has %s", got)
	}
}

func TestWhatKeepsSomebodyUpDoesSoOnce(t *testing.T) {
	var answers []string
	p := ordeal{next: []string{"Drakkenne"}, until: 2, rolls: []int{12}, gm: on(1, func(use call) {
		for range 2 {
			answers = append(answers, use("hurt", m{"who": "Verdakho", "dice": "99", "from": "the roof", "to": []string{"everyone"}}))
		}
	})}.play(t)
	if !strings.Contains(answers[0], "has 1 of 8 left") || !strings.Contains(answers[0], "Grit: ") || !strings.Contains(answers[1], "out cold") || !p.state().Down("verdakho") {
		t.Errorf("%q", answers)
	}
}

func TestExtraDiceCountTowardsACheck(t *testing.T) {
	answers := []string{}
	p := ordeal{next: []string{"Drakkenne"}, until: 2, rolls: []int{5, 10, 3, 10}, gm: on(1, func(use call) {
		check := func(extra, from string) {
			a := m{"who": "Drakkenne", "skill": "strength", "dc": 10, "mode": "normal", "why": "it matters", "works": "It works.", "fails": "It doesn't.", "extra": extra}
			if from != "" {
				a["extra_from"] = from
			}
			answers = append(answers, use("check", a))
		}
		check("1d8", "")
		check("1d8", "Ossara's word")
		check("-1d6", "a jeer")
	})}.play(t)
	for i, want := range []string{"Say in extra_from", "+5 from Ossara's word", "-3 from a jeer"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, want %q", i+1, answers[i], want)
		}
	}
	var rolls []game.Event
	for _, e := range p.log.Events() {
		if e.Kind == game.Roll {
			rolls = append(rolls, e)
		}
	}
	if len(rolls) != 2 || rolls[0].Roll.Total-rolls[1].Roll.Total != 8 {
		t.Errorf("%+v", rolls)
	}
	if got := p.told["Drakkenne"][0]; !strings.Contains(got, "(with +5 from Ossara's word)") {
		t.Errorf("Drakkenne was told %q", got)
	}
}

func TestTheGMIsRemindedOfAnAdvantageOnce(t *testing.T) {
	var answers []string
	ordeal{next: []string{"Drakkenne"}, until: 2, gm: on(1, func(use call) {
		for range 2 {
			answers = append(answers, use("check", m{"who": "Lasinne", "skill": "medicine", "dc": 10, "why": "it matters", "works": "It works.", "fails": "It doesn't."}))
		}
	})}.play(t)
	if !strings.Contains(answers[0], "Wound Sense: Advantage on Medicine checks") || strings.Contains(answers[1], "Wound Sense") {
		t.Errorf("%q", answers)
	}
}

func TestLookingAfterYourselfDoesNotNameThePower(t *testing.T) {
	p := healer(t, on(1, func(use call) {
		use("hurt", m{"who": "Lasinne", "dice": "3", "from": "a beam", "to": []string{"everyone"}})
	}), on(1, func(use call) { use("act", treat("Second Wind", "Lasinne")) }))
	for _, e := range p.log.Events() {
		if e.Cure != "" && (!e.Witnessed("drakkenne") || e.Text != "looking after themselves") {
			t.Errorf("%q was known to %v", e.Text, e.SeenBy)
		}
	}
	if got := strings.Join(p.told[game.GM], "\n"); !strings.Contains(got, "2 hit points back") {
		t.Errorf("the GM was told %q", got)
	}
}

func TestTheGMIsShownWhatAPowerDoes(t *testing.T) {
	p := healer(t, on(1, func(call) {}), on(1, func(use call) {
		use("act", m{"text": "Lasinne listens.", "using": uses("Wound Sense")})
	}))
	if got := strings.Join(p.told[game.GM], "\n"); !strings.Contains(got, "[Their sheet: ") {
		t.Errorf("the GM was told %q", got)
	}
}
