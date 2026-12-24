package campaign

import (
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// known are the names that anyone who lives there would know: the places
// campaign.json lists, and whoever common/ tells of that has a page of their own.
// Nobody else with a page is among them, since that they have one is a secret.
func (c *Campaign) known(places []string) []game.Name {
	var all []game.Name
	for _, name := range places {
		all = append(all, game.Name{Name: name, Is: game.Place})
	}
	common := c.common()
	for _, p := range c.Cast {
		if strings.Contains(common, p.Name) {
			all = append(all, game.Name{Name: p.Name, Is: game.Person})
		}
	}
	return all
}

func (c *Campaign) common() string {
	var b strings.Builder
	for _, d := range append(slices.Clone(c.Common()), c.under("party/opening.md")...) {
		b.WriteString(strings.ReplaceAll(d.Text, "’", "'") + "\n")
	}
	return b.String()
}

// Knows is whether a name is one that everybody there knows.
func (c *Campaign) Knows(name string) bool {
	return slices.ContainsFunc(c.Known, func(k game.Name) bool {
		if k.Is == game.Place {
			return fold(game.Bare(k.Name)) == fold(game.Bare(name))
		}
		return Goes(name, k.Name)
	})
}
