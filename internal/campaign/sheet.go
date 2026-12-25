package campaign

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// Sheet is the part of a character sheet the game does arithmetic with. The rest
// of the sheet is prose for the player.
type Sheet struct {
	Abilities map[string]int // modifiers, by STR, DEX and so on
	Saves     map[string]int
	Skills    map[string]int // listed bonuses, by lower-case skill
	Attacks   []Attack
	Conflicts []Conflict
	Secrets   []game.Secret
	// Left and HitPoints are how many hit points they start with, and at most.
	Left, HitPoints int
	// Counts is what they use up, what builds up in them, and their hit dice.
	Counts []Counted
	Cures  []Cure
	// Reactions are what they can do just as an attack lands, and Armour is what
	// one has to reach.
	Reactions []Reaction
	Armour    int

	unscored []string // skills listed without a bonus
	problems []string // what else the table couldn't make sense of
}

// Attack is a weapon or a spell they aim, its bonus to hit, and what it does.
type Attack struct {
	Name   string
	Bonus  int
	Damage string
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

// SkillNames are the skills that everybody has, in lower case.
func SkillNames() []string { return slices.Sorted(maps.Keys(skillAbility)) }

var skillAbility = map[string]string{
	"acrobatics": "DEX", "animal handling": "WIS", "arcana": "INT", "athletics": "STR",
	"deception": "CHA", "history": "INT", "insight": "WIS", "intimidation": "CHA",
	"investigation": "INT", "medicine": "WIS", "nature": "INT", "perception": "WIS",
	"performance": "CHA", "persuasion": "CHA", "religion": "INT", "sleight of hand": "DEX",
	"stealth": "DEX", "survival": "WIS",
}

var abilities = []string{"strength", "dexterity", "constitution", "intelligence", "wisdom", "charisma"}

var abilityName = map[string]string{
	"strength": "STR", "dexterity": "DEX", "constitution": "CON",
	"intelligence": "INT", "wisdom": "WIS", "charisma": "CHA",
}

// Checks names every check a sheet can answer, for a tool's description.
func Checks() string {
	return strings.Join(slices.Sorted(maps.Keys(skillAbility)), ", ") + ", an ability such as strength, a save such as wisdom save, or a tool or an attack on their sheet"
}

// uncertain are checks that somebody can fail without knowing it: they'd think
// there was nothing there, or that nobody had seen them.
var uncertain = []string{"insight", "investigation", "perception", "stealth"}

// Uncertain is whether how close a check came would tell somebody something they
// couldn't know.
func Uncertain(check string) bool {
	return slices.Contains(uncertain, strings.ToLower(strings.TrimSpace(check)))
}

// Everything is each check this character can try, those they are good at first.
func (s Sheet) Everything() []string {
	listed := maps.Clone(skillAbility)
	for name := range s.Skills {
		listed[name] = ""
	}
	for _, a := range s.Attacks {
		listed[strings.ToLower(a.Name)] = ""
	}
	bonus := func(name string) int { b, _ := s.Modifier(name); return b }
	all := slices.SortedFunc(maps.Keys(listed), func(a, b string) int {
		return cmp.Or(cmp.Compare(bonus(b), bonus(a)), cmp.Compare(a, b))
	})
	for _, ending := range []string{"", " save"} {
		for _, a := range abilities {
			all = append(all, a+ending)
		}
	}
	return all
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
	if a, ok := s.Attack(name); ok {
		return a.Bonus, nil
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

// Attack finds one of their attacks by its name, or by what it's called apart from
// anything in brackets.
func (s Sheet) Attack(name string) (Attack, bool) {
	plain := func(name string) string {
		short, _, _ := strings.Cut(name, " (")
		return strings.TrimSpace(short)
	}
	i := slices.IndexFunc(s.Attacks, func(a Attack) bool { return strings.EqualFold(a.Name, name) })
	if i < 0 {
		i = slices.IndexFunc(s.Attacks, func(a Attack) bool { return strings.EqualFold(plain(a.Name), plain(name)) })
	}
	if i < 0 {
		return Attack{}, false
	}
	return s.Attacks[i], true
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
	abilityOrder  = []string{"STR", "DEX", "CON", "INT", "WIS", "CHA"}
	signed        = regexp.MustCompile(`[+-]\d+`)
	savePattern   = regexp.MustCompile(`\b(STR|DEX|CON|INT|WIS|CHA) ([+-]\d+)`)
	skillPattern  = regexp.MustCompile(`^- ([^(+-][^(+]*?)\s*(?:\([A-Z]{3}\))?\s*([+-]\d+)`)
	attackPattern = regexp.MustCompile(`^\| ([^|*]+?) \| ([+-]\d+) \|(?: *(\d*d\d+(?:[+-]\d+)?|\d+)\b)?`)
	armourPattern = regexp.MustCompile(`\*\*Armor Class\*\* \| (\d+)`)
	pointsPattern = regexp.MustCompile(`\*\*Hit Points\*\* \| (\d+)/(\d+)`)
	cellPattern   = regexp.MustCompile(`^(\d+)(?:-(\d+))?:\s*(.+)$`)
)

// ParseSheet reads the numbers out of a character sheet.
func ParseSheet(text string) (Sheet, error) {
	s := Sheet{Abilities: map[string]int{}, Saves: map[string]int{}}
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
	combat := section(text, "Combat Stats")
	for _, m := range savePattern.FindAllStringSubmatch(combat, -1) {
		s.Saves[m[1]], _ = strconv.Atoi(m[2])
	}
	if len(s.Saves) != len(abilityOrder) {
		return s, errors.New("the Combat Stats don't list all six saving throws")
	}
	if m := pointsPattern.FindStringSubmatch(combat); m != nil {
		s.Left, _ = strconv.Atoi(m[1])
		s.HitPoints, _ = strconv.Atoi(m[2])
	}
	if s.HitPoints < 1 || s.Left > s.HitPoints {
		return s, errors.New("the Combat Stats need Hit Points, written like 11/11")
	}
	if m := armourPattern.FindStringSubmatch(combat); m != nil {
		s.Armour, _ = strconv.Atoi(m[1])
	}
	s.Attacks = parseAttacks(combat)
	s.Skills, s.unscored = parseSkills(section(text, "Skills"))
	var err error
	if s.Counts, err = parseCounts(text); err != nil {
		return s, err
	}
	cures, unclear := parseCures(text, s)
	s.Cures = cures
	for _, name := range unclear {
		s.problems = append(s.problems, fmt.Sprintf("says that %s gives hit points back, but not in a way the table can do for them. Write how many like \"restores 1d6+2 hit points\"", name))
	}
	reactions, unclear := parseReactions(text, s)
	s.Reactions = reactions
	for _, name := range unclear {
		s.problems = append(s.problems, fmt.Sprintf("has %s as a reaction, but the table can't tell which die it takes off an attack. Name what it spends just as it is in %s, and give that a die, such as \"d6\", in its own feature", name, runsOut))
	}
	for _, a := range s.Attacks {
		if a.Damage == "" {
			s.problems = append(s.problems, fmt.Sprintf("doesn't say what %s does in the Damage column, written like \"1d6+2 piercing\", so the table can't tell how much it hurts", a.Name))
		}
	}
	if s.Armour < 1 {
		s.problems = append(s.problems, "has no Armor Class in the Combat Stats, written like 14, so the table can't tell whether an attack lands")
	}
	if strings.Contains(text, "\n### Spell Slots") {
		s.problems = append(s.problems, "has a table of Spell Slots, which nothing counts. List them in "+runsOut+", such as \"1st-level spell slots\"")
	}
	if s.Secrets, err = parseSecrets(text); err != nil {
		return s, err
	}
	s.Conflicts, err = parseConflicts(section(text, innerConflict))
	return s, err
}

// parseAttacks reads whatever they can hit somebody with. The other rows with a
// bonus, such as initiative, have their names in bold.
func parseAttacks(combat string) []Attack {
	var attacks []Attack
	for line := range strings.Lines(combat) {
		if m := attackPattern.FindStringSubmatch(line); m != nil {
			bonus, _ := strconv.Atoi(m[2])
			attacks = append(attacks, Attack{Name: m[1], Bonus: bonus, Damage: m[3]})
		}
	}
	return attacks
}

// parseSkills reads each listed skill's bonus, and which skills lack one. An
// expertise is listed again with its higher bonus, so the higher one counts.
func parseSkills(list string) (bonuses map[string]int, unscored []string) {
	bonuses = map[string]int{}
	for line := range strings.Lines(list) {
		if m := skillPattern.FindStringSubmatch(line); m != nil {
			name := strings.ToLower(m[1])
			bonus, _ := strconv.Atoi(m[2])
			if known, listed := bonuses[name]; !listed || bonus > known {
				bonuses[name] = bonus
			}
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "- "), " (")
		if _, known := skillAbility[strings.ToLower(name)]; known {
			unscored = append(unscored, name)
		}
	}
	return bonuses, unscored
}

// Fact is a row of the sheet's tables, such as Class or Hit Points, as it is
// written there.
func (m Character) Fact(row string) string {
	for line := range strings.Lines(m.sheet.Text) {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(cells) == 2 && strings.Trim(cells[0], " *") == row {
			return strings.TrimSpace(cells[1])
		}
	}
	return ""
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
				return nil, fmt.Errorf("in Inner Conflict, %q: %w", when, err)
			}
			row.Outcomes = append(row.Outcomes, o)
		}
		if err := row.covers(); err != nil {
			return nil, fmt.Errorf("in Inner Conflict, %q: %w", when, err)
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

// Began finds something somebody started with on their sheet, by what they'd call
// it.
func (m Character) Began(name string) bool {
	things, _, _ := strings.Cut(section(m.sheet.Text, "Equipment"), "\n### Currency\n")
	for line := range strings.Lines(things) {
		if !strings.HasPrefix(line, "#") && game.Within(game.Words(name), game.Words(line)) {
			return true
		}
	}
	return false
}
