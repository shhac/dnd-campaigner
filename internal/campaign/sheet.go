package campaign

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Sheet is the part of a character sheet the game does arithmetic with. The rest
// of the sheet is prose for the player.
type Sheet struct {
	Abilities map[string]int // modifiers, by STR, DEX and so on
	Saves     map[string]int
	Skills    map[string]int // listed bonuses, by lower-case skill
	Conflicts []Conflict

	unscored []string // skills listed without a bonus
}

// Conflict is one row of the Inner Conflict table: a d20 that settles what a
// torn character does.
type Conflict struct {
	When     string
	Outcomes []Outcome
	Why      string
}

// Outcome is what a range of rolls means.
type Outcome struct {
	Low, High int
	Means     string
}

// PlanConflict is the row rolled when a character is asked to go along with
// something.
const PlanConflict = "Going along with a plan"

// defaultConflicts serve a sheet with no table of its own. They lean towards
// friction, because a player model left alone agrees with everything.
var defaultConflicts = []Conflict{
	{When: "Feeling against sense", Outcomes: []Outcome{{1, 10, "feeling wins"}, {11, 20, "sense wins"}}},
	{When: PlanConflict, Outcomes: []Outcome{{1, 8, "objects"}, {9, 14, "agrees with a condition"}, {15, 20, "on board"}}},
	{When: "Committing to something big", Outcomes: []Outcome{{1, 9, "serious reservations"}, {10, 15, "names a price"}, {16, 20, "commits"}}},
}

var skillAbility = map[string]string{
	"acrobatics": "DEX", "animal handling": "WIS", "arcana": "INT", "athletics": "STR",
	"deception": "CHA", "history": "INT", "insight": "WIS", "intimidation": "CHA",
	"investigation": "INT", "medicine": "WIS", "nature": "INT", "perception": "WIS",
	"performance": "CHA", "persuasion": "CHA", "religion": "INT", "sleight of hand": "DEX",
	"stealth": "DEX", "survival": "WIS",
}

var abilityName = map[string]string{
	"strength": "STR", "dexterity": "DEX", "constitution": "CON",
	"intelligence": "INT", "wisdom": "WIS", "charisma": "CHA",
}

// Checks names every check a sheet can answer, for a tool's description.
func Checks() string {
	return strings.Join(slices.Sorted(maps.Keys(skillAbility)), ", ") + ", an ability such as strength, a save such as wisdom save, or a tool on their sheet"
}

// Modifier is the bonus for a skill, tool, ability or saving throw.
func (s Sheet) Modifier(check string) (int, error) {
	name := strings.Join(strings.Fields(strings.ToLower(check)), " ")
	if bonus, ok := s.Skills[name]; ok {
		return bonus, nil
	}
	if ability, ok := skillAbility[name]; ok {
		return s.Abilities[ability], nil
	}
	for _, ending := range []string{" saving throw", " save"} {
		if base, ok := strings.CutSuffix(name, ending); ok {
			if a, ok := ability(base); ok {
				return s.Saves[a], nil
			}
		}
	}
	if a, ok := ability(strings.TrimSuffix(name, " check")); ok {
		return s.Abilities[a], nil
	}
	return 0, fmt.Errorf("%q isn't a check. Use %s", check, Checks())
}

func ability(name string) (string, bool) {
	if short, ok := abilityName[name]; ok {
		return short, true
	}
	short := strings.ToUpper(name)
	return short, slices.Contains(abilityOrder, short)
}

// Conflict finds a row by its label.
func (s Sheet) Conflict(when string) (Conflict, bool) {
	i := slices.IndexFunc(s.Conflicts, func(c Conflict) bool { return strings.EqualFold(c.When, when) })
	if i < 0 {
		return Conflict{}, false
	}
	return s.Conflicts[i], true
}

// Plan is the row for going along with something, from the defaults if the
// sheet doesn't have one.
func (s Sheet) Plan() Conflict {
	if c, ok := s.Conflict(PlanConflict); ok {
		return c
	}
	return defaultConflicts[1]
}

// For is what a d20 roll means on this row.
func (c Conflict) For(roll int) string {
	for _, o := range c.Outcomes {
		if roll >= o.Low && roll <= o.High {
			return o.Means
		}
	}
	return ""
}

var (
	abilityOrder = []string{"STR", "DEX", "CON", "INT", "WIS", "CHA"}
	signed       = regexp.MustCompile(`[+-]\d+`)
	savePattern  = regexp.MustCompile(`\b(STR|DEX|CON|INT|WIS|CHA) ([+-]\d+)`)
	skillPattern = regexp.MustCompile(`^- ([^(+-][^(+]*?)\s*(?:\([A-Z]{3}\))?\s*([+-]\d+)`)
	cellPattern  = regexp.MustCompile(`^(\d+)(?:-(\d+))?:\s*(.+)$`)
)

// ParseSheet reads the numbers out of a character sheet.
func ParseSheet(text string) (Sheet, error) {
	s := Sheet{Abilities: map[string]int{}, Saves: map[string]int{}, Skills: map[string]int{}}
	for line := range strings.Lines(section(text, "Ability Scores")) {
		modifiers := signed.FindAllString(line, -1)
		if len(modifiers) != len(abilityOrder) {
			continue
		}
		for i, a := range abilityOrder {
			s.Abilities[a], _ = strconv.Atoi(modifiers[i])
		}
	}
	if len(s.Abilities) == 0 {
		return s, errors.New("the Ability Scores table has no row of six modifiers, such as +2 or -1")
	}
	for _, m := range savePattern.FindAllStringSubmatch(section(text, "Combat Stats"), -1) {
		s.Saves[m[1]], _ = strconv.Atoi(m[2])
	}
	if len(s.Saves) != len(abilityOrder) {
		return s, errors.New("Combat Stats doesn't list all six saving throws")
	}
	for line := range strings.Lines(section(text, "Skills")) {
		// An expertise is listed again with its higher bonus.
		if m := skillPattern.FindStringSubmatch(line); m != nil {
			name := strings.ToLower(m[1])
			bonus, _ := strconv.Atoi(m[2])
			s.Skills[name] = max(bonus, valueOr(s.Skills, name, bonus))
			continue
		}
		name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
		bare, _, _ := strings.Cut(name, " (")
		if _, known := skillAbility[strings.ToLower(bare)]; known {
			s.unscored = append(s.unscored, bare)
		}
	}
	conflicts, err := parseConflicts(section(text, "Inner Conflict"))
	s.Conflicts = conflicts
	return s, err
}

func valueOr(m map[string]int, key string, otherwise int) int {
	if v, ok := m[key]; ok {
		return v
	}
	return otherwise
}

func section(text, name string) string {
	_, after, found := strings.Cut("\n"+text, "\n## "+name+"\n")
	if !found {
		return ""
	}
	body, _, _ := strings.Cut(after, "\n## ")
	return body
}

func parseConflicts(table string) ([]Conflict, error) {
	var rows []Conflict
	for line := range strings.Lines(table) {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if !strings.HasPrefix(line, "|") || len(cells) != 5 {
			continue
		}
		when := strings.TrimSpace(cells[0])
		if when == "When" || strings.HasPrefix(when, "-") {
			continue
		}
		row := Conflict{When: when, Why: strings.TrimSpace(cells[4])}
		for _, cell := range cells[1:4] {
			cell = strings.TrimSpace(cell)
			if cell == "" {
				continue
			}
			o, err := parseOutcome(cell)
			if err != nil {
				return nil, fmt.Errorf("Inner Conflict, %q: %w", when, err)
			}
			row.Outcomes = append(row.Outcomes, o)
		}
		if err := row.covers(); err != nil {
			return nil, fmt.Errorf("Inner Conflict, %q: %w", when, err)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return defaultConflicts, nil
	}
	return rows, nil
}

func parseOutcome(cell string) (Outcome, error) {
	m := cellPattern.FindStringSubmatch(cell)
	if m == nil {
		return Outcome{}, fmt.Errorf("%q should look like \"1-8: objects\"", cell)
	}
	low, _ := strconv.Atoi(m[1])
	high := low
	if m[2] != "" {
		high, _ = strconv.Atoi(m[2])
	}
	return Outcome{Low: low, High: high, Means: m[3]}, nil
}

func (c Conflict) covers() error {
	next := 1
	for _, o := range c.Outcomes {
		if o.Low != next || o.High < o.Low {
			return fmt.Errorf("the ranges should run from 1 to 20 with no gaps, but %d-%d follows %d", o.Low, o.High, next-1)
		}
		next = o.High + 1
	}
	if next != 21 {
		return fmt.Errorf("the ranges stop at %d instead of 20", next-1)
	}
	return nil
}
