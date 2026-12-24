package campaign

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// Counted is something of a character's that the table keeps count of: what they
// use up, such as spell slots, or what builds up in them, such as heat.
type Counted struct {
	Name string
	// Of is how many they have to use. What builds up has no limit, so it's 0.
	Of   int
	Back Rest // what gives it back
	Slot int  // for a spell slot, its level
	// Rises is whether it builds up, WithSlots whether spending a spell slot adds
	// the slot's level to it, and Eases how much of it a short rest takes off.
	Rises, WithSlots bool
	Eases            int
	// Sides is for hit dice, which only a rest uses.
	Sides int
}

// Rest is how long somebody has to rest to get something back.
type Rest int

const (
	Never Rest = iota // it has to be bought or found again
	Short
	Long
)

const (
	runsOut  = "What Runs Out"
	buildsUp = "What Builds Up"
	// everything is what a rest takes off if it takes off all there is.
	everything = 1 << 30
)

const hitDice = "Hit Dice"

var (
	hitDicePattern = regexp.MustCompile(`\*\*Hit Dice\*\* \| (\d+)d(\d+)`)
	slotPattern    = regexp.MustCompile(`^(\d)(?:st|nd|rd|th)-level spell slots?$`)
	slotWords      = regexp.MustCompile(`^(\d)(?:st|nd|rd|th)(?: level)?(?: spell)?(?: slot)?$`)
	takesOff       = regexp.MustCompile(`^\d+$`)
	apart          = regexp.MustCompile(`[^\pL\pN']+`)
)

// Find is the thing they count by this name, however it was written.
func (s Sheet) Find(name string) (Counted, bool) {
	i := slices.IndexFunc(s.Counts, func(c Counted) bool { return same(c.Name) == same(name) })
	if i < 0 {
		return Counted{}, false
	}
	return s.Counts[i], true
}

// same is a name without what differs between ways of writing it.
func same(name string) string {
	short, _, _ := strings.Cut(name, " (")
	words := strings.Fields(apart.ReplaceAllString(strings.ToLower(short), " "))
	for i, w := range words {
		words[i] = strings.TrimSuffix(w, "s")
	}
	joined := strings.Join(words, " ")
	if m := slotWords.FindStringSubmatch(joined); m != nil {
		return "slot " + m[1]
	}
	return joined
}

// Usable is whether it can be used up on purpose.
func (c Counted) Usable() bool { return !c.Rises && c.Sides == 0 }

// Uses names what they can use up, for a tool's description or a list to pick
// from.
func (s Sheet) Uses() []string {
	var names []string
	for _, c := range s.Counts {
		if c.Usable() {
			names = append(names, c.Name)
		}
	}
	return names
}

func parseCounts(text string) ([]Counted, error) {
	var all []Counted
	for _, cells := range rows(section(text, runsOut), 3) {
		of, err := strconv.Atoi(cells[1])
		if err != nil || of < 1 {
			return nil, fmt.Errorf("in %s, %s needs a number of 1 or more, not %q", runsOut, cells[0], cells[1])
		}
		back, ok := map[string]Rest{"short rest": Short, "long rest": Long, "-": Never}[strings.ToLower(cells[2])]
		if !ok {
			return nil, fmt.Errorf("in %s, %s comes back after a \"short rest\" or a \"long rest\", or \"-\" if neither, not %q", runsOut, cells[0], cells[2])
		}
		c := Counted{Name: cells[0], Of: of, Back: back}
		if m := slotPattern.FindStringSubmatch(c.Name); m != nil {
			c.Slot, _ = strconv.Atoi(m[1])
		}
		all = append(all, c)
	}
	for _, cells := range rows(section(text, buildsUp), 3) {
		c := Counted{Name: cells[0], Rises: true, WithSlots: strings.HasPrefix(strings.ToLower(cells[1]), "spell slots")}
		switch {
		case strings.EqualFold(cells[2], "all"):
			c.Eases = everything
		case takesOff.MatchString(cells[2]):
			c.Eases, _ = strconv.Atoi(cells[2])
		default:
			return nil, fmt.Errorf("in %s, a short rest takes a number off %s, or \"all\", not %q", buildsUp, cells[0], cells[2])
		}
		all = append(all, c)
	}
	if m := hitDicePattern.FindStringSubmatch(text); m != nil {
		dice := Counted{Name: hitDice, Back: Long}
		dice.Of, _ = strconv.Atoi(m[1])
		dice.Sides, _ = strconv.Atoi(m[2])
		all = append(all, dice)
	}
	for i, c := range all {
		if slices.ContainsFunc(all[:i], func(other Counted) bool { return same(other.Name) == same(c.Name) }) {
			return nil, fmt.Errorf("%s is counted twice", c.Name)
		}
	}
	if strings.Contains(text, "\n### Spell Slots") {
		return nil, errors.New("list the spell slots in " + runsOut + ", such as \"1st-level spell slots\"")
	}
	return all, nil
}

// rows are the lines of a table with this many cells, without its heading.
func rows(table string, cells int) [][]string {
	var found [][]string
	for line := range strings.Lines(table) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			continue
		}
		row := strings.Split(strings.Trim(line, "|"), "|")
		if len(row) != cells {
			continue
		}
		for i := range row {
			row[i] = strings.TrimSpace(row[i])
		}
		found = append(found, row)
	}
	if len(found) < 2 {
		return nil
	}
	return found[2:]
}

// Count is how much somebody has of something: what their sheet starts them
// with, until play changes it.
func (m Character) Count(s game.State, c Counted) game.Count {
	if now, ok := s.Counts[m.ID][c.Name]; ok {
		now.Change = 0
		return now
	}
	return game.Count{Name: c.Name, Now: c.Of, Of: c.Of}
}

// Rested is what a rest changes of all somebody counts.
func (m Character) Rested(s game.State, long bool) []game.Count {
	var changes []game.Count
	for _, c := range m.Sheet.Counts {
		now := m.Count(s, c)
		switch {
		case c.Rises && long:
			now.Change = -now.Now
		case c.Rises:
			now.Change = -min(now.Now, c.Eases)
		case c.Sides > 0 && long: // half of them, which is all a night gives back
			now.Change = min(now.Of-now.Now, max(1, now.Of/2))
		case c.Back == Short, c.Back == Long && long:
			now.Change = now.Of - now.Now
		}
		if now.Change != 0 {
			now.Now += now.Change
			changes = append(changes, now)
		}
	}
	return changes
}
