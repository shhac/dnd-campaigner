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

// This file writes a level into somebody's sheet, so that everything that reads
// it, whoever plays them included, has them as they are now.

var (
	levelCell      = regexp.MustCompile(`(\*\*Level\*\* \| )\d+`)
	diceCell       = regexp.MustCompile(`(\*\*Hit Dice\*\* \| )\d+`)
	proficientCell = regexp.MustCompile(`(\*\*Proficiency Bonus\*\* \| )[+-]\d+`)
	initiativeCell = regexp.MustCompile(`(\*\*Initiative\*\* \| )([+-]\d+)`)
	armourCell     = regexp.MustCompile(`(\*\*Armor Class\*\* \| )(\d+)( \([^|]*\bDEX\b[^|]*)`)
	castsWith      = regexp.MustCompile(`\*\*Spellcasting Ability\*\*: (\w+)`)
	spellDC        = regexp.MustCompile(`(\*\*Spell Save DC\*\*: )(\d+)[^\n]*`)
	spellAttack    = regexp.MustCompile(`(\*\*Spell Attack Bonus\*\*: )([+-]\d+)`)
	damageDice     = regexp.MustCompile(`(\d+d\d+)([+-]\d+)?`)
	savedAgainst   = regexp.MustCompile(`DC \d+`)
	flatDamage     = regexp.MustCompile(`^\d+`)
	usesAbility    = regexp.MustCompile(`\b[Uu]ses (STR|DEX|CON|INT|WIS|CHA)\b`)
	skillAbilityIn = regexp.MustCompile(`\((STR|DEX|CON|INT|WIS|CHA)\)`)
)

// Grown is the campaign with everybody as play has made them.
func (c *Campaign) Grown(s game.State) *Campaign {
	if len(s.Grown) == 0 {
		return c
	}
	now := *c
	now.Party, now.docs = slices.Clone(c.Party), slices.Clone(c.docs)
	for i, m := range now.Party {
		for _, g := range s.Grown[m.ID] {
			grown, err := m.Grow(g)
			if err != nil {
				break // nobody is offered what doesn't fit, so their sheet has changed since
			}
			m = grown
		}
		now.Party[i] = m
		if at := slices.IndexFunc(now.docs, func(d Doc) bool { return d.Path == m.sheet.Path }); at >= 0 {
			now.docs[at] = m.sheet
		}
	}
	return &now
}

// Grow is somebody a level later.
func (m Character) Grow(g game.Growth) (Character, error) {
	w := writing{m: m, text: m.sheet.Text, was: proficiency(m.Level()), is: proficiency(g.Level), by: map[string]int{}}
	for _, a := range abilityOrder {
		w.by[a] = modifier(m.score(a)+g.Abilities[a]) - modifier(m.score(a))
	}
	w.scores(g.Abilities)
	w.combat(g)
	w.attacks()
	w.casting()
	if err := w.skills(g.Skills); err != nil {
		return m, err
	}
	for _, gain := range g.Gains {
		if err := w.gain(gain, g.Level); err != nil {
			return m, err
		}
	}
	for _, l := range g.Limits {
		if err := w.limit(l); err != nil {
			return m, err
		}
	}
	sheet, err := ParseSheet(w.text)
	if err != nil {
		return m, err
	}
	m.sheet.Text, m.Sheet = w.text, sheet
	return m, nil
}

// score is an ability's score, as their sheet has it.
func (m Character) score(a string) int {
	for line := range strings.Lines(section(m.sheet.Text, "Ability Scores")) {
		cells := cellsOf(line)
		if len(cells) != len(abilityOrder) {
			continue
		}
		if score, err := strconv.Atoi(cells[slices.Index(abilityOrder, a)]); err == nil && !strings.ContainsAny(line, "+") {
			return score
		}
	}
	return 10 + 2*m.Sheet.Abilities[a]
}

func cellsOf(line string) []string {
	cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// writing is a sheet being changed: their proficiency bonus as it was and is,
// and how much each ability's modifier has gone up by.
type writing struct {
	m       Character
	text    string
	was, is int
	by      map[string]int
}

func bonus(n int) string { return fmt.Sprintf("%+d", n) }

// each rewrites the lines under a heading, down to the next one like it.
func (w *writing) each(heading string, line func(string) string) {
	all, inside := strings.Split(w.text, "\n"), false
	depth, _, _ := strings.Cut(heading, " ")
	for i, l := range all {
		switch mark, _, _ := strings.Cut(l, " "); {
		case l == heading || strings.HasPrefix(l, heading+" ("):
			inside = true
		case strings.Trim(mark, "#") == "" && mark != "" && len(mark) <= len(depth):
			inside = false
		case inside:
			all[i] = line(l)
		}
	}
	w.text = strings.Join(all, "\n")
}

func (w *writing) swap(p *regexp.Regexp, with func(found []string) string) {
	w.text = p.ReplaceAllStringFunc(w.text, func(s string) string { return with(p.FindStringSubmatch(s)) })
}

func whole(text string) int { n, _ := strconv.Atoi(text); return n }

func (w *writing) scores(raise map[string]int) {
	w.each("## Ability Scores", func(line string) string {
		cells := cellsOf(line)
		if len(cells) != len(abilityOrder) {
			return line
		}
		for i, a := range abilityOrder {
			n, err := strconv.Atoi(cells[i])
			switch {
			case err != nil:
				return line
			case strings.ContainsAny(line, "+"):
				cells[i] = bonus(n + w.by[a])
			default:
				cells[i] = strconv.Itoa(n + raise[a])
			}
		}
		return "| " + strings.Join(cells, " | ") + " |"
	})
}

func (w *writing) combat(g game.Growth) {
	level := strconv.Itoa(g.Level)
	w.swap(levelCell, func(f []string) string { return f[1] + level })
	w.swap(diceCell, func(f []string) string { return f[1] + level })
	w.swap(proficientCell, func(f []string) string { return f[1] + bonus(w.is) })
	w.swap(initiativeCell, func(f []string) string { return f[1] + bonus(whole(f[2])+w.by["DEX"]) })
	w.swap(armourCell, func(f []string) string {
		more := w.by["DEX"]
		for _, a := range []string{"CON", "WIS"} { // for those who fight without armour
			if strings.Contains(f[3], a) {
				more += w.by[a]
			}
		}
		return f[1] + strconv.Itoa(whole(f[2])+more) + savePattern.ReplaceAllStringFunc(f[3], func(s string) string {
			m := savePattern.FindStringSubmatch(s)
			return m[1] + " " + bonus(whole(m[2])+w.by[m[1]])
		})
	})
	w.swap(pointsPattern, func(f []string) string {
		return fmt.Sprintf("**Hit Points** | %d/%d", whole(f[1])+g.HitPoints, whole(f[2])+g.HitPoints)
	})
	w.each("## Combat Stats", func(line string) string {
		if len(savePattern.FindAllString(line, -1)) != len(abilityOrder) {
			return line
		}
		return savePattern.ReplaceAllStringFunc(line, func(s string) string {
			m := savePattern.FindStringSubmatch(s)
			n := whole(m[2])
			return m[1] + " " + bonus(n+w.by[m[1]]+w.trained(n, m[1]))
		})
	})
}

// trained is how much more their training is worth in something that adds up to
// this, if they have any.
func (w *writing) trained(total int, ability string) int {
	return min(2, max(0, (total-w.m.Sheet.Abilities[ability])/w.was)) * (w.is - w.was)
}

// caster is the ability they cast with, if they do.
func (w *writing) caster() string {
	found := castsWith.FindStringSubmatch(w.text)
	if found == nil {
		return ""
	}
	return abilityName[strings.ToLower(found[1])]
}

func (w *writing) casting() {
	a := w.caster()
	if a == "" {
		return
	}
	more := w.is - w.was + w.by[a]
	w.swap(spellDC, func(f []string) string { return f[1] + strconv.Itoa(whole(f[2])+more) })
	w.swap(spellAttack, func(f []string) string { return f[1] + bonus(whole(f[2])+more) })
}

func (w *writing) attacks() {
	caster := w.caster()
	w.each("### Attacks", func(line string) string {
		cells := cellsOf(line)
		if len(cells) != 4 || cells[0] == "Weapon" || strings.HasPrefix(cells[0], "-") {
			return line
		}
		if !signed.MatchString(cells[1]) { // a spell that they save against
			for i := range cells {
				cells[i] = savedAgainst.ReplaceAllStringFunc(cells[i], func(dc string) string {
					return fmt.Sprintf("DC %d", whole(dc[3:])+w.is-w.was+w.by[caster])
				})
			}
			return "| " + strings.Join(cells, " | ") + " |"
		}
		a, spell := w.aimed(cells, caster)
		cells[1] = bonus(whole(cells[1]) + w.is - w.was + w.by[a])
		if !spell {
			cells[2], cells[3] = w.harder(cells[2], a), w.harder(cells[3], a)
			cells[2] = flatDamage.ReplaceAllStringFunc(cells[2], func(n string) string {
				if damageDice.MatchString(cells[2]) {
					return n
				}
				return strconv.Itoa(max(1, whole(n)+w.by[a]))
			})
		}
		return "| " + strings.Join(cells, " | ") + " |"
	})
}

// aimed is the ability an attack is made with, and whether it's a spell, which
// does no more harm for it.
func (w *writing) aimed(cells []string, caster string) (string, bool) {
	total, notes, has := whole(cells[1]), cells[3], w.m.Sheet.Abilities
	dice := damageDice.FindStringSubmatch(cells[2])
	fits := func(a string) bool { return a != "" && w.was+has[a] == total }
	if m := usesAbility.FindStringSubmatch(notes); m != nil {
		return m[1], false
	}
	if fits(caster) && dice != nil && dice[2] == "" && has[caster] != 0 {
		return caster, true
	}
	order := []string{"STR", "DEX"}
	if lower := strings.ToLower(notes + cells[0]); strings.Contains(lower, "bow") || strings.Contains(lower, "sling") || strings.Contains(lower, "finesse") && has["DEX"] >= has["STR"] {
		order = []string{"DEX", "STR"}
	}
	for _, a := range append(order, caster) {
		if fits(a) {
			return a, false
		}
	}
	return "", false
}

// harder has every throw of the dice in a cell do more, if it did what their
// ability adds before.
func (w *writing) harder(cell, a string) string {
	if a == "" || w.by[a] == 0 {
		return cell
	}
	return damageDice.ReplaceAllStringFunc(cell, func(s string) string {
		f := damageDice.FindStringSubmatch(s)
		if f[2] == "" && w.m.Sheet.Abilities[a] != 0 {
			return s
		}
		if n := whole(f[2]) + w.by[a]; n != 0 {
			return f[1] + bonus(n)
		}
		return f[1]
	})
}

// skills brings what they're trained in up to date, and adds what they've been
// trained in since.
func (w *writing) skills(more []string) error {
	left := map[string]bool{}
	for _, s := range more {
		if _, known := skillAbility[strings.ToLower(s)]; !known {
			return fmt.Errorf("%q isn't a skill. They are: %s", s, strings.Join(SkillNames(), ", "))
		}
		left[strings.ToLower(s)] = true
	}
	w.each("## Skills", func(line string) string {
		m := skillPattern.FindStringSubmatch(line)
		if m == nil {
			return strings.ReplaceAll(line, "proficiency bonus "+bonus(w.was), "proficiency bonus "+bonus(w.is))
		}
		name, total := strings.ToLower(m[1]), whole(m[2])
		a := skillAbility[name]
		if in := skillAbilityIn.FindStringSubmatch(line); in != nil {
			a = in[1]
		}
		now := total + w.trained(total, a) + w.by[a]
		if a == "" { // a tool, with no ability named
			now = total + w.is - w.was
		}
		if left[name] {
			now += w.is
			delete(left, name)
		}
		return strings.Replace(line, m[2], bonus(now), 1)
	})
	for _, name := range slices.Sorted(maps.Keys(left)) {
		a := skillAbility[name]
		w.add("## Skills", fmt.Sprintf("- %s (%s) %s", capital(name), a, bonus(w.m.Sheet.Abilities[a]+w.by[a]+w.is)))
	}
	return nil
}

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// add puts a line at the end of what's under a heading, and reports whether
// there is one.
func (w *writing) add(heading, line string) bool {
	all := strings.Split(w.text, "\n")
	at := slices.IndexFunc(all, func(l string) bool { return l == heading || strings.HasPrefix(l, heading+" (") })
	if at < 0 {
		return false
	}
	end := at + 1
	for ; end < len(all); end++ {
		if mark, _, _ := strings.Cut(all[end], " "); mark != "" && strings.Trim(mark, "#") == "" {
			break
		}
	}
	for strings.TrimSpace(all[end-1]) == "" && end-1 > at {
		end--
	}
	w.text = strings.Join(slices.Insert(all, end, line), "\n")
	return true
}

func (w *writing) gain(g game.Gain, level int) error {
	if strings.TrimSpace(g.Name) == "" || strings.ContainsAny(g.Name+g.Text, "\n|") {
		return errors.New("a gain needs a name, and is written on one line")
	}
	if g.Replaces != "" {
		found := false
		w.each("## Features & Traits", func(line string) string {
			name, _, ok := strings.Cut(strings.TrimPrefix(line, "- **"), "**")
			if !ok || !strings.HasPrefix(line, "- **") || !strings.EqualFold(name, g.Replaces) {
				return line
			}
			found = true
			return fmt.Sprintf("- **%s**: %s", g.Name, g.Text)
		})
		if !found {
			return fmt.Errorf("%q isn't one of their Features & Traits, so nothing can take its place", g.Replaces)
		}
		return nil
	}
	line := fmt.Sprintf("- **%s** (level %d): %s", g.Name, level, g.Text)
	if !w.add("### Class Features", line) && !w.add("## Features & Traits", line) {
		return errors.New("their sheet has no Features & Traits")
	}
	return nil
}

// limit changes how many of something they have, or adds it.
func (w *writing) limit(l game.Limit) error {
	if l.Of < 0 || strings.ContainsAny(l.Name, "\n|") || strings.TrimSpace(l.Name) == "" {
		return errors.New("what runs out needs a name, and how many of it they have")
	}
	row, found := fmt.Sprintf("| %s | %d | %s |", l.Name, l.Of, cmp.Or(l.Back, "-")), false
	const gone = "\x00"
	w.each("## "+runsOut, func(line string) string {
		if !strings.HasPrefix(line, "|") || same(cellsOf(line)[0]) != same(l.Name) {
			return line
		}
		found = true
		if l.Of == 0 {
			return gone
		}
		return row
	})
	w.text = strings.ReplaceAll(w.text, gone+"\n", "")
	if found || l.Of == 0 || w.add("## "+runsOut, row) {
		return nil
	}
	w.text += fmt.Sprintf("\n\n## %s\n\n| What | How many | Comes back after a |\n|---|---|---|\n%s", runsOut, row)
	return nil
}
