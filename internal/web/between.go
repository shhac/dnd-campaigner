package web

import (
	"maps"
	"slices"
)

// This file is what a viewer knows to be between people, which the page keeps
// beside each of them: what they've promised, and what is still wondered.

// promises are those somebody made or was made, by the names this viewer has for
// everyone in them. One is left out if it was said where they saw no line of it.
func (v *view) promises(id string) []Promise {
	var all []Promise
	for _, p := range v.learnt.Promises {
		if !p.Between(id) || v.Everyone() && !v.Private && !slices.ContainsFunc(p.Heard, v.campaign.InParty) {
			continue
		}
		n := v.lineOf(p.Said)
		if n == 0 {
			continue
		}
		from, to := v.nameOf(p.From), make([]string, 0, len(p.To))
		for _, other := range p.To {
			to = append(to, v.nameOf(other))
		}
		all = append(all, Promise{N: n, From: from, To: to, Words: p.Words, How: p.How})
	}
	return all
}

// lineOf is the line this viewer has of an event, or 0.
func (v *view) lineOf(seq int) int {
	i := slices.IndexFunc(v.lines, func(l Line) bool { return l.seq == seq })
	if i < 0 {
		return 0
	}
	return v.lines[i].N
}

// nameOf is what this viewer calls somebody.
func (v *view) nameOf(id string) string {
	if i := v.find(id); i >= 0 {
		return v.people[i].name
	}
	if c, ok := v.campaign.Character(id); ok && v.campaign.InParty(id) {
		return c.Name
	}
	return "somebody"
}

// wondering is what's still wondered about somebody, by a character looking for
// themselves, or by anybody for a viewer who may read their journals.
func (v *view) wondering(about string) []Wonder {
	var all []Wonder
	for _, id := range slices.Sorted(maps.Keys(v.learnt.Wondering)) {
		by := ""
		if v.Everyone() {
			by = v.nameOf(id)
		}
		for _, q := range v.learnt.Wondering[id] {
			if q.About == about {
				all = append(all, Wonder{by, q.What})
			}
		}
	}
	return all
}

// regards are the notes on somebody that this viewer may read.
func (v *view) regards(about string) []Note {
	var all []Note
	for _, id := range slices.Sorted(maps.Keys(v.learnt.Regards)) {
		written := v.learnt.Regards[id][about]
		if len(written) == 0 {
			continue
		}
		var words []string
		for _, r := range slices.Backward(written) {
			words = append(words, r.Words)
		}
		n := Note{Text: words[0], Before: words[1:]}
		if v.Everyone() {
			n.By = v.nameOf(id)
		}
		all = append(all, n)
	}
	return all
}

// deeds are how often somebody has done things, as far as this viewer has seen.
func (v *view) deeds(of string) []string {
	if of == v.As {
		return nil
	}
	var all []string
	for _, tally := range v.learnt.Between(v.As, of) {
		all = append(all, tally.Says(func(id string) string {
			if id == v.As {
				return "you"
			}
			return v.nameOf(id)
		}))
	}
	return all
}
