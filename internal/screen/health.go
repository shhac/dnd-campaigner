package screen

import (
	"fmt"
	"slices"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func (s *Screen) points(e game.Event) string {
	p := *e.Points
	counted := ""
	if s.Counts(e.Actor) {
		counted = fmt.Sprintf(" (%+d, %d of %d hit points left)", p.Change, p.Left, p.Of)
	}
	switch {
	case p.Change > 0:
		return "doing better: " + e.Text + counted
	case p.Left == 0:
		return "goes down: " + e.Text + counted
	}
	return "hurt: " + e.Text + counted
}

func (s *Screen) faring(e game.Event) string {
	so := *e.Saves
	switch {
	case so.Dead():
		return "dead"
	case so.Stable():
		return "out of danger, but out cold"
	}
	if !s.Counts(e.Actor) {
		return "dying"
	}
	return fmt.Sprintf("dying: %d of 3 saves passed, %d of 3 failed", so.Passed, so.Failed)
}

// condition says what somebody has. What it means is theirs, and one that nobody
// in the party can tell they have is the Game Master's secret.
func (s *Screen) condition(e game.Event) {
	what := e.Condition.Name
	if e.Closed {
		what = "no longer " + what
	}
	secret := !slices.ContainsFunc(e.SeenBy, func(id string) bool { _, ok := s.campaign.Character(id); return ok })
	if secret && !(s.Everyone() && s.Private) {
		return
	}
	notes := ""
	if s.Means(e.Actor) {
		notes = e.Condition.Notes
	}
	s.block(s.people([]string{e.Actor})+s.paint(dim, " · "+what), dim, notes)
}
