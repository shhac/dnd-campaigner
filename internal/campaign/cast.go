package campaign

import (
	"path"
	"slices"
	"strings"
)

// Person is someone outside the party with a page of their own in cast/. It
// holds what they know, so a session can play them from it.
type Person struct {
	ID   string // the file's name
	Name string

	page      Doc
	then      Doc // who they were in the prologue, if they're in it
	answersTo []string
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
		all = append(all, Person{ID: id, Name: name, page: d, then: then, answersTo: names(id, name)})
	}
	return all
}

// People is everyone in cast/ who answers to a name.
func (c *Campaign) People(name string) []Person {
	wanted := fold(name)
	return slices.DeleteFunc(slices.Clone(c.Cast), func(p Person) bool { return !slices.Contains(p.answersTo, wanted) })
}
