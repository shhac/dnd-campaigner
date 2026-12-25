package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// health tells somebody how they are, as their turn comes, if it's worth saying.
func (t *Table) health(id string) string {
	s := t.state()
	var lines []string
	if p := s.Bodies[id].Points; p != nil && !p.Whole() {
		lines = append(lines, fmt.Sprintf("You have %d of %d hit points left%s.", p.Left, p.Of, spare(*p)))
	}
	if looks := s.Foes[id].Points.Shows(); looks != "" && s.Foes[id].Points.Of > 0 {
		lines = append(lines, "You're "+looks+", from the fight. Let it show in what you do and what you'd risk.")
	}
	aware := slices.DeleteFunc(slices.Clone(s.Bodies[id].Conditions), func(h game.Held) bool { return !slices.Contains(h.KnownTo, id) })
	for _, h := range aware {
		lines = append(lines, "You're "+described(h.Condition)+".")
	}
	if len(aware) > 0 {
		lines = append(lines, "If any of that gives you an idea, try it, and the Game Master says whether it can be done.")
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n\n"
}

// ailments is what the GM should bear in mind about how people are.
func (t *Table) ailments(s game.State) []string {
	var lines []string
	for _, id := range s.InPlay() {
		var how []string
		if p := s.Bodies[id].Points; p != nil && !p.Whole() {
			how = append(how, fmt.Sprintf("%d of %d hit points%s", p.Left, p.Of, spare(*p)))
		}
		if s.Down(id) {
			how = append(how, "out cold, "+faring(s.Bodies[id].Saves))
		}
		for _, h := range s.Bodies[id].Conditions {
			text := described(h.Condition)
			if !slices.Contains(h.KnownTo, id) {
				text += " (they don't know)"
			}
			how = append(how, text)
		}
		if len(how) > 0 {
			lines = append(lines, "How "+t.name(id)+" is: "+strings.Join(how, "; ")+".")
		}
	}
	if len(s.Dead) > 0 {
		lines = append(lines, "Dead: "+strings.Join(t.names(s.Dead), ", ")+". Only arrive can bring them back, if the story ever does.")
	}
	return lines
}

func faring(so game.Saves) string {
	if so.Stable() {
		return "but out of danger"
	}
	return fmt.Sprintf("dying, with %d of 3 death saves passed and %d of 3 failed", so.Passed, so.Failed)
}

// tellHurt puts a change of hit points into words. Only whoever it happened to and
// the GM are told the numbers.
func (t *Table) tellHurt(to, who string, e game.Event) string {
	p := e.Points
	if !(game.Eyes{As: to}).Counts(e.Actor) {
		if p.Left == 0 {
			return fmt.Sprintf("[%s goes down: %s]", who, e.Text)
		}
		if p.Change > 0 {
			return fmt.Sprintf("[%s is doing better: %s]", who, e.Text)
		}
		return fmt.Sprintf("[%s is hurt: %s]", who, e.Text)
	}
	if p.Left == 0 {
		return fmt.Sprintf("[%s down, with no hit points left: %s]", be(who), e.Text)
	}
	what := hitPoints(-p.Change) + " gone"
	if p.Change > 0 {
		what = hitPoints(p.Change) + " back"
	}
	if p.Lent {
		what = hitPoints(p.Change) + " lent on top, which go first"
	}
	return fmt.Sprintf("[%s: %s, from %s. %s left.]", who, what, e.Text, p)
}

func tellDying(who string, so game.Saves) string {
	switch {
	case so.Dead():
		return "[" + who + " died]"
	case so.Stable():
		return "[" + be(who) + " out of danger, but still out cold]"
	}
	return "[" + be(who) + " dying]"
}

// spare is what somebody has on top of their own.
func spare(p game.Points) string {
	if p.Extra == 0 {
		return ""
	}
	return fmt.Sprintf(", and %d extra that go first", p.Extra)
}

func hitPoints(n int) string {
	if n == 1 {
		return "1 hit point"
	}
	return fmt.Sprintf("%d hit points", n)
}
