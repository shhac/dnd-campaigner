package web

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// conditions are what this viewer knows somebody has.
func (v *view) conditions(id string) []Condition {
	var all []Condition
	if looks := v.learnt.Marks[id]; looks != "" {
		all = append(all, Condition{Name: looks})
	}
	for _, h := range v.learnt.Bodies[id].Conditions {
		c := Condition{Name: h.Name}
		if v.Means(id) {
			c.Notes, c.Lasts = h.Notes, lasts(h.Condition)
		}
		all = append(all, c)
	}
	return all
}

func lasts(c game.Condition) string {
	switch {
	case c.Turns > 0:
		return "for " + turns(c.Turns)
	case c.Until != "":
		return "until " + strings.TrimPrefix(c.Until, "until ")
	}
	return ""
}

// seeAlive is this viewer finding somebody they thought dead standing there,
// having been brought back out of their sight.
func (v *view) seeAlive() {
	back := slices.DeleteFunc(slices.Clone(v.learnt.Dead), func(id string) bool {
		return slices.Contains(v.state.Dead, id) || !slices.Contains(v.stage.People, id)
	})
	if len(back) > 0 {
		v.learnt.Apply(game.Event{Kind: game.Arrival, Who: back})
	}
}

// bodily puts what has happened to somebody's body into words.
func (v *view) bodily(e game.Event, line *Line) {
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

// wounded is how somebody the party is fighting looks now. It's shown as a
// condition is, since to those who see it that's all it is.
func (v *view) wounded(e game.Event, line *Line) {
	line.Kind, line.How = game.Afflict, game.Looks(e.Outcome)
	if !game.Outside(e.Actor) {
		line.From, line.FromName = "", capital(e.Text)
	}
}

func capital(s string) string {
	letters := []rune(s)
	return strings.ToUpper(string(letters[:1])) + string(letters[1:])
}

func (v *view) points(e game.Event, line *Line) {
	p := *e.Points
	line.Good, line.Falls = p.Change > 0, p.Change < 0 && p.Left == 0
	switch {
	case line.Falls:
		line.How = "goes down"
	case !v.Counts(e.Actor):
		line.How = map[bool]string{true: "is doing better", false: "is hurt"}[line.Good]
	case p.Lent:
		line.How = fmt.Sprintf("gets %s on top", points(p.Change))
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
