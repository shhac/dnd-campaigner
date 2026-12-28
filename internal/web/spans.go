package web

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

type spelling struct {
	runes    []rune
	person   string
	ordinary bool // also a word of the language, so not trusted to start a sentence
}

// spell lists the spellings of everyone this viewer can name, longest first. One
// that two people share is nobody's.
func (v *view) spell() []spelling {
	owners := map[string][]string{}
	for _, k := range v.people {
		name := k.name
		if c, ok := v.campaign.Character(k.id); ok {
			name = c.FullName
		}
		for _, s := range campaign.Spellings(name) {
			owners[s] = append(owners[s], k.id)
		}
	}
	var all []spelling
	for s, ids := range owners {
		if len(ids) == 1 {
			all = append(all, spelling{runes: []rune(straight(s)), person: v.look.handle(ids[0]), ordinary: v.look.words[strings.ToLower(s)]})
		}
	}
	slices.SortFunc(all, func(a, b spelling) int {
		if len(a.runes) != len(b.runes) {
			return len(b.runes) - len(a.runes)
		}
		return slices.Compare(a.runes, b.runes)
	})
	return all
}

func straight(s string) string { return strings.ReplaceAll(s, "’", "'") }

var written = regexp.MustCompile(`\*+([^*]+)\*+`)

// spans marks out the names and the written parts of a text.
func (v *view) spans(text string) []Span {
	var all []Span
	from := 0
	for _, m := range written.FindAllStringSubmatchIndex(text, -1) {
		all = append(all, v.named(text[from:m[0]], false)...)
		all = append(all, v.named(text[m[2]:m[3]], true)...)
		from = m[1]
	}
	return append(all, v.named(text[from:], false)...)
}

// saying is the same for what somebody says, with whatever they do in the middle of it
// set apart.
func (v *view) saying(text string) []Span {
	var all []Span
	for i, s := range game.Stretches(text) {
		if i > 0 {
			all = append(all, Span{Text: " "})
		}
		spans := v.spans(s.Text)
		for n := range spans {
			spans[n].Done = s.Done
		}
		all = append(all, spans...)
	}
	return all
}

// named picks out names. The longest wins, so that somebody's yard isn't taken
// for somebody.
func (v *view) named(text string, written bool) []Span {
	return divide(Span{Text: text, Written: written}, func(plain []rune, i int) (Span, int) {
		s, _ := v.spellingAt(plain, i)
		if m, _ := v.markAt("", plain, i); len(m.runes) > len(s.runes) {
			return Span{Is: m.is}, len(m.runes)
		}
		return Span{Person: s.person}, len(s.runes)
	})
}

// divide cuts a text wherever find says that a name starts, and how long it is.
func divide(text Span, find func(plain []rune, i int) (name Span, length int)) []Span {
	runes, plain := []rune(text.Text), []rune(straight(text.Text))
	var all []Span
	from := 0
	for i := 0; i < len(plain); {
		name, length := find(plain, i)
		if length == 0 {
			i++
			continue
		}
		if i > from {
			all = append(all, Span{Text: string(runes[from:i]), Written: text.Written})
		}
		name.Text, name.Written = string(runes[i:i+length]), text.Written
		all = append(all, name)
		i += length
		from = i
	}
	if from < len(runes) {
		all = append(all, Span{Text: string(runes[from:]), Written: text.Written})
	}
	return all
}

func (v *view) spellingAt(text []rune, i int) (spelling, bool) {
	if !unicode.IsUpper(text[i]) || (i > 0 && inWord(text[i-1])) {
		return spelling{}, false
	}
	for _, s := range v.spellings {
		end := i + len(s.runes)
		if end > len(text) || !slices.Equal(text[i:end], s.runes) || !endsWord(text[end:]) {
			continue
		}
		if s.ordinary && startsSentence(text[:i]) {
			continue
		}
		return s, true
	}
	return spelling{}, false
}

func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '-' }

// endsWord allows a possessive, and nothing else that would make it another word.
func endsWord(rest []rune) bool {
	if len(rest) > 1 && rest[0] == '\'' && rest[1] == 's' {
		rest = rest[2:]
	}
	if len(rest) > 0 && rest[0] == '\'' {
		rest = rest[1:]
	}
	return len(rest) == 0 || !(unicode.IsLetter(rest[0]) || unicode.IsDigit(rest[0]))
}

func startsSentence(before []rune) bool {
	s := strings.TrimRight(string(before), " \t\n“\"'‘(")
	return s == "" || strings.ContainsAny(s[len(s)-1:], ".!?:") || strings.HasSuffix(s, "…")
}
