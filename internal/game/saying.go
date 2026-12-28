package game

import (
	"regexp"
	"slices"
	"strings"
)

// This file has what somebody does in the middle of saying something, such as
// stopping to look at the clock. It's kept among their words, between brackets, so that
// it stays where it came.

var amid = regexp.MustCompile(`\s*\[([^\[\]]+)\]\s*`)

// Amid is something done, as it's kept among the words.
func Amid(doing string) string { return "[" + doing + "]" }

// Stretch is some of what somebody said, or something they did as they said it.
type Stretch struct {
	Text string
	Done bool
}

// Stretches takes a line apart into what was said and what was done, in order.
func Stretches(text string) []Stretch {
	var all []Stretch
	from := 0
	add := func(text string, done bool) {
		if strings.TrimSpace(text) != "" {
			all = append(all, Stretch{text, done})
		}
	}
	for _, m := range amid.FindAllStringSubmatchIndex(text, -1) {
		add(text[from:m[0]], false)
		add(text[m[2]:m[3]], true)
		from = m[1]
	}
	add(text[from:], false)
	return all
}

// Said is only the words, with something else, such as a space, wherever anything was
// done between them.
func Said(text, between string) string {
	var words []string
	for _, s := range Stretches(text) {
		if !s.Done {
			words = append(words, s.Text)
		}
	}
	return strings.Join(words, between)
}

// Blindly is a line as it reaches somebody who can't see whoever says it. They can tell
// that it stopped, and not why.
func Blindly(text string) string { return Said(text, " … ") }

func (e Event) heardOnly(by string) Event {
	if slices.Contains(e.Unseen, by) {
		e.Text, e.Mood = Blindly(e.Text), ""
	}
	e.Unseen = nil // who can't see is nobody else's to know
	return e
}
