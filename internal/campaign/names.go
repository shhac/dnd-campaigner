package campaign

import (
	"regexp"
	"slices"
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

// titles go in front of a name, or stand in for one, and belong to nobody.
var titles = strings.Fields("the a an of and captain commander corporal councillor director doctor dr elder father general guildmaster high inspector king lady lieutenant lord madam magister master mistress mother old prince princess private professor queen quiet reeve saint sergeant sister brother sir speaker warden young")

// Spellings are the ways a name can be written in a text, exactly as they would
// be: whole, by nickname, and by any proper name inside it that isn't a title. A
// description such as "the woman with the ladle" has none.
func Spellings(full string) []string {
	var all []string
	add := func(name string) {
		if name != "" && !slices.Contains(all, name) {
			all = append(all, name)
		}
	}
	plain := strings.Join(strings.Fields(nickname.ReplaceAllString(full, "")), " ")
	parts := strings.Fields(plain)
	if len(parts) == 0 || !unicode.IsUpper([]rune(parts[0])[0]) || slices.Contains(articles, strings.ToLower(parts[0])) {
		return nil
	}
	if len(parts) > 1 {
		add(plain)
	}
	if m := nickname.FindStringSubmatch(full); m != nil {
		add(m[1])
	}
	for _, w := range parts {
		w = strings.Trim(w, ",.()\"“”")
		if w == "" || !unicode.IsUpper([]rune(w)[0]) || slices.Contains(titles, strings.ToLower(w)) {
			continue
		}
		add(w)
		if before, _, inside := strings.Cut(strings.ReplaceAll(w, "’", "'"), "'"); inside && len([]rune(before)) > 3 {
			add(before)
		}
	}
	return all
}

var articles = []string{"the", "a", "an"}
