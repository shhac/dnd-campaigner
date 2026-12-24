package web

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

const skill = "skill"

// mark is a way of writing a name that isn't that of anybody this viewer has
// met: a place, a person they have only heard of, or a skill.
type mark struct {
	runes []rune
	is    string
	// word is the name in lower case. One that is also a word of the language, as
	// any skill's is, can't be trusted to start a sentence.
	word string
}

// learnNames takes in what some names are the names of, and says whether that
// was news.
func (v *view) learnNames(names ...game.Name) bool {
	before := len(v.marks)
	for _, n := range names {
		for _, spelt := range spelt(n) {
			runes := []rune(straight(spelt))
			if !slices.ContainsFunc(v.marks, func(m mark) bool { return slices.Equal(m.runes, runes) }) {
				v.marks = append(v.marks, mark{runes, n.Is, strings.ToLower(spelt)})
			}
		}
	}
	slices.SortStableFunc(v.marks, func(a, b mark) int { return cmp.Compare(len(b.runes), len(a.runes)) })
	return len(v.marks) > before
}

// spelt is how a name can be written. A place whose name is only a description,
// such as the yard, is too ordinary to pick out unless it's longer than a word.
func spelt(n game.Name) []string {
	switch n.Is {
	case game.Person:
		return campaign.Spellings(n.Name)
	case game.Place, skill:
		name := game.Bare(n.Name)
		if name == "" || (strings.ToLower(name) == name && !strings.Contains(name, " ")) {
			return nil
		}
		return []string{name}
	}
	return nil
}

// skills are the names of what a character can do that only happens once or
// twice, as their sheet has them. They show who somebody is, so only their owner
// has them marked. The eighteen that everybody has are marked for everybody, but
// only with a capital, since "a performance" is just a word.
func skills(c campaign.Character, private bool) []game.Name {
	var all []game.Name
	for _, name := range campaign.SkillNames() {
		all = append(all, game.Name{Name: strings.ToUpper(name[:1]) + name[1:], Is: skill})
	}
	if !private {
		return all
	}
	for _, counted := range c.Sheet.Counts {
		if unicode.IsUpper([]rune(counted.Name)[0]) {
			all = append(all, game.Name{Name: counted.Name, Is: skill})
		}
	}
	return all
}

// marked picks out marks in text that was sent before they were learnt, wherever
// it isn't already a name.
func (v *view) marked(spans []Span) []Span {
	var all []Span
	before := ""
	for _, s := range spans {
		if s.Person != "" || s.Is != "" {
			all = append(all, s)
		} else {
			all = append(all, divide(s, func(plain []rune, i int) (Span, int) {
				m, _ := v.markAt(before, plain, i)
				return Span{Is: m.is}, len(m.runes)
			})...)
		}
		before += s.Text
	}
	return all
}

// markAt is the mark that starts at i, if one does. before is whatever came
// ahead of the text.
func (v *view) markAt(before string, text []rune, i int) (mark, bool) {
	if i > 0 && inWord(text[i-1]) || !unicode.IsLetter(text[i]) {
		return mark{}, false
	}
	for _, m := range v.marks {
		end := i + len(m.runes)
		if end > len(text) || !slices.Equal(text[i:end], m.runes) || !endsWord(text[end:]) {
			continue
		}
		if (v.look.words[m.word] || m.is == skill) && startsSentence([]rune(before+string(text[:i]))) {
			continue
		}
		return m, true
	}
	return mark{}, false
}

// remark goes back over what this viewer has been sent, now that they know what
// more names mean, and remembers which lines look different for it.
func (v *view) remark() {
	lines := slices.Clone(v.lines) // whoever was given these is still reading them
	for i, l := range lines {
		text := v.marked(l.Text)
		if len(text) == len(l.Text) {
			continue
		}
		lines[i].Text = text
		v.remarked = append(v.remarked, i)
	}
	v.lines = lines
}
