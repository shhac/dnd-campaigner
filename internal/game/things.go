package game

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Thing is something worth remembering who has.
type Thing struct {
	Name  string `json:"name"`
	Notes string `json:"notes,omitempty"` // what whoever has it can tell about it
}

// Exchange is a thing or some money going from one person to another, or to or
// from the world if one of them is left out.
type Exchange struct {
	Thing
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Of is what these were some of, and Many how many of them, when whoever had them
	// keeps the rest.
	Of   string `json:"of,omitempty"`
	Many int    `json:"many,omitempty"`
	// Coin is for money: the smallest coin of its sort. Left is what that leaves
	// each of the party with, counted in it.
	Coin string `json:"coin,omitempty"`
	// Missed is somebody finding that what they thought they had is gone.
	Missed bool `json:"missed,omitempty"`
	// Unlisted is somebody giving away something small that nobody had written down
	// that they had.
	Unlisted bool `json:"unlisted,omitempty"`
	// Made is whoever has it having just made it.
	Made bool `json:"made,omitempty"`
	// Offered is whoever got it having taken it as offered to them.
	Offered bool           `json:"offered,omitempty"`
	Left    map[string]int `json:"left,omitempty"`
}

var (
	article = regexp.MustCompile(`(?i)^(?:the|an?|some|my|his|her|their|your|its) `)
	// proper is a name that takes no article: a title, a number or a part.
	proper     = regexp.MustCompile(`^[\p{Lu}\d]|^half `)
	betweenOwn = regexp.MustCompile(`[^\pL\pN]+`)
)

// Bare is a thing's name without an article.
func Bare(name string) string {
	name = strings.TrimRight(strings.Join(strings.Fields(name), " "), ".")
	return article.ReplaceAllString(name, "")
}

// Words are what matters in a thing's name, for telling whether two are the same.
func Words(name string) []string {
	words := strings.Fields(betweenOwn.ReplaceAllString(strings.ToLower(Bare(name)), " "))
	for i, w := range words {
		words[i] = strings.TrimSuffix(one(w), "s")
	}
	return slices.DeleteFunc(words, func(w string) bool { return w == "" || w == "the" || w == "a" || w == "of" || w == "and" })
}

// esses are the plurals that add more than an s. An axe isn't one: its plural is axes.
var esses = regexp.MustCompile(`(?:ch|sh|ss|ox)es$`)

// one is a word for several of something, as it is for one of them.
func one(w string) string {
	switch {
	case len(w) > 4 && strings.HasSuffix(w, "ies"):
		return strings.TrimSuffix(w, "ies") + "y"
	case esses.MatchString(w):
		return strings.TrimSuffix(w, "es")
	case strings.HasSuffix(w, "ss"):
		return w
	}
	return strings.TrimSuffix(w, "s")
}

// Within is whether every one of some words is among others.
func Within(words, others []string) bool {
	return len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(others, w) })
}

// Holds finds a thing somebody has come by, by what they'd call it.
func (s State) Holds(id, name string) (Thing, bool) {
	words := Words(name)
	for _, same := range []func(Thing) bool{
		func(t Thing) bool { return strings.EqualFold(t.Name, Bare(name)) },
		func(t Thing) bool { return Within(words, Words(t.Name)) },
	} {
		if i := slices.IndexFunc(s.Things[id], same); i >= 0 {
			return s.Things[id][i], true
		}
	}
	return Thing{}, false
}

// Parted is whether somebody no longer has a thing they began with.
func (s State) Parted(id, name string) bool {
	words := Words(name)
	return slices.ContainsFunc(s.Parting[id], func(gone string) bool {
		return Within(words, Words(gone)) || Within(Words(gone), words)
	})
}

// HeldOutTo is what somebody is holding out that this person could take, by what
// they'd call it.
func (s State) HeldOutTo(id, from, name string) (Exchange, bool) {
	e, holding := s.HeldOut[from]
	if !holding || (e.Exchange.To != "" && e.Exchange.To != id) {
		return Exchange{}, false
	}
	return *e.Exchange, Alike(name, e.Exchange.Name)
}

// Alike is whether two names could well be for the same thing.
func Alike(one, other string) bool {
	a, b := Words(one), Words(other)
	return Within(a, b) || Within(b, a)
}

// GaveAway is whether somebody has already parted with a thing by this name.
func GaveAway(events []Event, id, name string) bool {
	words := Words(name)
	return slices.ContainsFunc(events, func(e Event) bool {
		return e.Kind == Hand && e.Exchange.From == id && e.Exchange.Coin == "" && (Within(words, Words(e.Exchange.Name)) || Within(Words(e.Exchange.Name), words))
	})
}

func (s *State) exchange(x Exchange) {
	if e, holding := s.HeldOut[x.From]; holding && strings.EqualFold(e.Exchange.Name, x.Name) {
		delete(s.HeldOut, x.From)
	}
	if x.Coin != "" {
		for id, left := range x.Left {
			purse := maps.Clone(s.Purses[id])
			if purse == nil {
				purse = map[string]int{}
			}
			purse[x.Coin] = left
			s.Purses[id] = purse
		}
		return
	}
	switch {
	case x.From != "" && x.Of != "":
		s.divides(x)
	case x.From != "":
		s.parts(x.From, x.Name)
	}
	if x.To != "" {
		s.gets(x.To, x.Thing)
	}
}

// parts takes a thing from somebody. One they began with is only on their sheet,
// so it's remembered as gone.
func (s *State) parts(id, name string) {
	named := func(t Thing) bool { return strings.EqualFold(t.Name, name) }
	if slices.ContainsFunc(s.Things[id], named) {
		s.Things[id] = slices.DeleteFunc(slices.Clone(s.Things[id]), named)
		return
	}
	if !slices.Contains(s.Parting[id], name) {
		s.Parting[id] = append(slices.Clone(s.Parting[id]), name)
	}
}

func (s *State) gets(id string, t Thing) {
	s.Parting[id] = slices.DeleteFunc(slices.Clone(s.Parting[id]), func(gone string) bool { return strings.EqualFold(gone, t.Name) })
	s.Things[id] = append(slices.Clone(s.Things[id]), t)
}

// What is what changes hands, with an article if it takes one.
func (x Exchange) What() string {
	if x.Coin == "" && !proper.MatchString(x.Name) {
		return "the " + x.Name
	}
	return x.Name
}

// How says what an exchange was: who it is about, and what they do. A thief is
// one whose victim doesn't know of it.
func (x Exchange) How(name func(id string) string, noticed bool) (who, how string) {
	what := x.What()
	switch {
	case x.Missed:
		return name(x.From), "finds " + what + " gone"
	case x.Made:
		return name(x.To), "makes " + what
	case x.From == "":
		return name(x.To), "gets " + what
	case x.To == "":
		return name(x.From), "parts with " + what
	case !noticed:
		return name(x.To), "takes " + what + " from " + name(x.From)
	}
	return name(x.From), "gives " + name(x.To) + " " + what
}
