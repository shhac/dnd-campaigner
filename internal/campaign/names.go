package campaign

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	title    = regexp.MustCompile(`(?m)^#\s+(.+?)\s*$`)
	nickname = regexp.MustCompile(`\(["“](.+?)["”]\)`)
)

func heading(text, otherwise string) string {
	m := title.FindStringSubmatch(text)
	if m == nil {
		return otherwise
	}
	return m[1]
}

// shortName is what the table calls someone: `Fikru ("Sparks")` is Fikru, and
// Vieno Kettunen is Vieno.
func shortName(full string) string {
	fields := strings.Fields(nickname.ReplaceAllString(full, ""))
	if len(fields) == 0 {
		return full
	}
	return fields[0]
}

// names are the folded forms a character answers to. The folder's name is
// included because it is spelt without accents.
func names(id, full string) []string {
	all := []string{fold(id), fold(nickname.ReplaceAllString(full, ""))}
	all = append(all, words(full)...)
	for part := range strings.SplitSeq(id, "-") {
		all = append(all, fold(part))
	}
	return all
}

func fold(s string) string { return strings.Join(words(s), " ") }

// words splits text into lower-case words, keeping an apostrophe or hyphen that
// is inside a name.
func words(text string) []string {
	var found []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("'’-", r)
	}) {
		w = strings.Trim(strings.ReplaceAll(w, "’", "'"), "'-")
		w = strings.TrimSuffix(w, "'s")
		if w != "" {
			found = append(found, w)
		}
	}
	return found
}
