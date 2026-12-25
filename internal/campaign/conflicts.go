package campaign

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// This file has the Inner Conflict table on a sheet: what a character does when
// they are torn, by a roll.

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

var cellPattern = regexp.MustCompile(`^(\d+)(?:-(\d+))?:\s*(.+)$`)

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
