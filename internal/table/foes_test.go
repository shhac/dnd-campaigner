package table

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

func dog(points int) m { return m{"who": "the black dog", "hit_points": points, "armour": 12} }

func swing(more m) m {
	a := m{"who": "Drakkenne", "with": "Shortsword", "against": "the black dog", "seen_by": []string{"Lasinne"}}
	for k, v := range more {
		a[k] = v
	}
	return a
}

// looked is what was seen of each foe, in order.
func (p trial) looked() []string {
	var all []string
	for _, e := range p.log.Events() {
		if e.Kind == game.Wounded {
			all = append(all, e.Outcome)
		}
	}
	return all
}

// Drakkenne's shortsword is +5 to hit, for 1d6+3.
func TestAnAttackByThePartyIsCounted(t *testing.T) {
	for why, c := range map[string]struct {
		more  m
		rolls []int
		says  string
		left  int
		looks []string
	}{
		"one that lands":          {nil, []int{7, 2}, "It hits.", 7, []string{game.Wounds}},
		"one that doesn't":        {nil, []int{6}, "It misses.", 12, nil},
		"a 20 has twice the dice": {nil, []int{20, 2, 3}, "as hard as it could", 4, []string{game.Barely}},
		"a 1 never lands":         {m{"extra": "15", "extra_from": "luck"}, []int{1}, "It misses.", 12, nil},
		"with more on top":        {m{"more": "2d6"}, []int{7, 2, 3, 4}, "no hit points left", 0, []string{game.Fallen}},
		"in two hands":            {m{"damage": "1d10+5"}, []int{7, 1}, "It hits.", 6, []string{game.Wounds}},
		"at a disadvantage":       {m{"mode": "disadvantage"}, []int{19, 2}, "It misses.", 12, nil},
	} {
		said := ""
		p := fight{next: []string{"Drakkenne"}, until: 2, gm: onThe(1, func(use call) {
			use("foe", dog(12))
			said = use("attack", swing(c.more))
		}), rolls: c.rolls}.play(t)
		left := 0
		for _, e := range p.log.Events() {
			if e.Kind == game.Tough {
				left = e.Points.Left
			}
		}
		if !strings.Contains(said, c.says) || left != c.left || !slices.Equal(p.looked(), c.looks) {
			t.Errorf("%s: %q, with %d left, looking %q", why, said, left, p.looked())
		}
	}
}

// Drakkenne's strength is what a chair is swung with, and nothing else.
func TestAnythingToHandWillDoToHitWith(t *testing.T) {
	var said []string
	p := fight{next: []string{"Drakkenne"}, until: 2, rolls: []int{15, 2}, gm: onThe(1, func(use call) {
		use("foe", dog(12))
		said = append(said, use("attack", swing(m{"with": "a chair"})), use("attack", swing(m{"with": "a chair"})))
	})}.play(t)
	if !strings.Contains(said[0], "their strength") || !strings.Contains(said[1], "Drakkenne's chair") {
		t.Errorf("the GM was told %q", said)
	}
	c, _ := straightIn(t).Character("drakkenne")
	strength := c.Sheet.Abilities["STR"]
	for _, e := range p.log.Events() {
		if e.Kind == game.Roll && e.Attack && e.Roll.Total != 15+strength {
			t.Errorf("it was rolled as %d, with a strength of %d", e.Roll.Total, strength)
		}
		if e.Kind == game.Tough && e.Points.Change != 0 && e.Points.Change != -max(1, 2+strength) {
			t.Errorf("it did %d", e.Points.Change)
		}
	}
}

func TestWhatTheGMGetsWrongAboutFoes(t *testing.T) {
	var said []string
	fight{next: []string{"Drakkenne"}, until: 2, rolls: []int{12, 1, 12, 6, 6}, gm: onThe(1, func(use call) {
		for _, try := range []struct {
			tool string
			with m
			want string
		}{
			{"attack", swing(nil), "Say so once with foe"},
			{"hurt", m{"who": "the black dog", "dice": "2", "from": "a stone", "to": []string{"everyone"}}, "Say so once with foe"},
			{"foe", m{"who": "Ossara", "hit_points": 5, "armour": 10}, "on their sheets"},
			{"foe", dog(0), "run from 1"},
			{"foe", dog(9), "counting for the black dog"},
			{"foe", m{"who": "The  Black Dog", "hit_points": 40, "armour": 12}, "already counting"},
			{"check", m{"who": "Drakkenne", "skill": "shortsword", "dc": 12, "why": "x", "works": "It lands.", "fails": "It doesn't."}, "Use attack"},
			{"attack", swing(m{"with": "Trident"}), "Shortsword"},
			{"check", m{"who": "Drakkenne", "skill": "improvised", "dc": 12, "why": "x", "works": "It lands.", "fails": "It doesn't."}, "Use attack"},
			{"attack", swing(m{"against": "Ossara"}), "use strike"},
			{"attack", swing(m{"more": "lots"}), "isn't a dice roll"},
			{"attack", swing(nil), "5 of 9 hit points left, and is hurt"},
			{"hurt", m{"who": "black dog", "dice": "1", "from": "the thorns", "to": []string{"everyone"}}, "already taken"},
			{"hurt", m{"who": "black dog", "dice": "1", "from": "the thorns", "to": []string{"everyone"}}, "4 of 9"},
			{"heal", m{"who": "black dog", "dice": "all", "from": "a lick", "to": []string{"everyone"}}, "9 of 9"},
			{"heal", m{"who": "black dog", "dice": "all", "from": "a lick", "to": []string{"everyone"}}, "isn't hurt"},
			{"attack", swing(nil), "no hit points left"},
			{"attack", swing(nil), "is down already"},
			{"strike", strike("Drakkenne", m{"by": "the black dog"}), "is down"},
		} {
			got := use(try.tool, try.with)
			said = append(said, got)
			if !strings.Contains(got, try.want) {
				t.Errorf("%s %v: %q, want %q", try.tool, try.with, got, try.want)
			}
		}
	})}.play(t)
	if len(said) == 0 {
		t.Error("the GM did nothing")
	}
}

// The numbers are the GM's. Those who see a foe see how it looks, once each time
// that changes, and somebody with a player of their own feels it.
func TestAFoeIsKnownByHowItLooks(t *testing.T) {
	p := fight{next: []string{"Lasinne"}, until: 4, rolls: []int{12, 1, 12, 1, 12, 6}, gm: func(turn int, told string, use call) {
		switch turn {
		case 1:
			use("enter", m{"who": "Currodze", "as": "the woman at the crates", "brief": "You mean them harm."})
			use("foe", m{"who": "Currodze", "hit_points": 20, "armour": 11})
			for range 2 {
				use("attack", swing(m{"against": "the woman at the crates"}))
			}
			use("cue", m{"who": "Currodze", "prompt": "They've hurt you."})
		case 2:
			if !strings.Contains(told, "the woman at the crates: 12 of 20 hit points, armour class 11, hurt") {
				t.Errorf("the GM was told %q", told)
			}
			use("attack", swing(m{"against": "Currodze"}))
		case 3:
			if !strings.Contains(told, "3 of 20 hit points") {
				t.Errorf("then the GM was told %q", told)
			}
		}
	}}.play(t)
	if got := p.looked(); !slices.Equal(got, []string{game.Wounds, game.Barely}) {
		t.Errorf("she looked %q", got)
	}
	lasinne, her, ossara := strings.Join(p.told["Lasinne"], "\n"), strings.Join(p.told["Currodze"], "\n"), strings.Join(p.told["Ossara"], "\n")
	if !strings.Contains(lasinne, "is barely standing]") || !strings.Contains(her, "You're hurt") {
		t.Errorf("Lasinne was told %q, and she was told %q", lasinne, her)
	}
	if strings.Contains(ossara, "the woman at the crates is") {
		t.Errorf("Ossara wasn't said to see it: %q", ossara)
	}
	if strings.Contains(lasinne+her, "of 20") {
		t.Error("somebody was told a number")
	}
}

func TestFoesTheStoryIsDoneWithAreForgotten(t *testing.T) {
	foe := func(name string, left int) game.Event {
		return game.Event{Kind: game.Tough, Actor: game.GM, Text: name, Points: &game.Points{Left: left, Of: 9}, Need: 12}
	}
	her := game.Event{Kind: game.Tough, Actor: "cast/her", Points: &game.Points{Of: 9}, Need: 12}
	fought := []game.Event{{Kind: game.Session}, foe("a dog", 0), foe("the cat", 3), her}
	for _, c := range []struct {
		then game.Kind
		left int
	}{{game.Beat, 2}, {game.Session, 1}} {
		if got := game.Replay(append(slices.Clone(fought), game.Event{Kind: c.then})).Foes; len(got) != c.left {
			t.Errorf("after %s: %+v", c.then, got)
		}
	}
}

func TestThePageShowsHowAFoeLooks(t *testing.T) {
	p := fight{next: []string{"Lasinne"}, until: 2, rolls: []int{12, 1, 12, 1}, gm: onThe(1, func(use call) {
		use("enter", m{"who": "Currodze", "as": "the woman at the crates", "brief": "You mean them harm."})
		use("narrate", m{"text": "The woman at the crates lets go of a dog.", "to": []string{"everyone"}})
		use("foe", m{"who": "Currodze", "hit_points": 37, "armour": 11})
		use("foe", dog(37))
		use("attack", swing(m{"against": "Currodze"}))
		use("attack", swing(nil))
	})}.play(t)
	for _, e := range p.log.Events() {
		if e.Kind == game.Tough && !slices.Equal(e.SeenBy, []string{game.GM}) {
			t.Errorf("how much a foe has left is known to %v", e.SeenBy)
		}
	}
	page := serve(t, web.Config{Campaign: straightIn(t), Theme: theme(t), Events: p.log.Events})
	_, all := look(t, page.URL()+"events")
	ids := map[string]string{"": ""}
	for _, eyes := range all.Live.Eyes {
		ids[eyes.Name] = eyes.ID
	}
	for name, sees := range map[string]bool{"": true, "Drakkenne": true, "Lasinne": true, "Ossara": false} {
		sent, _ := look(t, page.URL()+"events?as="+ids[name])
		if regexp.MustCompile(`\b37\b`).MatchString(sent) {
			t.Errorf("%q is sent a number", name)
		}
		for _, want := range []string{`"fromName":"The black dog","how":"is hurt"`, `"fromName":"the woman at the crates","how":"is hurt"`, `"conditions":[{"name":"hurt"}]`} {
			if strings.Contains(sent, want) != sees {
				t.Errorf("%q: %s should be sent: %v", name, want, sees)
			}
		}
	}
}

// What's wrong with somebody tells on an attack whatever it's called, even if that
// sounds like a saving throw.
func TestAnAttackIsHamperedWhateverItsName(t *testing.T) {
	said := ""
	p := fight{next: []string{"Drakkenne"}, until: 2, rolls: []int{19, 2}, gm: onThe(1, func(use call) {
		use("foe", dog(12))
		use("condition", m{"who": "Drakkenne", "condition": game.Poisoned})
		said = use("attack", swing(m{"with": "Savage Bite"}))
	})}
	log := openLog(t)
	table := p.table(t, log, &trial{log: log, told: map[string][]string{}})
	for i, c := range table.Campaign.Party {
		if c.ID == "drakkenne" {
			table.Campaign.Party[i].Sheet.Attacks = append(slices.Clone(c.Sheet.Attacks), campaign.Attack{Name: "Savage Bite", Bonus: 5, Damage: "1d4"})
		}
	}
	play(t, table)
	if !strings.Contains(said, "disadvantage for being poisoned") || !strings.Contains(said, "It misses.") {
		t.Errorf("the GM was told %q", said)
	}
}
