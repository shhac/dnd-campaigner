package web

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// wellbeing is how somebody is, as far as this viewer has seen.
type wellbeing struct {
	down, dead bool
	conditions []Condition
}

// unwell takes in how an event leaves somebody, and draws them again.
func (v *view) unwell(e game.Event) []Person {
	if e.Kind == game.Prologue {
		return v.mended(e)
	}
	how := v.how[e.Actor]
	switch e.Kind {
	case game.Hurt:
		how.down = e.Points.Left == 0
	case game.Dying:
		how.dead = e.Saves.Dead()
	case game.Afflict:
		how.conditions = slices.DeleteFunc(slices.Clone(how.conditions), func(c Condition) bool { return strings.EqualFold(c.Name, e.Condition.Name) })
		if !e.Closed {
			how.conditions = append(how.conditions, v.condition(e))
		}
	case game.Arrival:
		how = wellbeing{}
	default:
		return nil
	}
	v.how[e.Actor] = how
	return v.redraw(e.Actor)
}

// condition is one as this viewer may know it. What it means is for whoever has
// it and those who may see everybody's secrets, since it can say what others
// can't tell.
func (v *view) condition(e game.Event) Condition {
	c := Condition{Name: e.Condition.Name}
	if e.Actor != v.As && !v.Private {
		return c
	}
	c.Notes, c.Lasts = e.Condition.Notes, e.Condition.Until
	if c.Lasts != "" {
		c.Lasts = "until " + strings.TrimPrefix(c.Lasts, "until ")
	}
	if e.Condition.Turns > 0 {
		c.Lasts = "for " + turns(e.Condition.Turns)
	}
	return c
}

func (v *view) mended(e game.Event) []Person {
	if !e.Closed {
		return nil
	}
	var all []Person
	for id := range v.how {
		delete(v.how, id)
		all = append(all, v.redraw(id)...)
	}
	return all
}

func (v *view) redraw(id string) []Person {
	i := slices.IndexFunc(v.people, func(k known) bool { return k.id == id })
	if i < 0 {
		return nil
	}
	return []Person{v.person(v.people[i])}
}

// counts is whether this viewer may know somebody's numbers.
func (v *view) counts(id string) bool { return v.everyone() || id == v.As }

// bodily puts what has happened to somebody's body into words.
func (v *view) bodily(e game.Event, line *Line) {
	line.Text = nil
	switch e.Kind {
	case game.Hurt:
		v.points(e, line)
	case game.Dying:
		line.How = dying(*e.Saves)
	case game.Afflict:
		line.How = "is " + e.Condition.Name
		if e.Closed {
			line.How = "is no longer " + e.Condition.Name
		}
	}
}

func (v *view) points(e game.Event, line *Line) {
	p := *e.Points
	line.Good, line.Falls = p.Change > 0, p.Change < 0 && p.Left == 0
	switch {
	case line.Falls:
		line.How = "goes down"
	case !v.counts(e.Actor):
		line.How = map[bool]string{true: "is doing better", false: "is hurt"}[line.Good]
	case line.Good:
		line.How = fmt.Sprintf("gets %s back", points(p.Change))
	default:
		line.How = fmt.Sprintf("loses %s", points(cmp.Or(-p.Change, 0)))
	}
	line.From, line.Why = v.look.handle(e.Actor), e.Text
}

func turns(n int) string {
	if n == 1 {
		return "a turn"
	}
	return fmt.Sprintf("%d turns", n)
}

func points(n int) string {
	if n == 1 {
		return "1 hit point"
	}
	return fmt.Sprintf("%d hit points", n)
}

func dying(so game.Saves) string {
	switch {
	case so.Dead():
		return "is dead"
	case so.Stable():
		return "is out of danger, but out cold"
	case so.Failed == 2:
		return "is slipping away"
	case so.Passed > so.Failed:
		return "is holding on"
	}
	return "is dying"
}
