package table

import (
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file is every rule for who perceives something at the table. What a
// character may read of the campaign itself is decided in package campaign.

// party turns names into characters who are in the game. The GM knows everyone,
// so unlike a player it can be told who it got wrong.
func (t *Table) party(names []string) ([]string, error) {
	present := t.state().Present()
	var ids []string
	for _, name := range names {
		c, ok := t.Campaign.Resolve(name)
		if !ok || !slices.Contains(present, c.ID) {
			return nil, seat.Refuse("%s isn't one party member in the game. Use a full name from: %s", name, strings.Join(t.fullNames(present), ", "))
		}
		if !slices.Contains(ids, c.ID) {
			ids = append(ids, c.ID)
		}
	}
	return ids, nil
}

func (t *Table) fullNames(ids []string) []string {
	var all []string
	for _, id := range ids {
		c, _ := t.Campaign.Character(id)
		all = append(all, c.FullName)
	}
	return all
}

func (t *Table) member(name string) (campaign.Character, error) {
	ids, err := t.party([]string{name})
	if err != nil {
		return campaign.Character{}, err
	}
	c, _ := t.Campaign.Character(ids[0])
	return c, nil
}

// everyone is how the GM says that the whole party perceives something. It has
// to be said: given a default, a GM describes a murmur and lets the room hear.
const everyone = "everyone"

// audience is who perceives something. "Everyone" includes anyone in play who is
// with the party. It isn't an answer while the party is split, so that nothing
// carries to another room.
func (t *Table) audience(to []string) ([]string, error) {
	if len(to) == 0 {
		return nil, seat.Refuse("Say who perceives this in to.")
	}
	if !slices.ContainsFunc(to, func(name string) bool { return strings.EqualFold(name, everyone) }) {
		ids, err := t.people(to)
		return withGM(ids), err
	}
	s := t.state()
	if len(s.Present()) == 0 {
		return withGM(nil), nil // everybody is dead, and only those watching hear how it ends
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
		other, ok := t.find(name)
		if ok && slices.Contains(beside, other) && !slices.Contains(heard, other) {
			heard = append(heard, other)
		}
	}
	return heard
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

// find is the one person a name means, in the party or in play outside it.
func (t *Table) find(name string) (string, bool) {
	if t.Campaign.Answers(name) {
		c, ok := t.Campaign.Resolve(name)
		return c.ID, ok
	}
	return t.inCast(name)
}

// people turns names into anyone in play.
func (t *Table) people(names []string) ([]string, error) {
	s := t.state()
	var ids []string
	for _, name := range names {
		id, ok := t.find(name)
		if !ok || s.Beside(id) == nil {
			return nil, seat.Refuse("%s isn't one person in play. The party is: %s. Bring in anyone else with enter.", name, strings.Join(t.fullNames(s.Present()), ", "))
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func withGM(ids []string) []string { return append([]string{game.GM}, ids...) }

func with(id string, others []string) []string {
	if slices.Contains(others, id) {
		return others
	}
	return append([]string{id}, others...)
}
