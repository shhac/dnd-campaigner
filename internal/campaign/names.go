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

// Resolve finds the one party member who answers to a name. A name that two of
// them share finds neither, since guessing could tell one of them a secret meant
// for the other.
func (c *Campaign) Resolve(name string) (Character, bool) {
	found := c.answering(fold(name))
	if len(found) != 1 {
		return Character{}, false
	}
	return found[0], true
}

func (c *Campaign) answering(folded string) []Character {
	var found []Character
	for _, m := range c.Party {
		if slices.Contains(m.answersTo, folded) {
			found = append(found, m)
		}
	}
	return found
}

// Mentioned reports whether spoken text names this character.
func (m Character) Mentioned(text string) bool {
	return slices.ContainsFunc(words(text), func(w string) bool { return slices.Contains(m.answersTo, w) })
}

// Answers reports whether anyone in the party goes by a name.
func (c *Campaign) Answers(name string) bool { return len(c.answering(fold(name))) > 0 }

// Goes reports whether a name means someone known by any of these: the whole of
// one, or a proper name within it.
func Goes(name string, by ...string) bool { return slices.Contains(forms(by), fold(name)) }

// Named reports whether a text mentions someone known by any of these.
func Named(text string, by ...string) bool {
	text = " " + fold(text) + " "
	return slices.ContainsFunc(forms(by), func(f string) bool { return strings.Contains(text, " "+f+" ") })
}

func forms(names []string) []string {
	var all []string
	for _, name := range names {
		if fold(name) == "" {
			continue
		}
		all = append(all, fold(name))
		for _, w := range strings.Fields(name) {
			proper := unicode.IsUpper([]rune(w)[0]) && !slices.Contains([]string{"the", "a", "an"}, fold(w))
			if proper && fold(w) != "" {
				all = append(all, fold(w))
			}
		}
	}
	return all
}

// Slug is a name as a file would be called.
func Slug(name string) string { return strings.ReplaceAll(fold(name), " ", "-") }
