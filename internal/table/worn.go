package table

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// This file tells people which phrases they've worn out. A model can't hear its
// own habits, and somebody reading for an hour hears nothing else.

const (
	wornSince = 40 // how many of somebody's own lines are looked back over
	wornTimes = 4  // how many of them have it before it's worn
	wornMost  = 4  // how many phrases they're told of
	wornLong  = 5  // the most words in one
)

var (
	word = regexp.MustCompile(`[\p{L}][\p{L}'-]*`)
	// small are words that don't make a phrase anybody would notice.
	small = strings.Fields("a an and are as at be been but by can could did do does don't for from get go got had has have he her here him his how i i'd i'll i'm i've if in into is isn't it it's its just like my no not now of on one or our out over she so some than that that's the their them then there they they're this to up us was we we're were what when where which who will with would you you'd you'll you're your yours")
)

// wornOut is the phrases somebody has used too often lately, longest and then
// commonest first.
func (t *Table) wornOut(id string) []string {
	in := map[string]int{}
	lines := 0
	for _, e := range slices.Backward(t.Log.Events()) {
		if e.Actor != id || !slices.Contains([]game.Kind{game.Narration, game.Speech, game.Action, game.Attempt}, e.Kind) {
			continue
		}
		for phrase := range t.phrases(e.Text) {
			in[phrase]++
		}
		if lines++; lines == wornSince {
			break
		}
	}
	maps.DeleteFunc(in, func(_ string, n int) bool { return n < wornTimes })
	for phrase, n := range in { // part of a longer one that is just as common
		for other, m := range in {
			if other != phrase && m >= n && strings.Contains(" "+other+" ", " "+phrase+" ") {
				delete(in, phrase)
			}
		}
	}
	all := slices.SortedFunc(maps.Keys(in), func(a, b string) int { return cmp.Or(in[b]-in[a], cmp.Compare(a, b)) })
	return all[:min(len(all), wornMost)]
}

// phrases is every run of words in a text that could be a habit. Names aren't:
// there's only one thing to call somebody.
func (t *Table) phrases(text string) map[string]bool {
	found := map[string]bool{}
	for _, clause := range regexp.MustCompile(`[.,;:!?…—“”"()\n]+`).Split(strings.ReplaceAll(text, "’", "'"), -1) {
		words := word.FindAllString(clause, -1)
		for i := range words {
			telling := 0
			for n := 1; n <= wornLong && i+n <= len(words); n++ {
				w := words[i+n-1]
				if t.isName(w, i+n-1 > 0) {
					break
				}
				if !slices.Contains(small, strings.ToLower(w)) {
					telling++
				}
				if n > 1 && (telling > 1 || telling == 1 && n > 3) {
					found[strings.ToLower(strings.Join(words[i:i+n], " "))] = true
				}
			}
		}
	}
	return found
}

func (t *Table) isName(w string, inside bool) bool {
	if w == strings.ToLower(w) || strings.HasPrefix(w, "I'") || w == "I" {
		return false
	}
	return inside || t.Campaign.Answers(w) || t.Campaign.Knows(w)
}

// habits says so to whoever has them, as their turn starts.
func (t *Table) habits(id string) string {
	worn := t.wornOut(id)
	if len(worn) == 0 {
		return ""
	}
	return "You've said or done these so often lately that they've stopped meaning anything, so leave them out this time: “" + strings.Join(worn, "”; “") + "”.\n\n"
}
