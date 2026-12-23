package game

import (
	"testing"

	"github.com/shhac/dnd-campaigner/internal/dice"
)

func TestARollsTextComesApartAgain(t *testing.T) {
	for _, expr := range []string{"2d6+3", "4d6kh3", "d8-2"} {
		rolled, err := dice.Roller(func(sides int) int { return sides }).Roll(expr)
		if err != nil {
			t.Fatal(err)
		}
		e := Event{Kind: Roll, Text: RollText("the beam, falling", rolled), Roll: &rolled}
		if got := e.RolledFor(); got != "the beam, falling" {
			t.Errorf("%s was for %q", expr, got)
		}
		if want := map[string]int{"2d6+3": 6, "4d6kh3": 6, "d8-2": 8}[expr]; rolled.Sides() != want {
			t.Errorf("%s has %d sides", expr, rolled.Sides())
		}
	}
}
