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

// Improvised is an attack with something that isn't on a sheet.
const Improvised = "improvised"

// Improvise is what somebody can do with a fist, a chair or a bottle: they have only
// their strength, and it does little harm.
func (s Sheet) Improvise(with string) Attack {
	strength := s.Abilities["STR"]
	damage := "1d4"
	if strength != 0 {
		damage += fmt.Sprintf("%+d", strength)
	}
	return Attack{Name: with, Bonus: strength, Damage: damage}
}

// Checks names every check a sheet can answer, for a tool's description.
func Checks() string {
	return strings.Join(slices.Sorted(maps.Keys(skillAbility)), ", ") + ", an ability such as strength, a save such as wisdom save, a tool or an attack on their sheet, or " + Improvised + " for attacking with a fist or whatever comes to hand"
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
	listed[Improvised] = ""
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
	if name == Improvised {
		return s.Improvise(name).Bonus, nil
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

var (
	abilityOrder  = []string{"STR", "DEX", "CON", "INT", "WIS", "CHA"}
	signed        = regexp.MustCompile(`[+-]\d+`)
	savePattern   = regexp.MustCompile(`\b(STR|DEX|CON|INT|WIS|CHA) ([+-]\d+)`)
	skillPattern  = regexp.MustCompile(`^- ([^(+-][^(+]*?)\s*(?:\([A-Z]{3}\))?\s*([+-]\d+)`)
	attackPattern = regexp.MustCompile(`^\| ([^|*]+?) \| ([+-]\d+) \|(?: *(\d*d\d+(?:[+-]\d+)?|\d+)\b)?`)
	armourPattern = regexp.MustCompile(`\*\*Armor Class\*\* \| (\d+)`)
	pointsPattern = regexp.MustCompile(`\*\*Hit Points\*\* \| (\d+)/(\d+)`)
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
	var unmended, unanswered []string
	s.Cures, unmended = parseCures(text, s)
	s.Reactions, unanswered = parseReactions(text, s)
	s.problems = s.shortcomings(text, unmended, unanswered)
	if s.Secrets, err = parseSecrets(text); err != nil {
		return s, err
	}
	s.Conflicts, err = parseConflicts(section(text, innerConflict))
	return s, err
}

// shortcomings is what the table can't make sense of, and so can't do for them. A
// sheet can still be played with. The unmended are cures that don't say how much
// they give back, and the unanswered are reactions that don't say what they do.
func (s Sheet) shortcomings(text string, unmended, unanswered []string) []string {
	var all []string
	for _, name := range unmended {
		all = append(all, fmt.Sprintf("says that %s gives hit points back, but not in a way the table can do for them. Write how many like \"restores 1d6+2 hit points\"", name))
	}
	for _, name := range unanswered {
		all = append(all, fmt.Sprintf("has %s as a reaction, but the table can't tell which die it takes off an attack. Name what it spends just as it is in %s, and give that a die, such as \"d6\", in its own feature", name, runsOut))
	}
	for _, a := range s.Attacks {
		if a.Damage == "" {
			all = append(all, fmt.Sprintf("doesn't say what %s does in the Damage column, written like \"1d6+2 piercing\", so the table can't tell how much it hurts", a.Name))
		}
	}
	if s.Armour < 1 {
		all = append(all, "has no Armor Class in the Combat Stats, written like 14, so the table can't tell whether an attack lands")
	}
	if strings.Contains(text, "\n### Spell Slots") {
		all = append(all, "has a table of Spell Slots, which nothing counts. List them in "+runsOut+", such as \"1st-level spell slots\"")
	}
	return all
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

func (m Character) equipment() string {
	things, _, _ := strings.Cut(section(m.sheet.Text, "Equipment"), "\n### Currency\n")
	return things
}

// Lots is whatever their sheet says they began with several of, such as "10 torches".
func (m Character) Lots() []string { return game.LotOf.FindAllString(m.equipment(), -1) }

// Began finds something somebody started with on their sheet, by what they'd call
// it.
func (m Character) Began(name string) bool {
	for line := range strings.Lines(m.equipment()) {
		if !strings.HasPrefix(line, "#") && game.Within(game.Words(name), game.Words(line)) {
			return true
		}
	}
	return false
}
