package campaign

import (
	"github.com/shhac/dnd-campaigner/internal/game"
	"path"
	"slices"
	"strings"
	"unicode"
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

// ForPerson is all that whoever plays someone outside the party may read:
// what everyone knows, and that person's own page if they have one. In the
// prologue it's who they were then, because their page knows what comes later.
func (c *Campaign) ForPerson(id string, past game.Past) []Doc {
	i := slices.IndexFunc(c.Cast, func(p Person) bool { return p.ID == id })
	switch {
	case i < 0:
		return c.Common()
	case past == game.Telling:
		return append(c.Common(), c.Cast[i].then)
	}
	return append(c.Common(), c.Cast[i].page)
}

// InPrologue is whether someone with a page may be met in the prologue.
func (c *Campaign) InPrologue(id string) bool {
	return !slices.ContainsFunc(c.Cast, func(p Person) bool { return p.ID == id && p.then.Text == "" })
}

// PersonForGM is what the Game Master is given about someone in cast/.
func (c *Campaign) PersonForGM(id string, past game.Past) []Doc {
	if past == game.Telling {
		if d, ok := c.doc(path.Join("cast", id, prologuePage)); ok {
			return []Doc{d}
		}
	}
	var docs []Doc
	for _, p := range []string{"cast/" + id + ".md", "gm/npcs/" + id + ".md"} {
		if d, ok := c.doc(p); ok {
			docs = append(docs, d)
		}
	}
	return docs
}

// Answers reports whether anyone in the party goes by a name.
func (c *Campaign) Answers(name string) bool { return len(c.answering(fold(name))) > 0 }

// Goes reports whether a name means someone known by any of these: the whole of
// one, or a proper name within it.
func Goes(name string, by ...string) bool { return slices.Contains(forms(by), fold(name)) }

// Named reports whether a text mentions someone known by any of these.
func Named(text string, by ...string) bool {
	text = " " + fold(text) + " "
	return slices.ContainsFunc(forms(by), func(f string) bool { return strings.Contains(text, " "+f+" ") })
}

func forms(names []string) []string {
	var all []string
	for _, name := range names {
		if fold(name) == "" {
			continue
		}
		all = append(all, fold(name))
		for _, w := range strings.Fields(name) {
			proper := unicode.IsUpper([]rune(w)[0]) && !slices.Contains([]string{"the", "a", "an"}, fold(w))
			if proper && fold(w) != "" {
				all = append(all, fold(w))
			}
		}
	}
	return all
}

// Slug is a name as a file would be called.
func Slug(name string) string { return strings.ReplaceAll(fold(name), " ", "-") }
