package game

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// This file is what people make of each other, in their own words, and how often
// things have happened between them.

// Regard is what somebody wrote of somebody else, and when.
type Regard struct {
	Words string
	Clock int
}

// Deed is something somebody did that's worth counting, to other people or not.
// Together is whether they did it with each other, so that it's the same thing
// whoever began it.
type Deed struct {
	By       string
	To       []string
	What     string
	Together bool
	When     int
}

func (s *State) regard(e Event) {
	of := map[string][]Regard{}
	for about, all := range s.Regards[e.Actor] {
		of[about] = all
	}
	about := e.Who[0]
	of[about] = append(slices.Clone(of[about]), Regard{Words: e.Text, Clock: s.Clock})
	s.Regards[e.Actor] = of
}

func (s *State) deed(e Event) {
	if e.Closed {
		s.Counted = e.Settle
		return
	}
	s.Deeds = append(slices.Clone(s.Deeds), Deed{By: e.Who[0], To: e.To, What: e.Text, Together: e.Together, When: e.When})
}

// Repeated is how often somebody has done something, and when they last did.
type Repeated struct {
	Deed
	Times int
}

// Between is what one person has done to another, and whatever that other has done,
// the commonest first. With nobody but themselves, it's what they did to nobody.
// The state is only what the one asking knows of.
func (s State) Between(me, other string) []Repeated {
	var all []Repeated
	for _, d := range s.Deeds {
		if d.Together {
			d = d.from(other).from(me)
		}
		ours := d.By == me && slices.Contains(d.To, other)
		if !ours && d.By != other || (me == other && len(d.To) > 0) {
			continue
		}
		i := slices.IndexFunc(all, func(t Repeated) bool { return t.same(d) })
		if i < 0 {
			all = append(all, Repeated{Deed: d, Times: 1})
			continue
		}
		all[i].Times++
		all[i].When = max(all[i].When, d.When)
	}
	slices.SortStableFunc(all, func(a, b Repeated) int { return cmp.Or(b.Times-a.Times, b.When-a.When) })
	return all
}

// Is is whether an event is one of these.
func (t Repeated) Is(e Event) bool {
	if !strings.EqualFold(t.What, e.Text) {
		return false
	}
	did, one := append([]string{t.By}, t.To...), append([]string{e.Who[0]}, e.To...)
	if t.By != e.Who[0] && !e.Together {
		return false
	}
	slices.Sort(did)
	slices.Sort(one)
	return slices.Equal(did, one)
}

// from is something done together as one of them would put it, if they were there.
func (d Deed) from(id string) Deed {
	i := slices.Index(d.To, id)
	if i < 0 {
		return d
	}
	d.To = slices.Clone(d.To)
	d.By, d.To[i] = id, d.By
	return d
}

func (d Deed) same(o Deed) bool {
	return d.By == o.By && strings.EqualFold(d.What, o.What) && slices.Equal(slices.Sorted(slices.Values(d.To)), slices.Sorted(slices.Values(o.To)))
}

// Says puts it in words, by whatever the reader calls people.
func (t Repeated) Says(call func(id string) string) string {
	said := call(t.By) + " " + t.What
	to := make([]string, 0, len(t.To))
	for _, id := range t.To {
		to = append(to, call(id))
	}
	if len(to) > 0 {
		said += " " + strings.Join(to, " and ")
	}
	letters := []rune(said)
	return strings.ToUpper(string(letters[:1])) + string(letters[1:]) + ", " + Often(t.Times)
}

// Often is a number of times in words.
func Often(n int) string {
	switch n {
	case 1:
		return "once"
	case 2:
		return "twice"
	}
	return fmt.Sprintf("%d times", n)
}
