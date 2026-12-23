package campaign

import (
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
	answersTo []string
}

func (c *Campaign) people() []Person {
	var all []Person
	for _, d := range c.under("cast/") {
		id := strings.TrimSuffix(path.Base(d.Path), ".md")
		name := heading(d.Text, id)
		all = append(all, Person{ID: id, Name: name, page: d, answersTo: names(id, name)})
	}
	return all
}

// People is everyone in cast/ who answers to a name.
func (c *Campaign) People(name string) []Person {
	wanted := fold(name)
	return slices.DeleteFunc(slices.Clone(c.Cast), func(p Person) bool { return !slices.Contains(p.answersTo, wanted) })
}

// ForPerson is all that whoever plays someone outside the party may read:
// what everyone knows, and that person's own page if they have one.
func (c *Campaign) ForPerson(id string) []Doc {
	docs := c.Common()
	if d, ok := c.doc("cast/" + id + ".md"); ok {
		docs = append(docs, d)
	}
	return docs
}

// PersonForGM is what the Game Master is given about someone in cast/.
func (c *Campaign) PersonForGM(id string) []Doc {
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
