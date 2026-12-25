package table

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

// fight is a scene in which the GM attacks people. Everyone only speaks on turns of
// their own, and answers an attack as brace has them. The dice come up as given, and
// then 10s.
type fight struct {
	reactions map[string]campaign.Reaction
	gm        func(turn int, told string, use call)
	brace     func(who, told string, use call)
	rolls     []int
	next      []string
	until     int
}

const braced = "About to hit"

func (f fight) table(t *testing.T, log *game.Log, got *trial) *Table {
	t.Helper()
	table := ember(t, log, 1, newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		got.order, got.told[who] = append(got.order, who), append(got.told[who], told)
		switch {
		case who == game.GM:
			f.gm(turn, told, use)
			if turn >= f.until {
				use("end_beat", m{"summary": "Done."})
				return nil
			}
			use("hand_over", handTo(f.next...))
		case strings.Contains(told, braced) || strings.Contains(told, bracingReminder):
			f.brace(who, told, use)
		default:
			use("act", m{"text": who + " waits."})
		}
		return nil
	}))
	for i, c := range table.Campaign.Party {
		if r, ok := f.reactions[c.ID]; ok {
			table.Campaign.Party[i].Sheet.Reactions = []campaign.Reaction{r}
		}
	}
	table.Roll = dice.Roller(func(int) int {
		if len(f.rolls) == 0 {
			return 10
		}
		n := f.rolls[0]
		f.rolls = f.rolls[1:]
		return n
	})
	return table
}

func (f fight) play(t *testing.T) trial {
	t.Helper()
	got := trial{log: openLog(t), told: map[string][]string{}}
	play(t, f.table(t, got.log, &got))
	return got
}

func strike(who string, more m) m {
	a := m{"who": who, "by": "the dog's teeth", "to_hit": 4, "damage": "1d6+2", "to": []string{"everyone"}}
	for k, v := range more {
		a[k] = v
	}
	return a
}

// thrown is every attack's roll, and hurt what each change of hit points was.
func (p trial) thrown() (rolls []game.Event, hurt []int) {
	for _, e := range p.log.Events() {
		if e.Kind == game.Roll && e.Attack {
			rolls = append(rolls, e)
		}
		if e.Kind == game.Hurt {
			hurt = append(hurt, e.Points.Change)
		}
	}
	return rolls, hurt
}

var (
	guarded  = campaign.Reaction{Name: "Ward", Does: game.Raise, Plus: 5, Own: true}
	softened = campaign.Reaction{Name: "Thick Skin", Does: game.Reduce, Dice: "1d6", Plus: 1, Own: true}
	inTheWay = campaign.Reaction{Name: "Step Between", Does: game.Reduce, Dice: "1d10", Others: true, Sight: true}
	putOff   = campaign.Reaction{Name: "Sharp Words", Does: game.Lower, Dice: "1d6", Own: true, Others: true, Sight: true}
	spoilt   = campaign.Reaction{Name: "Odd Face", Does: game.Worsen, Own: true, Sight: true}
)

// Drakkenne has an armour class of 13 and as many hit points.
func TestAnAttackIsSettledByTheTable(t *testing.T) {
	for why, c := range map[string]struct {
		more  m
		rolls []int
		says  string
		hurt  []int
	}{
		"one that lands":           {nil, []int{9, 3}, "It catches Drakkenne. (13, needing 13.)", []int{-5}},
		"one that doesn't":         {nil, []int{8, 3}, "It misses Drakkenne. (12, needing 13.)", nil},
		"a 20 has twice the dice":  {nil, []int{20, 3, 4}, "as badly as it could", []int{-9}},
		"a 20 that falls short":    {m{"armour": 30}, []int{20, 1, 1}, "It catches Drakkenne", []int{-4}},
		"a 1 that would reach it":  {m{"to_hit": 15}, []int{1, 3}, "It misses Drakkenne", nil},
		"one they take half of":    {m{"halved": true}, []int{9, 3}, "It catches Drakkenne", []int{-2}},
		"a plain number":           {m{"damage": "4"}, []int{20}, "It catches Drakkenne", []int{-4}},
		"without the coat":         {m{"armour": 12}, []int{8, 3}, "It catches Drakkenne", []int{-5}},
		"at a disadvantage":        {m{"mode": "disadvantage"}, []int{19, 2}, "It misses Drakkenne", nil},
		"what's too long to say":   {m{"by": strings.Repeat("teeth ", 20)}, nil, "in a few words", nil},
		"what can't be rolled":     {m{"damage": "lots"}, nil, "isn't a dice roll", nil},
		"somebody who isn't there": {m{"who": "Nobody"}, nil, "Nobody", nil},
	} {
		said := ""
		p := fight{next: []string{"Drakkenne"}, until: 2, rolls: c.rolls, gm: func(turn int, _ string, use call) {
			if turn == 1 {
				said = use("strike", strike("Drakkenne", c.more))
			}
		}}.play(t)
		if _, hurt := p.thrown(); !strings.Contains(said, c.says) || !slices.Equal(hurt, c.hurt) {
			t.Errorf("%s: %q, and %v", why, said, hurt)
		}
	}
}

func TestSomebodyCanDoSomethingAboutAnAttack(t *testing.T) {
	for why, c := range map[string]struct {
		who   string
		by    campaign.Reaction
		rolls []int
		need  int
		hurt  []int
		says  string
	}{
		"turning it":         {"drakkenne", guarded, []int{9}, 18, nil, "It would have caught Drakkenne, and doesn't."},
		"spoiling its aim":   {"drakkenne", spoilt, []int{9, 3}, 13, nil, "It would have caught"},
		"putting it off":     {"ossara", putOff, []int{9, 2}, 13, nil, "It would have caught"},
		"not by enough":      {"ossara", putOff, []int{11, 2, 3}, 13, []int{-5}, "It catches Drakkenne."},
		"softening it":       {"drakkenne", softened, []int{9, 2, 6}, 13, []int{-5}, "It catches Drakkenne."},
		"softening it whole": {"ossara", inTheWay, []int{9, 9, 3}, 13, nil, "does no harm"},
	} {
		answered := ""
		p := fight{reactions: map[string]campaign.Reaction{c.who: c.by}, rolls: c.rolls, next: []string{"Lasinne"}, until: 2,
			brace: func(_, _ string, use call) {
				if got := use("act", m{"text": "Somebody runs."}); !strings.Contains(got, "no time") {
					t.Errorf("%s: they had time to run: %s", why, got)
				}
				answered = use("react", m{"with": c.by.Name, "how": "Somebody moves."})
			},
			gm: func(turn int, _ string, use call) {
				if turn > 1 {
					return
				}
				if got := use("strike", strike("Drakkenne", nil)); !strings.Contains(got, "about to land on Drakkenne") {
					t.Errorf("%s: %s", why, got)
				}
				if got := use("narrate", m{"text": "It lands.", "to": []string{"everyone"}}); !strings.Contains(got, "about to land") {
					t.Errorf("%s: the GM went on without waiting: %s", why, got)
				}
			}}.play(t)
		rolls, hurt := p.thrown()
		if !strings.HasPrefix(answered, "Done.") || len(rolls) != 1 || rolls[0].Need != c.need || !strings.Contains(rolls[0].Outcome, c.says) || !slices.Equal(hurt, c.hurt) {
			t.Errorf("%s: %q, %+v, %v", why, answered, rolls, hurt)
		}
		if again := p.told[game.GM][1]; !strings.Contains(again, "Go on with your turn") || !strings.Contains(again, c.says) || !strings.Contains(again, c.by.Name) {
			t.Errorf("%s: the GM was told %q", why, again)
		}
		if p.state().Blow != nil {
			t.Errorf("%s: it's still coming", why)
		}
	}
}

// Asking would only slow things down, or tell them something.
func TestNobodyIsAskedWhoCouldDoNothing(t *testing.T) {
	spell := campaign.Reaction{Name: "Shield", Slot: 1, Does: game.Raise, Plus: 5, Own: true}
	asleep := func(name string) func(call) {
		return func(use call) { use("condition", m{"who": "Ossara", "condition": name, "turns": 9}) }
	}
	for why, c := range map[string]struct {
		who   string
		by    campaign.Reaction
		first func(use call)
		more  m
		rolls []int
	}{
		"it misses anyway":            {"drakkenne", guarded, nil, nil, []int{2}},
		"it would still land":         {"drakkenne", guarded, nil, m{"to_hit": 14}, []int{12}},
		"nothing turns a 20":          {"drakkenne", guarded, nil, nil, []int{20}},
		"the most it takes off":       {"ossara", putOff, nil, m{"to_hit": 14}, []int{12}},
		"its aim is as bad as can be": {"drakkenne", spoilt, nil, m{"mode": "disadvantage"}, []int{15, 15}},
		"they've nothing to cast":     {"drakkenne", spell, nil, nil, []int{12}},
		"it isn't at them":            {"ossara", guarded, nil, nil, []int{12}},
		"it isn't at a friend":        {"drakkenne", inTheWay, nil, nil, []int{12}},
		"they can't tell":             {"ossara", inTheWay, nil, m{"to": []string{"Drakkenne", "Lasinne"}}, []int{12}},
		"it can't be seen":            {"ossara", inTheWay, nil, m{"unseen": true}, []int{12}},
		"they can't see":              {"ossara", inTheWay, asleep(game.Blinded), nil, []int{12}},
		"they're out cold":            {"ossara", inTheWay, asleep(game.Unconscious), nil, []int{12}},
		"they're elsewhere":           {"ossara", inTheWay, func(use call) { use("move", m{"who": []string{"Ossara"}, "place": "the well"}) }, m{"to": []string{"Drakkenne", "Lasinne"}}, []int{12}},
	} {
		f := fight{reactions: map[string]campaign.Reaction{c.who: c.by}, rolls: c.rolls, next: []string{"Lasinne"}, until: 2,
			brace: func(who, told string, _ call) { t.Errorf("%s: %s was asked: %s", why, who, told) },
			gm: func(turn int, _ string, use call) {
				if turn > 1 {
					return
				}
				if c.first != nil {
					c.first(use)
				}
				if got := use("strike", strike("Drakkenne", c.more)); !strings.Contains(got, "needing") {
					t.Errorf("%s: %s", why, got)
				}
			}}
		f.play(t)
	}
}

// A reaction is once until their next turn, and so is whatever keeps them safe.
func TestAGuardLastsUntilTheirNextTurn(t *testing.T) {
	asked := 0
	p := fight{reactions: map[string]campaign.Reaction{"drakkenne": guarded}, next: []string{"Drakkenne"}, until: 4,
		brace: func(_, _ string, use call) {
			asked++
			use("react", m{"with": "ward"})
			if got := use("react", m{"with": "ward"}); !strings.Contains(got, "nothing to react to") {
				t.Errorf("reacting twice: %s", got)
			}
		},
		gm: func(turn int, _ string, use call) {
			if turn < 4 {
				use("strike", strike("Drakkenne", nil))
			}
		}}.play(t)
	rolls, hurt := p.thrown()
	var needs []int
	for _, e := range rolls {
		needs = append(needs, e.Need)
	}
	if asked != 2 || !slices.Equal(needs, []int{18, 18, 18}) || len(hurt) > 0 {
		t.Errorf("asked %d times, needing %v, and hurt %v", asked, needs, hurt)
	}
}

func TestLettingItLand(t *testing.T) {
	for why, answer := range map[string]func(use call){
		"passing":        func(use call) { use("pass", m{}) },
		"saying nothing": func(call) {},
		"a wrong name": func(use call) {
			if got := use("react", m{"with": "Flying"}); !strings.Contains(got, "Ward") {
				t.Errorf("flying: %s", got)
			}
		},
	} {
		p := fight{reactions: map[string]campaign.Reaction{"drakkenne": guarded}, rolls: []int{9, 3}, next: []string{"Lasinne"}, until: 2,
			brace: func(_, _ string, use call) { answer(use) }, gm: onThe(1, func(use call) { use("strike", strike("Drakkenne", nil)) })}.play(t)
		if _, hurt := p.thrown(); !slices.Equal(hurt, []int{-5}) {
			t.Errorf("%s: %v", why, hurt)
		}
	}
}

func onThe(turn int, do func(use call)) func(int, string, call) {
	return func(now int, _ string, use call) { on(turn, do)(now, use) }
}

// It isn't a turn, so nothing that counts turns or waits for one may move.
func TestDoingSomethingAboutAnAttackIsNotATurn(t *testing.T) {
	var table *Table
	f := fight{reactions: map[string]campaign.Reaction{"drakkenne": guarded}, next: []string{"Lasinne"}, until: 2}
	f.gm = func(turn int, _ string, use call) {
		if turn == 1 {
			use("condition", m{"who": "Drakkenne", "condition": "dazzled", "notes": "You see spots.", "turns": 2})
			_ = table.Nudge("drakkenne", "Be brave.")
			use("strike", strike("Drakkenne", nil))
		}
	}
	f.brace = func(_, told string, use call) {
		if strings.Contains(told, "Be brave") {
			t.Error("the nudge was used up")
		}
		use("react", m{"with": "Ward"})
		if left := table.state().Bodies["drakkenne"].Conditions; len(left) != 1 || left[0].Turns != 2 {
			t.Errorf("their condition: %+v", left)
		}
		if len(table.Nudged()) != 1 {
			t.Error("the nudge is gone")
		}
	}
	got := trial{log: openLog(t), told: map[string][]string{}}
	table = f.table(t, got.log, &got)
	play(t, table)
	if n := count(got.log, game.Reacted); n != 1 {
		t.Errorf("%d reactions", n)
	}
}

// A game can be stopped while somebody is making up their mind, or once they have.
func TestAnAttackOutlivesAStop(t *testing.T) {
	stone := campaign.Reaction{Name: "Second Wind", Uses: "Second Wind", Does: game.Reduce, Dice: "1d6", Own: true}
	for _, after := range []bool{false, true} {
		log := openLog(t)
		ctx, stop := context.WithCancel(t.Context())
		first := trial{log: log, told: map[string][]string{}}
		f := fight{reactions: map[string]campaign.Reaction{"drakkenne": stone}, rolls: []int{9, 4, 3}, next: []string{"Lasinne"}, until: 9,
			gm: onThe(1, func(use call) { use("strike", strike("Drakkenne", nil)) }),
			brace: func(_, _ string, use call) {
				if after {
					use("react", m{"with": "Second Wind"})
				}
				stop()
			}}
		if err := f.table(t, log, &first).Play(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("stopping: %v", err)
		}
		if n := count(log, game.Hurt); n != 0 || game.Replay(log.Events()).Blow == nil {
			t.Fatalf("the attack was settled as the game stopped")
		}
		second := trial{log: log, told: map[string][]string{}}
		f.rolls, f.until, f.gm = []int{3}, 1, func(int, string, call) {}
		if !after {
			f.rolls = []int{4, 3}
		}
		f.brace = func(_, _ string, use call) {
			if after {
				t.Error("they were asked again")
			}
			use("react", m{"with": "Second Wind"})
		}
		f.until, f.next = 2, []string{"Lasinne"}
		play(t, f.table(t, log, &second))
		if _, hurt := second.thrown(); !slices.Equal(hurt, []int{-1}) {
			t.Errorf("hurt %v", hurt)
		}
		if n := count(log, game.Tally); n != 1 {
			t.Errorf("it was paid for %d times", n)
		}
		if got := second.told[game.GM][0]; !strings.Contains(got, "It catches Drakkenne.") {
			t.Errorf("the GM was told %q", got)
		}
	}
}

// Where there's no more to come, an attack doesn't wait for anybody.
func TestTheLastWordDoesNotWait(t *testing.T) {
	struckLast := false
	log := openLog(t)
	table := ember(t, log, 1, newFake(t, func(who string, _ int, told string, use call) error {
		switch {
		case closing(told):
		case who == game.GM && strings.Contains(told, lastWord):
			struckLast = strings.Contains(use("strike", strike("Drakkenne", nil)), "needing")
		case who == game.GM:
			use("hand_over", handTo("Drakkenne"))
		case strings.Contains(told, braced):
			t.Error("somebody was asked in the last word")
		default:
			use("act", m{"text": who + " waits."})
		}
		return nil
	}))
	for i := range table.Campaign.Party {
		table.Campaign.Party[i].Sheet.Reactions = []campaign.Reaction{guarded}
	}
	table.Roll = dice.Roller(func(int) int { return 10 })
	play(t, table)
	if !struckLast || game.Replay(log.Events()).Blow != nil {
		t.Error("the last attack wasn't settled")
	}
}

func TestAttacksCannotGoOnWithoutATurnForAnybody(t *testing.T) {
	var last string
	p := fight{reactions: map[string]campaign.Reaction{"drakkenne": guarded, "ossara": putOff, "lasinne": putOff}, next: []string{"Verdakho"}, until: 4,
		brace: func(_, _ string, use call) { use("pass", m{}) },
		gm:    func(turn int, _ string, use call) { last = use("strike", strike("Drakkenne", m{"damage": "1"})) }}.play(t)
	if rolls, _ := p.thrown(); len(rolls) < 2 || !strings.Contains(last, "in a row") && !strings.Contains(last, "needing") {
		t.Errorf("%d attacks, and then %q", len(rolls), last)
	}
	if !slices.Contains(p.order, "Verdakho") {
		t.Errorf("nobody had a turn: %v", p.order)
	}
}

// The GM is likely to reach for what it used before there was a tool for this.
func TestTheGMIsShownWhichToolIsForAttacks(t *testing.T) {
	fight{next: []string{"Lasinne"}, until: 2, gm: onThe(1, func(use call) {
		first, again := use("roll", m{"dice": "1d20+4", "for": "the dog"}), use("roll", m{"dice": "1d20+4", "for": "the dog"})
		if !strings.Contains(first, "use strike") || strings.Contains(again, "strike") {
			t.Errorf("%q, then %q", first, again)
		}
		use("strike", strike("Drakkenne", m{"damage": "1"}))
		harm := m{"who": "Drakkenne", "dice": "2", "from": "the dog", "to": []string{"everyone"}}
		if got := use("hurt", harm); !strings.Contains(got, "already taken") {
			t.Errorf("hurt twice over: %s", got)
		}
		if got := use("hurt", harm); !strings.Contains(got, "loses 2") {
			t.Errorf("something more: %s", got)
		}
	})}.play(t)
}

// Somebody playing is asked on their page. Nobody else is told what it was that
// they did, nor how hard anyone but themselves is to hit.
func TestAPersonDoesSomethingAboutAnAttack(t *testing.T) {
	log := openLog(t)
	page := serve(t, web.Config{Campaign: straightIn(t), Theme: theme(t), Events: log.Events})
	knack := campaign.Reaction{Name: "<<knack>>", Does: game.Lower, Dice: "1d6", Others: true, Own: true}
	got := trial{log: log, told: map[string][]string{}}
	table := fight{reactions: map[string]campaign.Reaction{"ossara": knack}, rolls: []int{9, 2}, next: []string{"Lasinne"}, until: 2,
		gm: onThe(1, func(use call) { use("strike", strike("Drakkenne", nil)) })}.table(t, log, &got)
	_, watching := look(t, page.URL()+"events")
	ids := map[string]string{}
	for _, eyes := range watching.Live.Eyes {
		ids[eyes.Name] = eyes.ID
	}
	page.Seat(table)
	_, ossara := look(t, page.URL()+"events?as="+ids["Ossara"])
	tell(t, page, "seat", fmt.Sprintf(`{"page":%q,"who":%q,"do":"sit"}`, ossara.Page, ids["Ossara"]))
	var asked string
	answered := false
	table.Asking = func(who string, only game.Kind) {
		if who == "" && count(log, game.Reacted) == 1 && !answered {
			answered = true
			if sent, _ := look(t, page.URL()+"events?as="+ids["Ossara"]); strings.Contains(sent, `"yours":"struck"`) {
				t.Error("she's still asked about what she has answered")
			}
		}
		page.Asking(who, only)
		if who == "" {
			return
		}
		go func() {
			sent, now := look(t, page.URL()+"events?as="+ids["Ossara"])
			move := func(tool, with string) int {
				return tell(t, page, "move", fmt.Sprintf(`{"page":%q,"tool":%q,"with":%s}`, now.Page, tool, with))
			}
			if only != game.Struck {
				move("pass", `{}`)
				return
			}
			asked = sent
			lasinne, _ := look(t, page.URL()+"events?as="+ids["Lasinne"])
			whole, _ := look(t, page.URL()+"events")
			if strings.Contains(lasinne+whole, "knack") || strings.Contains(lasinne+whole, `"threat"`) {
				t.Error("somebody else's page says what she could do")
			}
			if move("act", `{"text":"Ossara runs."}`) != 409 || move("react", `{"with":"Flying"}`) != 409 {
				t.Error("something there was no time for was allowed")
			}
			if code := move("react", `{"with":"<<knack>>"}`); code != 200 {
				t.Errorf("reacting: %d", code)
			}
		}()
	}
	play(t, table)
	if !answered {
		t.Error("nobody looked at her page once she had answered")
	}
	if !strings.Contains(asked, `"yours":"struck"`) || !strings.Contains(asked, "About to hit Drakkenne: the dog's teeth.") || !strings.Contains(asked, "takes 1d6 off the attack") {
		t.Errorf("she was sent %s", asked)
	}
	for _, e := range log.Events() {
		if e.Kind == game.Struck && !slices.Equal(e.SeenBy, []string{game.GM}) || (e.Kind == game.Braced || e.Kind == game.Reacted) && !slices.Equal(e.SeenBy, []string{game.GM, "ossara"}) {
			t.Errorf("%s is known to %v", e.Kind, e.SeenBy)
		}
	}
	for name, knows := range map[string]bool{"Lasinne": false, "Ossara": false, "Drakkenne": true, "": true} {
		sent, _ := look(t, page.URL()+"events?as="+ids[name])
		if !strings.Contains(sent, "It would have caught Drakkenne") || strings.Contains(sent, `"need":13`) != knows {
			t.Errorf("%q was sent the wrong roll", name)
		}
		if strings.Contains(sent, "knack") {
			t.Errorf("%q is told what it's called", name)
		}
	}
}

func TestAMissDoesNotStopOtherHarm(t *testing.T) {
	fire := m{"who": "Drakkenne", "dice": "2", "from": "the fire", "to": []string{"everyone"}}
	for why, c := range map[string]struct {
		roll int
		by   string
		says string
	}{
		"after a miss":                   {2, "", "loses 2"},
		"after one that lands":           {15, "", "already taken what that attack did"},
		"after one that somebody turned": {9, "drakkenne", "loses 2"},
	} {
		said := ""
		fight{next: []string{"Drakkenne"}, until: 3, rolls: []int{c.roll, 3}, reactions: map[string]campaign.Reaction{c.by: guarded},
			brace: func(_, _ string, use call) { use("react", m{"with": guarded.Name}) },
			gm: func(turn int, told string, use call) {
				if turn == 1 {
					use("strike", strike("Drakkenne", nil))
				}
				if said == "" || strings.Contains(said, "about to land") {
					said = use("hurt", fire)
				}
			}}.play(t)
		if !strings.Contains(said, c.says) {
			t.Errorf("%s: %s", why, said)
		}
	}
}

// Nobody has told the party his name, and only whoever is with him can see him.
func TestSomebodyTheyMeetAttacksUnderWhatTheyCallHim(t *testing.T) {
	var said []string
	p := fight{reactions: map[string]campaign.Reaction{"drakkenne": guarded}, rolls: []int{9, 3, 9, 3}, next: []string{"Lasinne"}, until: 3,
		brace: func(_, told string, use call) {
			if !strings.Contains(told, "About to hit you: the watchman.") {
				t.Errorf("Drakkenne was told %q", told)
			}
			use("pass", m{})
		},
		gm: func(turn int, _ string, use call) {
			switch turn {
			case 1:
				use("enter", m{"who": "Mardvex", "as": "the watchman", "brief": "You mean them harm.", "known_for": "keeping the gate", "here_because": "it's his gate"})
				use("move", m{"who": []string{"Ossara"}, "place": "the mill"})
				said = append(said, use("strike", strike("Drakkenne", m{"by": "Mardvex", "to": []string{"Lasinne"}})))
			case 2:
				said = append(said, use("strike", strike("Lasinne", m{"by": "the watchman", "to": []string{"Drakkenne"}})))
			}
		}}.play(t)
	if len(said) != 2 || !strings.Contains(said[0], "about to land on Drakkenne") || !strings.Contains(said[1], "It catches Lasinne.") {
		t.Fatalf("%q", said)
	}
	rolls, hurt := p.thrown()
	if len(rolls) != 2 || len(hurt) != 2 {
		t.Fatalf("%+v, %v", rolls, hurt)
	}
	for _, e := range rolls {
		if e.Actor != game.CastID("mardvex") || e.Witnessed("ossara") || !e.Witnessed("lasinne") || !e.Witnessed("drakkenne") {
			t.Errorf("an attack by %s was seen by %v", e.Actor, e.SeenBy)
		}
	}
	for who, told := range p.told {
		all := strings.Join(told, "\n")
		if who == game.GM || who == "Mardvex" {
			continue
		}
		if strings.Contains(all, "Mardvex") {
			t.Errorf("%s was told his name", who)
		}
		if who == "Ossara" && strings.Contains(all, "Attack on") {
			t.Errorf("Ossara wasn't there: %q", all)
		}
	}
}

func TestNobodyGoesDownBeforeTheStoryBegins(t *testing.T) {
	for telling, left := range map[bool]int{true: 1, false: 0} {
		table := ember(t, openLog(t), 1, newFake(t, nil))
		if err := table.begin(); err != nil {
			t.Fatal(err)
		}
		if err := table.arrival(); err != nil {
			t.Fatal(err)
		}
		if telling {
			if _, err := table.write(game.Event{Kind: game.Prologue, Who: []string{"drakkenne"}, SeenBy: withGM([]string{"drakkenne"})}); err != nil {
				t.Fatal(err)
			}
		}
		c, _ := table.Campaign.Character("drakkenne")
		if _, err := table.harm(c, withGM([]string{c.ID}), "the fall", 99, nil); err != nil {
			t.Fatal(err)
		}
		if got := c.Points(table.state()).Left; got != left {
			t.Errorf("in a prologue %v: they have %d left", telling, got)
		}
	}
}
