package campaign

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Cure is something on a sheet that gives hit points back, so that the table can
// do what the sheet says and nobody has to remember to.
type Cure struct {
	Name string
	// Uses is what it takes one of, by the name it's counted by. A spell takes a
	// slot of Slot or higher, and gives Dice more for each level above that.
	Uses string
	Slot int
	Dice string
	Plus int
	// Theirs is whether it also gives as many as the hit dice of whoever is helped.
	Theirs bool
	// Pool is whether each one used gives one back, so there are no dice.
	Pool bool
	// Self is whether it helps nobody else, and Once whether somebody it has
	// helped has to rest before it can again.
	Self, Once bool
	// Fullest is whether the dice are as high as they go for somebody who is down.
	Fullest bool
	Most    int // how many people it helps at once
}

// Spell is whether it's cast.
func (c Cure) Spell() bool { return c.Slot > 0 }

const layOnHands = "Lay on Hands"

// healing are the spells that do nothing but give hit points back.
var healing = []Cure{
	{Name: "Cure Wounds", Slot: 1, Dice: "1d8", Most: 1},
	{Name: "Healing Word", Slot: 1, Dice: "1d4", Most: 1},
	{Name: "Prayer of Healing", Slot: 2, Dice: "2d8", Most: 6},
	{Name: "Mass Healing Word", Slot: 3, Dice: "1d4", Most: 6},
	{Name: "Mass Cure Wounds", Slot: 5, Dice: "3d8", Most: 6},
}

var (
	featurePattern = regexp.MustCompile(`^- \*\*(.+?)\*\*(.*)$`)
	givesBack      = regexp.MustCompile(`(?i)\b(regain|restor)\w*\s+(\d*d\d+)\s*(?:\+\s*([\w ]*?))?\s*(?:HP|hit points?)\b`)
	mentionsPoints = regexp.MustCompile(`(?i)\b(?:regain|restor|heal)\w*\s+[^.;]*\b(?:HP|hit points?)\b`)
	eachRest       = regexp.MustCompile(`(?i)\bonce per\b[^.]*\brest\b`)
	eachPerson     = regexp.MustCompile(`(?i)\b(?:person|creature)\b[^.]*\bonce per\b[^.]*\brest\b`)
	hisOwnDice     = regexp.MustCompile(`(?i)number of hit dice`)
	extraAtRest    = regexp.MustCompile(`(?i)\bregains?\s+(?:an\s+)?extra\s+(\d*d\d+)`)
	levelPattern   = regexp.MustCompile(`\*\*Level\*\* \| (\d+)`)
	// standsUp is a feature that keeps somebody on their feet.
	standsUp = regexp.MustCompile(`(?i)\breduced to 0 hit points\b[^.]*\bdrop to 1\b`)
)

// feature is one of a sheet's bullets, with whatever is indented under it.
type feature struct{ name, text string }

func features(text string) []feature {
	var all []feature
	for line := range strings.Lines(section(text, "Features & Traits")) {
		line = strings.TrimRight(line, "\n")
		if m := featurePattern.FindStringSubmatch(line); m != nil {
			all = append(all, feature{m[1], strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m[2]), ":"))})
		} else if len(all) > 0 && strings.HasPrefix(line, "  ") {
			all[len(all)-1].text += "\n" + strings.TrimSpace(line)
		}
	}
	return all
}

// parseCures finds everything on a sheet that gives hit points back, and what
// seems to without saying how many.
func parseCures(text string, s Sheet) (all []Cure, unclear []string) {
	known := features(text)
	for _, f := range known {
		c, ok := s.cure(text, f)
		switch {
		case ok:
			all = append(all, c)
		case mentionsPoints.MatchString(f.text) && !extraAtRest.MatchString(f.text) && !standsUp.MatchString(f.text) && !strings.Contains(strings.ToLower(f.text), "healing spell"):
			unclear = append(unclear, f.name)
		}
	}
	spells := section(text, "Spellcasting")
	m := castsWith.FindStringSubmatch(spells)
	if m == nil {
		return all, unclear
	}
	by := s.Abilities[cmp.Or(abilityName[strings.ToLower(m[1])], strings.ToUpper(m[1]))]
	fullest := slices.ContainsFunc(known, func(f feature) bool { return f.name == "Circle of Mortality" })
	for _, c := range healing {
		if named(spells, c.Name) {
			c.Plus, c.Fullest = by, fullest
			all = append(all, c)
		}
	}
	return all, unclear
}

// named is whether a spell is listed, and not only as part of another's name.
func named(list, spell string) bool {
	return regexp.MustCompile(`(^|[^\w ]) *` + spell + `\b`).MatchString(list)
}

// cure is what a feature gives back, if it does.
func (s Sheet) cure(text string, f feature) (Cure, bool) {
	c := Cure{Name: f.name, Most: 1, Uses: s.spentBy(f)}
	if same(f.name) == same(layOnHands) && c.Uses != "" {
		c.Pool = true
		return c, true
	}
	m := givesBack.FindStringSubmatch(f.text)
	if m == nil {
		return Cure{}, false
	}
	plus, ok := s.worth(text, m[3])
	if !ok {
		return Cure{}, false
	}
	c.Dice, c.Plus, c.Self = m[2], plus, strings.EqualFold(m[1], "regain")
	c.Theirs = hisOwnDice.MatchString(f.text)
	c.Once = eachPerson.MatchString(f.text) || c.Uses == ""
	if c.Uses != "" && same(c.Uses) != same(f.name) {
		c.Name = c.Uses // a feat is used by reaching for the kit
	}
	return c, true
}

// spentBy is what a feature uses up: what has its name, or what it says it takes.
func (s Sheet) spentBy(f feature) string {
	if c, ok := s.Find(f.name); ok && c.Usable() {
		return c.Name
	}
	for _, c := range s.Counts {
		if c.Usable() && c.Slot == 0 && strings.Contains(strings.ToLower(f.text), strings.ToLower(c.Name)) {
			return c.Name
		}
	}
	return ""
}

// worth is what is added to some dice: a number, an ability or a level.
func (s Sheet) worth(text, plus string) (int, bool) {
	plus = strings.ToLower(strings.TrimSpace(plus))
	if plus == "" {
		return 0, true
	}
	if n, err := strconv.Atoi(plus); err == nil {
		return n, true
	}
	if strings.HasSuffix(plus, "level") {
		if m := levelPattern.FindStringSubmatch(text); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n, true
		}
	}
	a, ok := ability(strings.Fields(plus)[0])
	return s.Abilities[a], ok
}

// Cure is the one they have by this name.
func (s Sheet) Cure(name string) (Cure, bool) {
	i := slices.IndexFunc(s.Cures, func(c Cure) bool { return same(c.Name) == same(name) })
	if i < 0 {
		return Cure{}, false
	}
	return s.Cures[i], true
}

// Cured is the cure that this is used up by, if that's all it's for.
func (s Sheet) Cured(count string) (Cure, bool) {
	i := slices.IndexFunc(s.Cures, func(c Cure) bool { return c.Uses != "" && same(c.Uses) == same(count) })
	if i < 0 {
		return Cure{}, false
	}
	return s.Cures[i], true
}

// Gives puts what it gives back into words.
func (c Cure) Gives() string {
	if c.Pool {
		return "a hit point for each one used"
	}
	says := c.Dice
	if c.Plus != 0 {
		says += fmt.Sprintf("%+d", c.Plus)
	}
	if c.Theirs {
		says += " and their number of hit dice"
	}
	return says
}

// Says is what the sheet has to say about something it lets them do, such as a
// power they have just used.
func (m Character) Says(name string) string {
	for _, f := range features(m.sheet.Text) {
		if same(f.name) == same(name) {
			return f.name + ": " + strings.ReplaceAll(f.text, "\n", " ")
		}
	}
	return ""
}

// Stands is what keeps them on their feet when they'd have gone down, if they
// have anything that does.
func (m Character) Stands() (Counted, bool) {
	for _, f := range features(m.sheet.Text) {
		if standsUp.MatchString(f.text) {
			return m.Sheet.Find(f.name)
		}
	}
	return Counted{}, false
}

// Soothes is the dice that anybody resting beside them gets back besides their
// own hit dice, if any.
func (m Character) Soothes() string {
	for _, f := range features(m.sheet.Text) {
		if found := extraAtRest.FindStringSubmatch(f.text); found != nil {
			return found[1]
		}
	}
	return ""
}

var (
	sentenceEnd = regexp.MustCompile(`[.;]\s+|\n`)
	helped      = regexp.MustCompile(`(?i)(^|[^s])\badvantage on\b`)
	abilityWord = regexp.MustCompile(`(?i)\b(STR|DEX|CON|INT|WIS|CHA|strength|dexterity|constitution|intelligence|wisdom|charisma)\b`)
)

// Edges are the sentences on somebody's sheet that say they have advantage on a
// check like this one, if what they say holds just now.
func (m Character) Edges(check string) []string {
	name := strings.Join(strings.Fields(strings.ToLower(check)), " ")
	save := strings.Contains(name, " sav")
	by, _, _ := strings.Cut(name, " ")
	mine, _ := ability(by)
	if a, ok := skillAbility[name]; ok {
		mine = a
	}
	var all []string
	for _, f := range features(m.sheet.Text) {
		for _, said := range sentenceEnd.Split(f.text, -1) {
			at := helped.FindStringIndex(said)
			if at == nil {
				continue
			}
			on := strings.ToLower(said[at[0]:])
			if bears(on, name, mine, save) {
				all = append(all, f.name+": "+strings.TrimSuffix(strings.TrimSpace(said), "."))
			}
		}
	}
	return all
}

// bears is whether an advantage on these things is one on this check.
func bears(on, name, mine string, save bool) bool {
	var abilities []string
	for _, w := range abilityWord.FindAllString(on, -1) {
		a, _ := ability(strings.ToLower(w))
		abilities = append(abilities, a)
	}
	if save {
		return strings.Contains(on, "sav") && (len(abilities) == 0 || slices.Contains(abilities, mine))
	}
	return strings.Contains(on, name) || (strings.Contains(on, "check") && slices.Contains(abilities, mine))
}
