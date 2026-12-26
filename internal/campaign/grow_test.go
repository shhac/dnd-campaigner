package campaign

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func everybody(t *testing.T) []Character {
	t.Helper()
	dirs, _ := filepath.Glob("../../campaigns/*/campaign.json")
	var all []Character
	for _, d := range dirs {
		c, err := Load(filepath.Dir(d))
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, c.Party...)
	}
	if len(all) < 30 {
		t.Fatalf("only %d characters", len(all))
	}
	return all
}

func called(t *testing.T, id string) Character {
	t.Helper()
	all := everybody(t)
	i := slices.IndexFunc(all, func(m Character) bool { return m.ID == id })
	return all[i]
}

// Every sheet in every campaign can be written to, all the way up, and still adds
// up by the rules afterwards.
func TestEverybodyCanGoAllTheWayUp(t *testing.T) {
	for _, m := range everybody(t) {
		spells := m.Slots()
		for m.Level() < topLevel {
			next, err := m.Next()
			if err != nil {
				t.Fatalf("%s: %v", m.ID, err)
			}
			was := m
			if m, err = m.Grow(next); err != nil {
				t.Fatalf("%s: %v", m.ID, err)
			}
			if m.Level() != was.Level()+1 || m.Sheet.HitPoints != was.Sheet.HitPoints+next.HitPoints || next.HitPoints < 1 {
				t.Fatalf("%s is level %d with %d hit points, after %d and %+v", m.ID, m.Level(), m.Sheet.HitPoints, was.Sheet.HitPoints, next)
			}
			if m.Slots() != spells {
				t.Errorf("%s at level %d has slots %v", m.ID, m.Level(), m.slotted())
			}
			if dice, _ := m.Sheet.Find(hitDice); dice.Of != m.Level() {
				t.Errorf("%s has %d hit dice at level %d", m.ID, dice.Of, m.Level())
			}
			more := proficiency(m.Level()) - proficiency(was.Level())
			for _, all := range [][2]map[string]int{{was.Sheet.Saves, m.Sheet.Saves}, {was.Sheet.Skills, m.Sheet.Skills}} {
				for name, before := range all[0] {
					if up := all[1][name] - before; up < 0 || up > 2*more {
						t.Errorf("%s at level %d: %s goes from %d to %d", m.ID, m.Level(), name, before, all[1][name])
					}
				}
			}
			for i, a := range was.Sheet.Attacks {
				if got := m.Sheet.Attacks[i].Bonus; got != a.Bonus+more {
					t.Errorf("%s at level %d: %s goes from %d to %d", m.ID, m.Level(), a.Name, a.Bonus, got)
				}
			}
		}
		if _, err := m.Next(); err == nil {
			t.Errorf("%s goes past level %d", m.ID, topLevel)
		}
	}
}

// changes are the lines of a sheet that are new.
func changes(before, after Character) []string {
	old := strings.Split(before.sheet.Text, "\n")
	var all []string
	for line := range strings.SplitSeq(after.sheet.Text, "\n") {
		if !slices.Contains(old, line) {
			all = append(all, line)
		}
	}
	return all
}

func TestALevelChangesAllThatComesOfIt(t *testing.T) {
	grown := func(m Character, more game.Growth) Character {
		next, err := m.Next()
		if err != nil {
			t.Fatal(err)
		}
		g := m.With(next, more)
		if err := m.Allowed(g); err != nil {
			t.Fatal(err)
		}
		m, err = m.Grow(g)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	for id, c := range map[string]struct {
		more []game.Growth
		want []string
	}{
		"wenna-carthew": {[]game.Growth{{Abilities: map[string]int{"WIS": 2}, Skills: []string{"Nature", "Medicine"}, Limits: []game.Limit{{Name: "Banking down", Of: 3, Back: "short rest"}, {Name: "Second breath", Of: 1, Back: "long rest"}}}}, []string{
			"| **Level** | 4 |", "| 13 | 14 | 15 | 11 | 18 | 9 |", "| +1 | +2 | +2 | +0 | +4 | -1 |",
			"| **Hit Points** | 31/31 |", "| **Hit Dice** | 4d8 |", "- STR +1 | DEX +2 | CON +2 | INT +2 | WIS +6 | CHA -1",
			"| Produce Flame | +6 | 1d8 fire | 30 ft |", "- Medicine (WIS) +8", "- Perception (WIS) +6", "- Herbalism kit (WIS) +6", "- Nature (INT) +2",
			"**Spell Save DC**: 14", "**Spell Attack Bonus**: +6", "| 2nd-level spell slots | 3 | long rest |", "| Banking down | 3 | short rest |", "| Second breath | 1 | long rest |",
		}},
		// Hardier counts for every level she's had, and strength in the axe.
		"loveday-angove": {[]game.Growth{{Abilities: map[string]int{"CON": 1, "STR": 1}}}, []string{
			"| **Level** | 4 |", "| 17 | 11 | 16 | 9 | 14 | 13 |", "| +3 | +0 | +3 | -1 | +2 | +1 |", "| **Hit Points** | 40/40 |", "| **Hit Dice** | 4d10 |",
			"- STR +5 | DEX +0 | CON +5 | INT -1 | WIS +2 | CHA +1",
		}},
		"dawit-tessem": {[]game.Growth{{Abilities: map[string]int{"STR": 2}}, {Gains: []game.Gain{{Name: "Extra Attack", Text: "He attacks twice."}, {Name: "Superiority Dice", Text: "Four of them, d8."}}}}, []string{
			"| **Level** | 5 |", "| **Proficiency Bonus** | +3 |", "| Longsword | +7 | 1d8+6 slashing | Versatile (two-handed, 1d10+4, without Dueling); Dueling +2 included |",
			"| Handaxe (thrown) | +7 | 1d6+4 slashing | Range 20/60 |", "| Unarmed Strike | +7 | 5 bludgeoning | Street fighter |",
			"- **Extra Attack** (level 5): He attacks twice.", "- **Superiority Dice** (level 5): Four of them, d8.",
		}},
		"theodarrhe-nocenne": {[]game.Growth{{Abilities: map[string]int{"CHA": 2}}, {}}, []string{
			"| 3rd-level spell slots | 2 | short rest |", "**Spell Save DC**: 15",
		}},
	} {
		before := called(t, id)
		after := before
		for _, g := range c.more {
			after = grown(after, g)
		}
		got := changes(before, after)
		for _, want := range c.want {
			if !slices.Contains(got, want) {
				t.Errorf("%s has no %q in\n%s", id, want, strings.Join(got, "\n"))
			}
		}
		if id != "theodarrhe-nocenne" && id != "dawit-tessem" && len(got) != len(c.want) {
			t.Errorf("%s has %d changes, not %d:\n%s", id, len(got), len(c.want), strings.Join(got, "\n"))
		}
	}
}

func TestOnlyWhatALevelBringsIsAllowed(t *testing.T) {
	m := called(t, "wenna-carthew")
	next, _ := m.Next()
	for name, c := range map[string]struct {
		more game.Growth
		says string
	}{
		"nothing":        {game.Growth{}, ""},
		"two points":     {game.Growth{Abilities: map[string]int{"WIS": 1, "DEX": 1}}, ""},
		"three":          {game.Growth{Abilities: map[string]int{"WIS": 2, "DEX": 1}}, "2 in all"},
		"down":           {game.Growth{Abilities: map[string]int{"WIS": -1}}, "can go up"},
		"luck":           {game.Growth{Abilities: map[string]int{"LCK": 1}}, "isn't an ability"},
		"no such skill":  {game.Growth{Skills: []string{"Plumbing"}}, "isn't a skill"},
		"nothing there":  {game.Growth{Gains: []game.Gain{{Name: "A", Text: "B", Replaces: "Wild Shape"}}}, "take its place"},
		"in its place":   {game.Growth{Gains: []game.Gain{{Name: "A", Text: "B", Replaces: "The draw"}}}, ""},
		"breaks a table": {game.Growth{Gains: []game.Gain{{Name: "A", Text: "B\n## Skills"}}}, "one line"},
	} {
		err := m.Allowed(m.With(next, c.more))
		if (err == nil) != (c.says == "") || err != nil && !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if m, err := m.Grow(next); err != nil || m.Improves(5) {
		t.Error("abilities go up at level 5", err)
	} else if five, _ := m.Next(); m.Allowed(m.With(five, game.Growth{Abilities: map[string]int{"WIS": 2}})) == nil {
		t.Error("they went up all the same")
	}
}

func TestACampaignHasEverybodyAsPlayMadeThem(t *testing.T) {
	c, err := Load("../../campaigns/banked-fires")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := c.Character("wenna-carthew")
	next, _ := m.Next()
	s := game.Replay([]game.Event{{Kind: game.Reached}, {Kind: game.Grew, Actor: m.ID, Growth: &next}})
	now := c.Grown(s)
	grown, _ := now.Character(m.ID)
	d, _ := now.doc("party/wenna-carthew/sheet.md")
	mine := now.ForPlayer(m.ID, game.Told)
	if grown.Level() != 4 || !strings.Contains(d.Text, "| **Level** | 4 |") || !slices.Contains(mine, grown.sheet) {
		t.Errorf("level %d, in %d pages", grown.Level(), len(mine))
	}
	if again, _ := c.Character(m.ID); again.Level() != 3 {
		t.Error("the campaign itself was changed")
	}
	if got := grown.Count(s, grown.Sheet.Counts[1]); got.Of != 3 || got.Now != 3 {
		t.Errorf("%+v", got)
	}
}
