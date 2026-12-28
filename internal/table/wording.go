package table

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// This file tells what somebody says from what they do as they say it.

// starred is whatever has been put between asterisks: something they do, or a word or
// two that they lean on. Between brackets it can only be something they do.
var starred = regexp.MustCompile(`\*+[^*]+\*+|\[[^\[\]]+\]`)

// written is somebody putting words down or reading them, which can be quoted as what
// they do.
var written = regexp.MustCompile(`(?i)\b(writes?|writing|written|pens?|scratch(es|ing)?|scrawls?|scribbles?|chalks?|carves?|paints?|prints?|signs?|note|letters|label|spells? out)\b`)

const (
	// maxAmid is how much somebody can do in the middle of a line, and maxPauses how
	// often. Anything more is worth doing by itself.
	maxAmid   = 80
	maxPauses = 2
	// maxFidgets is how many lines in a row can have something like that in them.
	maxFidgets = 2
)

// spokenOnly tells what somebody does as they say something from the words, and keeps
// it among them if it's small enough. If it isn't, it's left out, and they're told.
func spokenOnly(text string) (words, told string) {
	var left []string
	from, pauses := 0, 0
	var kept strings.Builder
	for _, m := range starred.FindAllStringIndex(text, -1) {
		inner := strings.TrimSpace(strings.Trim(text[m[0]:m[1]], "*[]"))
		if inner == "" || (text[m[0]] == '*' && !directs(text[:m[0]], inner, text[m[1]:])) {
			continue
		}
		kept.WriteString(strings.TrimRight(text[from:m[0]], " ") + " ")
		from = m[1] + len(text[m[1]:]) - len(strings.TrimLeft(text[m[1]:], " "))
		if pauses++; pauses > maxPauses || tooLong(inner, maxAmid) {
			left = append(left, "“"+inner+"”")
			continue
		}
		kept.WriteString(game.Amid(inner) + " ")
	}
	kept.WriteString(text[from:])
	words = strings.TrimSpace(kept.String())
	if strings.TrimSpace(game.Said(words, "")) == "" {
		return "", ""
	}
	if len(left) == 0 {
		return words, ""
	}
	return words, fmt.Sprintf(" Nobody saw %s: only %d small things, of a few words each, fit in the middle of what you say. Do the rest by itself.", strings.Join(left, " or "), maxPauses)
}

// fidgets tells somebody who keeps doing things as they talk to stop for a while, since
// it soon says nothing. A model can't see that every line it writes has one.
func (t *Table) fidgets(id string) string {
	lines := 0
	for _, e := range slices.Backward(t.Log.Events()) {
		if e.Kind != game.Speech || e.Actor != id {
			continue
		}
		if game.Said(e.Text, "") == e.Text {
			break
		}
		if lines++; lines == maxFidgets {
			return fmt.Sprintf(" Each of your last %d lines had something done in the middle of it, and by now nobody notices. Let the next few be words alone.", maxFidgets)
		}
	}
	return ""
}

// directs is whether something between asterisks is what they do, not a word they lean
// on. A word or two is a direction only if it stands by itself.
func directs(before, inner, after string) bool {
	inner = strings.TrimSpace(inner)
	n := len(strings.Fields(inner))
	if n > 2 {
		return true
	}
	last, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(before))
	next, _ := utf8.DecodeRuneInString(strings.TrimSpace(after))
	if (strings.TrimSpace(before) != "" && !strings.ContainsRune(".!?…”\"", last)) || strings.ContainsRune(".,;:!?…", next) {
		return false
	}
	first, _ := utf8.DecodeRuneInString(inner)
	return unicode.IsLower(first) || (n == 2 && strings.HasSuffix(inner, "."))
}
