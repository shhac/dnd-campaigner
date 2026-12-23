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

// audience is who perceives something. "Everyone" isn't an answer while the
// party is split, so that nothing carries to another room.
func (t *Table) audience(to []string) ([]string, error) {
	if len(to) == 0 {
		return nil, seat.Refuse("Say who perceives this in to.")
	}
	if !slices.ContainsFunc(to, func(name string) bool { return strings.EqualFold(name, everyone) }) {
		ids, err := t.party(to)
		return withGM(ids), err
	}
	s := t.state()
	if !s.Together() {
		return nil, seat.Refuse("The party is split up, so name who perceives this.")
	}
	return withGM(s.Present()), nil
}

// hears is who catches something said. Naming someone who isn't there simply
// reaches nobody: refusing would tell the speaker who is and isn't in earshot.
func (t *Table) hears(id string, to []string) []string {
	beside := t.state().Beside(id)
	if len(to) == 0 {
		return withGM(beside)
	}
	heard := []string{game.GM, id}
	for _, name := range to {
		c, ok := t.Campaign.Resolve(name)
		if ok && slices.Contains(beside, c.ID) && !slices.Contains(heard, c.ID) {
			heard = append(heard, c.ID)
		}
	}
	return heard
}

func (t *Table) sees(id string, hidden bool) []string {
	if hidden {
		return []string{game.GM, id}
	}
	return withGM(t.state().Beside(id))
}

func withGM(ids []string) []string { return append([]string{game.GM}, ids...) }

func with(id string, others []string) []string {
	if slices.Contains(others, id) {
		return others
	}
	return append([]string{id}, others...)
}
