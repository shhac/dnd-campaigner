package table

import (
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file is every rule for who perceives something at the table. What a
// character may read of the campaign itself is decided in package campaign.

// everyone is how the GM says that the whole party perceives something. It has
// to be said: given a default, a GM describes a murmur and lets the room hear.
const everyone = "everyone"

// audience is who perceives something. "Everyone" includes anyone in play who is
// with the party. It isn't an answer while the party is split, so that nothing
// carries to another room. Somebody out cold perceives only what is for them
// alone, such as a dream.
func (t *Table) audience(to []string) ([]string, error) { return t.audienceOf("", to) }

// audienceOf is that for something that happens to one person, if it's to one of
// the party. When the party is split up, everyone is everyone with them.
func (t *Table) audienceOf(whom string, to []string) ([]string, error) {
	if len(to) == 0 {
		return nil, seat.Refuse("Say who perceives this in to.")
	}
	if !slices.ContainsFunc(to, func(name string) bool { return strings.EqualFold(name, everyone) }) {
		ids, err := t.people(to)
		if len(ids) > 1 {
			ids = perceiving(t.state(), ids, "", "")
		}
		return withGM(ids), err
	}
	s := t.state()
	if len(s.Present()) == 0 {
		return withGM(nil), nil // everybody is dead, and only those watching hear how it ends
	}
	if t.Campaign.InParty(whom) {
		return withGM(perceiving(s, s.Beside(whom), "", "")), nil
	}
	if !s.Together() {
		return nil, seat.Refuse("The party is split up, so name who perceives this.")
	}
	return withGM(perceiving(s, s.Beside(s.Present()[0]), "", "")), nil
}

// hears is who catches something said. Naming someone who isn't there simply
// reaches nobody: refusing would tell the speaker who is and isn't in earshot.
func (t *Table) hears(id string, to []string) []string {
	s := t.state()
	beside := perceiving(s, s.Beside(id), id, game.Deafened)
	if len(to) == 0 {
		return withGM(beside)
	}
	heard := []string{game.GM, id}
	for _, name := range to {
		if other, ok := t.reach(id, name, beside); ok && !slices.Contains(heard, other) {
			heard = append(heard, other)
		}
	}
	return heard
}

// unsighted is who, of those who hear somebody, can't see them: they're in the next
// place, or blinded.
func (t *Table) unsighted(id string, heard []string) []string {
	return except(heard, t.sees(id, false))
}

func (t *Table) sees(id string, hidden bool) []string {
	if hidden {
		return []string{game.GM, id}
	}
	s := t.state()
	return withGM(perceiving(s, s.Beside(id), id, game.Blinded))
}

// perceiving leaves out anyone who can't take in what is around them: whoever is
// out cold, and those without the sense it needs. Whoever does it always knows.
func perceiving(s game.State, ids []string, doer, without string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
		return id != doer && (s.Senseless(id) || s.Has(id, without))
	})
}

// onlookers is some people and whoever is where they can see them.
func onlookers(s game.State, ids []string) []string {
	seen := slices.Clone(ids)
	for _, id := range ids {
		for _, other := range perceiving(s, s.Beside(id), id, game.Blinded) {
			if !slices.Contains(seen, other) {
				seen = append(seen, other)
			}
		}
	}
	return seen
}

func withGM(ids []string) []string { return append([]string{game.GM}, ids...) }

// adding is an audience that somebody is in for certain. The GM is always first.
func adding(id string, seen []string) []string { return withGM(with(id, seen[1:])) }

func with(id string, others []string) []string {
	if slices.Contains(others, id) {
		return others
	}
	return append([]string{id}, others...)
}
