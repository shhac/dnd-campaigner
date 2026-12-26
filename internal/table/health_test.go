package table

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// ordeal plays one scene in which the GM does something before it hands over on
// each of its turns, and everyone else only speaks. The dice come up as given,
// and then 10s.
type ordeal struct {
	gm    func(turn int, use call)
	next  []string
	until int // the GM turn that ends the scene
	rolls []int
}

type trial struct {
	log   *game.Log
	order []string
	told  map[string][]string
}

func (o ordeal) play(t *testing.T) trial {
	t.Helper()
	got := trial{log: openLog(t), told: map[string][]string{}}
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		got.order, got.told[who] = append(got.order, who), append(got.told[who], told)
		if who != game.GM {
			use("say", m{"text": "Hm, says " + who + "."})
			use("act", m{"text": who + " waves."})
			return nil
		}
		o.gm(turn, use)
		if turn >= o.until {
			use("end_beat", m{"summary": "Done."})
			return nil
		}
		use("hand_over", handTo(o.next...))
		return nil
	})
	table := ember(t, got.log, 1, fake)
	table.Roll = dice.Roller(func(int) int {
		if len(o.rolls) == 0 {
			return 10
		}
		n := o.rolls[0]
		o.rolls = o.rolls[1:]
		return n
	})
	play(t, table)
	return got
}

func (p trial) state() game.State { return game.Replay(p.log.Events()) }

func on(turn int, do func(use call)) func(int, call) {
	return func(now int, use call) {
		if now == turn {
			do(use)
		}
	}
}

func felled(use call) {
	use("hurt", m{"who": "Ossara", "dice": "99", "from": "the fall", "to": []string{"everyone"}})
}

func TestTheTableCountsHitPoints(t *testing.T) {
	p := ordeal{next: []string{"Drakkenne"}, until: 3, rolls: []int{2}, gm: func(turn int, use call) {
		switch turn {
		case 1:
			use("hurt", m{"who": "Drakkenne", "dice": "1d6+2", "from": "a chair leg", "to": []string{"everyone"}})
			if got := use("heal", m{"who": "Ossara", "dice": "3", "from": "a rest", "to": []string{"everyone"}}); !strings.Contains(got, "isn't hurt") {
				t.Errorf("Ossara was healed of nothing: %s", got)
			}
		case 2:
			use("heal", m{"who": "Drakkenne", "dice": "1", "from": "a wet cloth", "to": []string{"everyone"}})
		}
	}}.play(t)
	if got := p.state().Bodies["drakkenne"].Points; got.Left != 10 || got.Of != 13 {
		t.Errorf("Drakkenne has %+v", got)
	}
	if got := p.told["Drakkenne"][0]; !strings.Contains(got, "4 hit points gone, from a chair leg. 9 of 13 left.") || !strings.Contains(got, "You have 9 of 13 hit points left.") {
		t.Errorf("Drakkenne was told %q", got)
	}
	if got := p.told[game.GM][2]; !strings.Contains(got, "How Drakkenne is: 10 of 13 hit points.") {
		t.Errorf("the GM was told %q", got)
	}
}

func TestSomebodyDownTakesNoTurnsAndPerceivesNothing(t *testing.T) {
	refused := ""
	p := ordeal{next: []string{"Drakkenne"}, until: 3, rolls: []int{12, 12}, gm: func(turn int, use call) {
		switch turn {
		case 1:
			felled(use)
			use("narrate", m{"text": "A bell tolls.", "to": []string{"everyone"}})
			refused = use("hand_over", handTo("Ossara"))
		case 3:
			use("heal", m{"who": "Ossara", "dice": "2", "from": "smelling salts", "to": []string{"everyone"}})
		}
	}}.play(t)
	if !strings.Contains(refused, "can't do anything just now") {
		t.Errorf("the GM handed over to somebody out cold: %q", refused)
	}
	if slices.Contains(p.order, "Ossara") {
		t.Errorf("Ossara took a turn: %v", p.order)
	}
	for _, e := range p.log.Events() {
		if (e.Kind == game.Narration || e.Kind == game.Speech) && e.Witnessed("ossara") {
			t.Errorf("Ossara took in %q while out cold", e.Text)
		}
	}
	if s := p.state(); s.Down("ossara") || s.Bodies["ossara"].Points.Left != 2 || s.Bodies["ossara"].Saves != (game.Saves{}) {
		t.Errorf("Ossara wasn't brought round: %+v %+v", s.Bodies["ossara"].Points, s.Bodies["ossara"].Saves)
	}
}

func TestDeathSaves(t *testing.T) {
	for why, c := range map[string]struct {
		rolls                  []int
		dead, stable, standing bool
	}{
		"three passes":    {rolls: []int{10, 15, 19}, stable: true},
		"three failures":  {rolls: []int{9, 12, 5, 2}, dead: true},
		"a one is two":    {rolls: []int{1, 9}, dead: true},
		"a twenty":        {rolls: []int{20}, standing: true},
		"no more of them": {rolls: []int{10, 11, 12, 1, 1}, stable: true},
	} {
		s := ordeal{next: []string{"Drakkenne"}, until: 6, rolls: c.rolls, gm: on(1, felled)}.play(t).state()
		if got := slices.Contains(s.Dead, "ossara"); got != c.dead || got == slices.Contains(s.Present(), "ossara") {
			t.Errorf("%s: dead %v, present %v", why, s.Dead, s.Present())
		}
		if !c.dead && s.Bodies["ossara"].Saves.Stable() != c.stable || !s.Down("ossara") != c.standing {
			t.Errorf("%s: %+v, %+v", why, s.Bodies["ossara"].Saves, s.Bodies["ossara"].Points)
		}
	}
}

func TestBeingHurtWhileDownIsAFailedSave(t *testing.T) {
	s := ordeal{next: []string{"Drakkenne"}, until: 3, rolls: []int{12, 12}, gm: func(turn int, use call) {
		if turn < 3 {
			felled(use)
		}
	}}.play(t).state()
	if got := s.Bodies["ossara"].Saves; got != (game.Saves{Passed: 2, Failed: 1}) {
		t.Errorf("%+v", got)
	}
}

func TestTheGameEndsWhenEverybodyIsDead(t *testing.T) {
	p := ordeal{next: []string{"Drakkenne"}, until: 99, rolls: []int{1, 1, 1, 1, 1, 1, 1, 1}, gm: on(1, func(use call) {
		for _, name := range []string{"Drakkenne", "Lasinne", "Ossara", "Verdakho", "Verdakho"} { // whose sheet keeps them up once
			use("hurt", m{"who": name, "dice": "99", "from": "the roof", "to": []string{"everyone"}})
		}
	})}.play(t)
	last := p.log.Events()[len(p.log.Events())-1]
	if len(p.state().Dead) != 4 || last.Kind != game.Session || !last.Closed {
		t.Errorf("dead %v, and the last event was %+v", p.state().Dead, last)
	}
	if got := p.told[game.GM][len(p.told[game.GM])-1]; !strings.Contains(got, "The last of the party has died") {
		t.Errorf("the GM's last turn was %q", got)
	}
	if err := ember(t, p.log, 1, newFake(t, nil)).Play(t.Context()); err == nil || !strings.Contains(err.Error(), "everybody in this game has died") {
		t.Errorf("it could be continued: %v", err)
	}
}

func TestAConditionCanBeAnything(t *testing.T) {
	var answers []string
	p := ordeal{next: []string{"Drakkenne"}, until: 4, gm: on(1, func(use call) {
		answers = append(answers,
			use("condition", m{"who": "Drakkenne", "condition": "wolf-touched"}),
			use("condition", m{"who": "Drakkenne", "condition": "Wolf-Touched", "notes": "You can smell who is afraid.", "turns": 2}),
			use("condition", m{"who": "Drakkenne", "condition": "followed", "notes": "Something walks behind you.", "until": "dawn", "unaware": true}),
			use("condition", m{"who": "Drakkenne", "condition": "blessed", "notes": "Luck.", "until": "dawn", "turns": 3}),
			use("condition", m{"who": "Lasinne", "condition": "bitten", "over": true}))
	})}.play(t)
	for i, want := range []string{"Say in notes", "is Wolf-Touched, for 2 more turns.", "is followed, until dawn.", "but not both", "isn't bitten"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("%q, want %q", answers[i], want)
		}
	}
	told := p.told["Drakkenne"]
	if !strings.Contains(told[0], "You're Wolf-Touched, for 2 more turns: You can smell who is afraid.") || !strings.Contains(told[1], "for 1 more turn:") || !strings.Contains(told[2], "You are no longer Wolf-Touched") {
		t.Errorf("Drakkenne was told %q", told)
	}
	if strings.Contains(strings.Join(told, ""), "walks behind you") {
		t.Error("Drakkenne was told of something they don't know they have")
	}
	if got := p.told[game.GM][3]; !strings.Contains(got, "followed, until dawn: Something walks behind you (they don't know)") || strings.Contains(got, "Wolf-Touched, for") {
		t.Errorf("the GM was told %q", got)
	}
}

func TestSensesDecideWhatIsPerceived(t *testing.T) {
	give := func(who, what string) func(use call) {
		return func(use call) { use("condition", m{"who": who, "condition": what, "until": "dawn"}) }
	}
	p := ordeal{next: []string{"Drakkenne"}, until: 2, gm: on(1, func(use call) {
		give("Lasinne", "deafened")(use)
		give("Ossara", "blind")(use)
		give("Verdakho", "asleep")(use)
	})}.play(t)
	for _, e := range p.log.Events() {
		if e.Kind == game.Speech && (e.Witnessed("lasinne") || !e.Witnessed("ossara") || e.Witnessed("verdakho")) {
			t.Errorf("%q was heard by %v", e.Text, e.SeenBy)
		}
		if e.Kind == game.Action && (!e.Witnessed("lasinne") || e.Witnessed("ossara") || e.Witnessed("verdakho")) {
			t.Errorf("a wave was seen by %v", e.SeenBy)
		}
	}
}

func TestConditionsWeighOnChecks(t *testing.T) {
	for _, c := range []struct{ condition, check, mode, want string }{
		{"poisoned", "stealth", "", "2d20kl1"},
		{"exhaustion", "strength", "advantage", "1d20"},
		{"frightened", "wisdom save", "", "1d20"},
		{"restrained", "dexterity save", "", "2d20kl1"},
		{"restrained", "stealth", "", "1d20"},
	} {
		p := ordeal{next: []string{"Drakkenne"}, until: 2, gm: on(1, func(use call) {
			use("condition", m{"who": "Drakkenne", "condition": c.condition, "until": "dawn"})
			check := m{"who": "Drakkenne", "skill": c.check, "dc": 10, "why": "it matters", "works": "It works.", "fails": "It doesn't."}
			if c.mode != "" {
				check["mode"] = c.mode
			}
			use("check", check)
		})}.play(t)
		for _, e := range p.log.Events() {
			if e.Kind == game.Roll && !strings.HasPrefix(e.Roll.Expr, c.want) {
				t.Errorf("%s, %s: rolled %s, want %s", c.condition, c.check, e.Roll.Expr, c.want)
			}
		}
	}
}

func TestAConditionCanMakeThemProficient(t *testing.T) {
	var answers []string
	check := func(use call, skill string) {
		use("check", m{"who": "Drakkenne", "skill": skill, "dc": 10, "why": "it matters", "works": "It works.", "fails": "It doesn't."})
	}
	p := ordeal{next: []string{"Drakkenne"}, until: 2, gm: on(1, func(use call) {
		check(use, "medicine")
		answers = append(answers,
			use("condition", m{"who": "Drakkenne", "condition": "nurse-wise", "notes": "You know how to dress a wound.", "until": "your next rest", "skills": []string{"bandaging"}}),
			use("condition", m{"who": "Drakkenne", "condition": "nurse-wise", "notes": "You know how to dress a wound.", "until": "your next rest", "skills": []string{"Medicine", "perception"}}))
		check(use, "medicine")
		check(use, "nature")
		check(use, "perception") // which Drakkenne is proficient in already
	})}.play(t)
	if !strings.Contains(answers[0], "isn't a skill") || !strings.Contains(p.told[game.GM][1], "nurse-wise, until your next rest, and proficient") {
		t.Errorf("the GM was told %q, and then %q", answers, p.told[game.GM])
	}
	c, _ := load(t, "../../campaigns/the-ember-tithe").Character("drakkenne")
	bonus := func(skill string) string { b, _ := c.Sheet.Modifier(skill); return fmt.Sprintf("1d20%+d", b) }
	b, _ := c.Sheet.Modifier("medicine")
	var got []string
	for _, e := range p.log.Events() {
		if e.Kind == game.Roll {
			got = append(got, e.Roll.Expr)
		}
	}
	if want := []string{bonus("medicine"), fmt.Sprintf("1d20%+d", b+2), bonus("nature"), bonus("perception")}; !slices.Equal(got, want) {
		t.Errorf("rolled %q, want %q", got, want)
	}
}

func TestAConditionWearsOffSomebodyWhoCannotTakeTurns(t *testing.T) {
	p := ordeal{next: []string{"Drakkenne"}, until: 4, gm: on(1, func(use call) {
		use("condition", m{"who": "Lasinne", "condition": "stunned", "turns": 2, "to": []string{"everyone"}})
	})}.play(t)
	if p.state().Helpless("lasinne") {
		t.Error("Lasinne never came out of it")
	}
}

func TestSomebodyOutColdCannotBeCuedOrHoldUpTheGM(t *testing.T) {
	refused := ""
	p := ordeal{next: []string{"Drakkenne"}, until: 3, rolls: []int{12, 12}, gm: on(1, func(use call) {
		use("enter", m{"who": "Vesh", "as": "the porter", "brief": "Carries bags."})
		use("condition", m{"who": "Vesh", "condition": "asleep", "to": []string{"everyone"}})
		refused = use("cue", m{"who": "Vesh", "prompt": "Wake up."})
	})}.play(t)
	if !strings.Contains(refused, "can't do anything just now") {
		t.Errorf("a sleeping porter was cued: %q", refused)
	}
	if slices.Contains(p.order, "Vesh") {
		t.Errorf("Vesh took a turn: %v", p.order)
	}
}

func TestSomebodyOutColdIsReachedOnlyByWhatIsForThemAlone(t *testing.T) {
	p := ordeal{next: []string{"Drakkenne"}, until: 2, rolls: []int{12}, gm: on(1, func(use call) {
		felled(use)
		use("narrate", m{"text": "A bell tolls.", "to": []string{"Ossara", "Lasinne"}})
		use("narrate", m{"text": "You dream of bells.", "to": []string{"Ossara"}})
		use("arrive", m{"who": "Tsveri", "place": "the inn"})
	})}.play(t)
	heard := map[string]bool{}
	for _, e := range p.log.Events() {
		heard[e.Text] = e.Witnessed("ossara")
	}
	if heard["A bell tolls."] || !heard["You dream of bells."] {
		t.Errorf("Ossara took in %v", heard)
	}
}

func TestNobodyIsToldThatWhatTheyNeverKnewIsOver(t *testing.T) {
	followed := func(turns int, use call) {
		given := m{"who": "Drakkenne", "condition": "followed", "notes": "Something walks behind you.", "unaware": true, "until": "dawn"}
		if turns > 0 {
			delete(given, "until")
			given["turns"] = turns
		}
		use("condition", given)
	}
	p := ordeal{next: []string{"Drakkenne"}, until: 4, gm: func(turn int, use call) {
		switch turn {
		case 1:
			followed(1, use)
		case 2:
			followed(0, use)
			use("condition", m{"who": "Drakkenne", "condition": "followed", "over": true})
		}
	}}.play(t)
	over := 0
	for _, e := range p.log.Events() {
		if e.Kind == game.Afflict && e.Closed {
			over++
			if e.Witnessed("drakkenne") {
				t.Error("Drakkenne witnessed the end of something they never knew of")
			}
		}
	}
	if over != 2 || strings.Contains(strings.Join(p.told["Drakkenne"], ""), "followed") {
		t.Errorf("%d endings, and Drakkenne was told %q", over, p.told["Drakkenne"])
	}
}

func TestHarmStartsTheSavesOfSomebodyStableAgain(t *testing.T) {
	s := ordeal{next: []string{"Drakkenne"}, until: 5, rolls: []int{10, 11, 12}, gm: func(turn int, use call) {
		if turn == 1 || turn == 5 {
			felled(use)
		}
	}}.play(t).state()
	if got := s.Bodies["ossara"].Saves; got != (game.Saves{Failed: 1}) {
		t.Errorf("%+v", got)
	}
}
