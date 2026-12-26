package campaign

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// This file is what a level brings by the rules of the game, whoever it's for.
// What their own class makes of it is up to whoever offers it.

const (
	topLevel   = 20
	topAbility = 20
	// raised is how many points of ability an improvement is worth.
	raised = 2
)

func proficiency(level int) int { return 2 + (level-1)/4 }

// casting is how a class comes by its spell slots.
type casting int

const (
	unknown casting = iota // or none
	full
	half
	pact
)

var castings = map[string]casting{
	"bard": full, "cleric": full, "druid": full, "sorcerer": full, "wizard": full,
	"paladin": half, "ranger": half, "artificer": half, "warlock": pact,
}

// fullSlots are how many of each level a full caster has, by their own level.
var fullSlots = [topLevel][]int{
	{2}, {3}, {4, 2}, {4, 3}, {4, 3, 2}, {4, 3, 3}, {4, 3, 3, 1}, {4, 3, 3, 2}, {4, 3, 3, 3, 1}, {4, 3, 3, 3, 2},
	{4, 3, 3, 3, 2, 1}, {4, 3, 3, 3, 2, 1}, {4, 3, 3, 3, 2, 1, 1}, {4, 3, 3, 3, 2, 1, 1}, {4, 3, 3, 3, 2, 1, 1, 1}, {4, 3, 3, 3, 2, 1, 1, 1},
	{4, 3, 3, 3, 2, 1, 1, 1, 1}, {4, 3, 3, 3, 3, 1, 1, 1, 1}, {4, 3, 3, 3, 3, 2, 1, 1, 1}, {4, 3, 3, 3, 3, 2, 2, 1, 1},
}

// slots are how many of each level somebody has, from the first.
func (k casting) slots(level int) []int {
	switch k {
	case full:
		return fullSlots[level-1]
	case half:
		return fullSlots[(level+1)/2-1]
	case pact:
		many := 2
		switch {
		case level == 1:
			many = 1
		case level >= 17:
			many = 4
		case level >= 11:
			many = 3
		}
		return append(make([]int, min((level+1)/2, 5)-1), many)
	}
	return nil
}

var ordinals = []string{"1st", "2nd", "3rd", "4th", "5th", "6th", "7th", "8th", "9th"}

func slotName(level int) string { return ordinals[level-1] + "-level spell slots" }

// Level is what they are now, or 0 if their sheet doesn't say.
func (m Character) Level() int {
	level, _ := strconv.Atoi(m.Fact("Level"))
	return level
}

// Bonus is their bonus for a check, with these skills counted as ones that they're
// proficient in for now.
func (m Character) Bonus(check string, gained []string) (int, error) {
	bonus, err := m.Sheet.Modifier(check)
	if err != nil {
		return 0, err
	}
	name := strings.Join(strings.Fields(strings.ToLower(check)), " ")
	of, isSkill := skillAbility[name]
	if !isSkill || !slices.Contains(gained, name) {
		return bonus, nil
	}
	return max(bonus, m.Sheet.Abilities[of]+proficiency(max(1, m.Level()))), nil
}

// class is the first word of theirs, which is all that the rules go by.
func (m Character) class() string {
	name, _, _ := strings.Cut(strings.ToLower(m.Fact("Class")), " ")
	return name
}

// Improves is whether everybody of their class becomes better at something in
// general when they reach a level.
func (m Character) Improves(level int) bool {
	at := []int{4, 8, 12, 16, 19}
	switch m.class() {
	case "fighter":
		at = append(at, 6, 14)
	case "rogue":
		at = append(at, 10)
	}
	return slices.Contains(at, level)
}

// slotted is how many spell slots of each level they have now.
func (m Character) slotted() []int {
	var all []int
	for _, c := range m.Sheet.Counts {
		if c.Slot == 0 {
			continue
		}
		for len(all) < c.Slot {
			all = append(all, 0)
		}
		all[c.Slot-1] = c.Of
	}
	return all
}

// Slots is whether the rules say what spell slots they have. A class that was
// made up for a campaign has whatever its sheet gives it.
func (m Character) Slots() bool {
	kind := castings[m.class()]
	return kind != unknown && m.Level() > 0 && slices.Equal(kind.slots(m.Level()), m.slotted())
}

// Next is what the rules give them for their next level, without anything of
// their class's own.
func (m Character) Next() (game.Growth, error) {
	level := m.Level() + 1
	if level < 2 || level > topLevel {
		return game.Growth{}, fmt.Errorf("%s can't go up from level %d", m.Name, level-1)
	}
	dice, ok := m.Sheet.Find(hitDice)
	if !ok {
		return game.Growth{}, fmt.Errorf("%s has no Hit Dice", m.Name)
	}
	usual := dice.Sides/2 + 1
	g := game.Growth{Level: level, HitPoints: max(1, usual+m.Sheet.Abilities["CON"])}
	// Whatever they have beyond that comes from something that toughens them a
	// little at every level.
	if extra := m.Sheet.HitPoints - dice.Sides - (level-2)*usual - (level-1)*m.Sheet.Abilities["CON"]; extra > 0 && extra%(level-1) == 0 {
		g.HitPoints += extra / (level - 1)
	}
	if !m.Slots() {
		return g, nil
	}
	kind := castings[m.class()]
	had, has := kind.slots(level-1), kind.slots(level)
	back := "long rest"
	if kind == pact {
		back = "short rest"
	}
	for i := range max(len(had), len(has)) {
		if a, b := at(had, i), at(has, i); a != b {
			g.Limits = append(g.Limits, game.Limit{Name: slotName(i + 1), Of: b, Back: back})
		}
	}
	return g, nil
}

func at(all []int, i int) int {
	if i >= len(all) {
		return 0
	}
	return all[i]
}

// With is a level with something more that comes of it. Being hardier counts for
// every level they've had.
func (m Character) With(next, more game.Growth) game.Growth {
	next.Abilities, next.Skills = more.Abilities, more.Skills
	next.Gains = slices.Concat(next.Gains, more.Gains)
	next.Limits = slices.Concat(next.Limits, more.Limits)
	score := m.score("CON")
	next.HitPoints += next.Level * (modifier(score+more.Abilities["CON"]) - modifier(score))
	return next
}

func modifier(score int) int { return score/2 - 5 }

// Allowed is why somebody can't go up a level like this, if they can't.
func (m Character) Allowed(g game.Growth) error {
	points := 0
	for a, n := range g.Abilities {
		if !slices.Contains(abilityOrder, a) || n < 1 {
			return fmt.Errorf("%q isn't an ability that can go up by %d. Use STR, DEX, CON, INT, WIS or CHA", a, n)
		}
		if m.score(a)+n > topAbility {
			return fmt.Errorf("%s is %d already, and can't go past %d", a, m.score(a), topAbility)
		}
		points += n
	}
	switch {
	case points > 0 && !m.Improves(g.Level):
		return fmt.Errorf("abilities don't go up at level %d", g.Level)
	case points > raised:
		return fmt.Errorf("abilities go up by %d in all, not %d", raised, points)
	}
	_, err := m.Grow(g)
	return err
}

// Page is their whole sheet.
func (m Character) Page() string { return m.sheet.Text }

// Plainly is how anybody could go up a level when nobody is there to say what
// their class makes of it: better at one of the two things they're best at.
func (m Character) Plainly(next game.Growth) []game.Way {
	if !m.Improves(next.Level) {
		return []game.Way{{Growth: next}}
	}
	best := slices.SortedStableFunc(slices.Values(abilityOrder), func(a, b string) int { return m.score(b) - m.score(a) })
	var ways []game.Way
	for _, a := range best {
		if by := min(raised, topAbility-m.score(a)); by > 0 && len(ways) < 2 {
			ways = append(ways, game.Way{Name: "More " + longName(a), Growth: m.With(next, game.Growth{Abilities: map[string]int{a: by}})})
		}
	}
	if len(ways) == 0 {
		return []game.Way{{Growth: next}}
	}
	return ways
}

func longName(short string) string {
	for name, s := range abilityName {
		if s == short {
			return name
		}
	}
	return short
}

// Difference is something about them that a level changes.
type Difference struct {
	What string `json:"what"`
	From string `json:"from,omitempty"`
	To   string `json:"to"`
}

// Differences are the numbers that aren't what they were, those that matter to
// everybody first.
func (m Character) Differences(now Character) []Difference {
	var all []Difference
	note := func(what, from, to string) {
		if from != to {
			all = append(all, Difference{what, from, to})
		}
	}
	plain := func(cell string) string { first, _, _ := strings.Cut(cell, " "); return first }
	note("Hit points", strconv.Itoa(m.Sheet.HitPoints), strconv.Itoa(now.Sheet.HitPoints))
	for i, a := range abilityOrder {
		note(capital(abilities[i]), strconv.Itoa(m.score(a)), strconv.Itoa(now.score(a)))
	}
	note("Armour class", plain(m.Fact("Armor Class")), plain(now.Fact("Armor Class")))
	note("Proficiency bonus", m.Fact("Proficiency Bonus"), now.Fact("Proficiency Bonus"))
	for _, c := range now.Sheet.Counts {
		if before, _ := m.Sheet.Find(c.Name); c.Usable() && before.Of != c.Of {
			had := ""
			if before.Of > 0 {
				had = strconv.Itoa(before.Of)
			}
			note(capital(c.Name), had, strconv.Itoa(c.Of))
		}
	}
	for i, a := range now.Sheet.Attacks {
		note(a.Name, bonus(m.Sheet.Attacks[i].Bonus), bonus(a.Bonus))
	}
	for _, name := range slices.Sorted(maps.Keys(now.Sheet.Skills)) {
		before, _ := m.Sheet.Modifier(name)
		note(capital(name), bonus(before), bonus(now.Sheet.Skills[name]))
	}
	return all
}
