package web

import (
	"slices"
	"strings"
	"unicode"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// answers finds what somebody is replying to, if other people have spoken since,
// so that a late reply still makes sense. It goes only by names this viewer
// knows and words they were sent.
func (v *view) answers(e game.Event, line Line) *Answered {
	if e.Kind != game.Speech {
		return nil
	}
	to := spokenTo(line)
	if len(to) == 0 {
		return nil
	}
	return v.waiting(e.Actor, line.From, to[0]) // anybody named later is only mentioned, or gets a word of their own
}

func spokenTo(line Line) []string {
	to := slices.Clone(line.Aimed)
	for _, s := range line.Text {
		if s.Person != "" && !s.Done && s.Person != line.From && !slices.Contains(to, s.Person) {
			to = append(to, s.Person)
		}
	}
	return to
}

// waiting is the last thing one person said to the other that they've had no turn
// to answer, unless it was said only just now.
func (v *view) waiting(by, from, to string) *Answered {
	since, mine := v.sinceTurn(from)
	if slices.ContainsFunc(mine, func(l Line) bool { return l.Answers != nil && l.Answers.From == to }) {
		return nil
	}
	others := false // someone else has spoken since
	for _, l := range slices.Backward(since) {
		if l.Kind != game.Speech {
			continue
		}
		if l.From != to {
			others = true
			continue
		}
		if !slices.Contains(l.seenBy, by) {
			continue
		}
		asked := spokenTo(l)
		if len(asked) == 0 {
			return nil // it could be this they're answering, and nothing says so
		}
		if !slices.Contains(asked, from) {
			continue
		}
		if said := v.point(l, from); others && said != "" {
			return &Answered{From: to, FromName: l.FromName, Text: said}
		}
		return nil
	}
	return nil
}

// sinceTurn is what has been shown since somebody's last turn, and what they have
// done already in this one. A turn begins after the narration or somebody else's
// words.
func (v *view) sinceTurn(from string) (since, mine []Line) {
	at := len(v.lines)
	for ; at > 0; at-- {
		l := v.lines[at-1]
		if l.From != from && (l.Kind == game.Narration || l.Kind == game.Speech) {
			break
		}
		if l.From == from {
			mine = append(mine, l)
		}
	}
	start := at
	for start > 0 && v.lines[start-1].From != from {
		start--
	}
	return v.lines[start:at], mine
}

// brief is how many letters are few enough to quote whole.
const brief = 110

// point is what's most likely to be answered: all of it if it's short, or else
// the last question once they've been named, or the sentence that names them.
func (v *view) point(l Line, to string) string {
	raw := game.Said(game.Unquoted(l.raw), " ")
	all := sentences(raw)
	if len(all) == 0 || len([]rune(raw)) <= brief {
		return strings.TrimSpace(raw)
	}
	named := -1
	for i, s := range all {
		if slices.ContainsFunc(v.spans(s), func(p Span) bool { return p.Person == to }) {
			named = i
		}
	}
	for _, s := range slices.Backward(all[max(named, 0):]) {
		if strings.HasSuffix(s, "?") {
			return s
		}
	}
	if named >= 0 {
		return all[named]
	}
	return all[len(all)-1]
}

func sentences(text string) []string {
	runes := []rune(text)
	var all []string
	from := 0
	add := func(to int) {
		start, end := from, to
		for start < end && unicode.IsSpace(runes[start]) {
			start++
		}
		for end > start && unicode.IsSpace(runes[end-1]) {
			end--
		}
		if start < end {
			all = append(all, string(runes[start:end]))
		}
		from = to
	}
	for i, r := range runes {
		stops := (r == '.' || r == '?' || r == '!') && i > 0 && runes[i-1] != '.'
		if stops && i+2 < len(runes) && unicode.IsSpace(runes[i+1]) && !unicode.IsLower(runes[i+2]) {
			add(i + 1)
		}
	}
	add(len(runes))
	return all
}
