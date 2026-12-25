package table

import (
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// This file has people notice who comes and goes when the GM moves them. Only
// those who moved used to be told, so whoever stayed behind went on being told
// that they were there, and talked to an empty chair.

// passing tells everyone in one place that somebody has gone, or has come, apart
// from those who went with them. Nobody notices the going of somebody they never
// knew was there.
func (t *Table) passing(who []string, place string, gone bool) error {
	s := t.state()
	for _, id := range who {
		seen := withGM(nil)
		for _, other := range perceiving(s, s.Company(place), "", game.Blinded) {
			if !slices.Contains(who, other) && len(t.noticed(other, []string{id})) > 0 {
				seen = append(seen, other)
			}
		}
		if len(seen) == 1 {
			continue
		}
		if _, err := t.write(game.Event{Kind: game.Passing, Actor: game.GM, Who: []string{id}, Closed: gone, SeenBy: seen}); err != nil {
			return err
		}
	}
	return nil
}

// tellPassing doesn't say where they went, which those left behind may not know.
func (t *Table) tellPassing(to string, e game.Event) string {
	if to == game.GM {
		return ""
	}
	who := strings.Join(t.namesTo(to, e.Who), ", ")
	if e.Closed {
		return "[" + who + " has gone, and isn't here with you any more.]"
	}
	return "[" + who + " is here with you now.]"
}
