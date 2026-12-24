package campaign

import (
	"path"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// Person is someone outside the party with a page of their own in cast/. It
// holds what they know, so a session can play them from it.
type Person struct {
	ID   string // the file's name
	Name string

	page      Doc
	then      Doc // who they were in the prologue, if they're in it
	answersTo []string
	secrets   []game.Secret
	problem   string // what its secrets couldn't make sense of
}

func (c *Campaign) people() []Person {
	var all []Person
	for _, d := range c.under("cast/") {
		if path.Base(d.Path) == prologuePage {
			continue
		}
		id := strings.TrimSuffix(path.Base(d.Path), ".md")
		name := heading(d.Text, id)
		then, _ := c.doc(path.Join("cast", id, prologuePage))
		p := Person{ID: id, Name: name, page: d, then: then, answersTo: names(id, name)}
		secrets, err := parseSecrets(d.Text)
		if err != nil {
			p.problem = err.Error()
		}
		p.secrets = secrets
		all = append(all, p)
	}
	return all
}

// People is everyone in cast/ who answers to a name.
func (c *Campaign) People(name string) []Person {
	wanted := fold(name)
	return slices.DeleteFunc(slices.Clone(c.Cast), func(p Person) bool { return !slices.Contains(p.answersTo, wanted) })
}
