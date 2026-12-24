// Package names finds out what the names said in play are names of, so that the
// page can show people and places differently. A name that the campaign doesn't
// explain is put to a model, which is given only the words that it was said in,
// and so can't give anything away.
package names

import (
	"regexp"
	"slices"
	"strings"
)

// proper is a name inside a sentence: a word with a capital, and any that follow
// from it, such as "Friends of the Canal".
var proper = regexp.MustCompile(`\p{Lu}[\p{L}'-]+(?:(?: of the| of| de la| de| la| van| von)? \p{Lu}[\p{L}'-]+)*`)

// i is "I" and what's made from it, which has a capital anywhere.
var i = regexp.MustCompile(`\bI('\w+)?\b`)

// never are words that can have a capital without being a name, as when somebody
// shouts or a line breaks.
var never = strings.Fields("A An And Are As At But By Did Do For From God Gods Had Has Have He Her Him His How If In Is It It's Its Like My No Not Now Of Oh On Or Our Out She So That The Their Them Then There These They This Those To Up Was We Were What When Where Which Who Why With Yes You Your Mr Mrs Ms Dr Sir Madam Monday Tuesday Wednesday Thursday Friday Saturday Sunday January February March April May June July August September October November December")

// titled are short forms whose full stop doesn't end a sentence.
var titled = regexp.MustCompile(`\b(?:Mr|Mrs|Ms|Dr|St)\.$`)

// Unsure lists the names in a text. One that starts a sentence is left until it
// turns up inside one, since every sentence has a capital there and "Ask Wren"
// isn't anybody's name.
func Unsure(text string) []string {
	text = strings.ReplaceAll(text, "’", "'")
	var all []string
	for _, at := range proper.FindAllStringIndex(i.ReplaceAllString(text, "i$1"), -1) {
		if !inside(text[:at[0]]) {
			continue
		}
		name := text[at[0]:at[1]]
		if first, rest, more := strings.Cut(name, " "); more && slices.Contains(never, first) && !strings.HasPrefix(first, "M") {
			name = rest
		}
		name = strings.TrimSuffix(strings.TrimRight(name, "'-"), "'s")
		if slices.Contains(never, name) || slices.Contains(all, name) || strings.ToUpper(name) == name {
			continue
		}
		all = append(all, name)
	}
	return all
}

// inside is whether a word that comes after this is in the middle of a sentence.
func inside(before string) bool {
	gap := strings.TrimRight(before, "*")
	said := strings.TrimRight(gap, " \t\n(-—")
	switch {
	case said == "" || said == gap: // or it's the end of a longer word, or just inside quotes
		return false
	case titled.MatchString(said):
		return true
	}
	return !strings.HasSuffix(said, "…") && !strings.ContainsAny(said[len(said)-1:], ".!?:\"") && !strings.HasSuffix(said, "“") && !strings.HasSuffix(said, "”")
}
