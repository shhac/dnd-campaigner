package screen

import (
	"regexp"
	"unicode/utf8"
)

const (
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	italic = "\x1b[3m"
	reset  = "\x1b[0m"
)

// outsider is the colour of everyone outside the party.
const outsider = "\x1b[33m"

// palette is for the party. Terminals let people choose these colours, so they
// suit a light or a dark background.
var palette = []string{"\x1b[36m", "\x1b[32m", "\x1b[35m", "\x1b[34m", "\x1b[31m", "\x1b[96m", "\x1b[92m", "\x1b[95m", "\x1b[94m"}

var escape = regexp.MustCompile("\x1b\\[[0-9;]*m")

// printed is how much room text takes up.
func printed(text string) int { return utf8.RuneCountInString(escape.ReplaceAllString(text, "")) }

func (s *Screen) paint(style, text string) string {
	if !s.Colour || style == "" || text == "" {
		return text
	}
	return style + text + reset
}

// colour is a party member's own. The Game Master goes without.
func (s *Screen) colour(id string) string {
	if _, ok := s.campaign.Character(id); !ok {
		return ""
	}
	if s.colours[id] == "" {
		s.colours[id] = palette[len(s.colours)%len(palette)]
	}
	return s.colours[id]
}
