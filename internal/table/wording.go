package table

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file tells what somebody says from what they do as they say it.

// starred is whatever has been put between asterisks: a stage direction, or a word or
// two that they lean on.
var starred = regexp.MustCompile(`\*+([^*]+)\*+`)

// written is somebody putting words down or reading them, which can be quoted as what
// they do.
var written = regexp.MustCompile(`(?i)\b(writes?|writing|written|pens?|scratch(es|ing)?|scrawls?|scribbles?|chalks?|carves?|paints?|prints?|signs?|note|letters|label|spells? out)\b`)

// spokenOnly leaves stage directions out of what somebody says, and has what to tell
// them if there were any.
func spokenOnly(text string) (words, told string) {
	var left []string
	from := 0
	var kept strings.Builder
	for _, m := range starred.FindAllStringSubmatchIndex(text, -1) {
		if inner := text[m[2]:m[3]]; directs(text[:m[0]], inner, text[m[1]:]) {
			kept.WriteString(strings.TrimRight(text[from:m[0]], " ") + " ")
			from = m[1] + len(text[m[1]:]) - len(strings.TrimLeft(text[m[1]:], " "))
			left = append(left, "“"+strings.TrimSpace(inner)+"”")
		}
	}
	if len(left) == 0 {
		return text, ""
	}
	kept.WriteString(text[from:])
	return strings.TrimSpace(kept.String()), " Nobody heard " + strings.Join(left, " or ") + ", which reads as something done, not said. Do that by itself."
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
