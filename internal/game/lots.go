package game

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// This file is about having several of a thing, such as three letters or ten torches, so
// that somebody can part with one and keep the rest.

var numbers = []string{"", "", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}

const numbered = `\d+|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve`

var (
	lot = regexp.MustCompile(`(?i)^(` + numbered + `) (.+)$`)
	// LotOf finds how many of something a line of a sheet says there are.
	LotOf = regexp.MustCompile(`(?i)\b(?:` + numbered + `) (?:[\pL’'-]+ ){0,4}?[\pL’'-]+s\b(?: of [\pL’'-]+)?`)

	oneOf  = regexp.MustCompile(`(?i)^one of (?:the |my |his |her |their |your )?(?:(?:` + numbered + `) )?`)
	single = regexp.MustCompile(`(?i)^(?:(?:the |my |his |her |their |your )?(?:one|another|first|second|third|fourth|fifth|other|last|spare|next) |an? )`)
	someOf = regexp.MustCompile(`(?i)^(?:the |my |his |her |their |your )?(` + numbered + `) (?:of (?:the |my |his |her |their |your )?(?:(?:` + numbered + `) )?)?`)
)

func howMany(word string) int {
	if n, err := strconv.Atoi(word); err == nil {
		return n
	}
	return slices.Index(numbers, strings.ToLower(word))
}

// Lot is how many there are of something, and what they are, if its name says so.
func Lot(name string) (int, string, bool) {
	m := lot.FindStringSubmatch(Bare(name))
	if m == nil || howMany(m[1]) < 2 {
		return 0, "", false
	}
	if head, _, _ := strings.Cut(m[2], " of "); !strings.HasSuffix(head, "s") { // 50 ft hempen rope is one thing
		return 0, "", false
	}
	return howMany(m[1]), m[2], true
}

// Portion is how many of a lot somebody means, and what to call those. It isn't one if
// they mean the lot, or something else.
func Portion(what, whole string) (int, string, bool) {
	total, of, many := Lot(whole)
	if !many {
		return 0, "", false
	}
	what = strings.TrimRight(strings.Join(strings.Fields(what), " "), ".")
	n, rest := 0, what
	switch {
	case oneOf.MatchString(what):
		n, rest = 1, oneOf.ReplaceAllString(what, "")
	case single.MatchString(what):
		n, rest = 1, single.ReplaceAllString(what, "")
	case someOf.MatchString(what):
		n, rest = howMany(someOf.FindStringSubmatch(what)[1]), someOf.ReplaceAllString(what, "")
	}
	rest = Bare(rest)
	if !Within(Words(rest), Words(of)) {
		return 0, "", false
	}
	if n == 0 && !Within(strings.Fields(strings.ToLower(rest)), strings.Fields(strings.ToLower(of))) {
		n = 1 // a letter, of three letters
	}
	if n < 1 || n >= total {
		return 0, "", false
	}
	return n, count(n, rest), true
}

// Without is what's left of a lot once so many are gone.
func Without(whole string, gone int) string {
	total, of, _ := Lot(whole)
	return count(max(total-gone, 1), of)
}

func count(n int, of string) string {
	switch {
	case n == 1:
		return singular(of)
	case n < len(numbers):
		return numbers[n] + " " + of
	}
	return strconv.Itoa(n) + " " + of
}

// singular is what one of these is called.
func singular(of string) string {
	head, after, _ := strings.Cut(of, " of ")
	words := strings.Fields(head)
	words[len(words)-1] = one(words[len(words)-1])
	head = strings.Join(words, " ")
	if after == "" {
		return head
	}
	return head + " of " + after
}

// divides takes some of a lot from somebody, who keeps the rest. What they began with is
// only on their sheet, so what's left of it is theirs as something they've come by.
func (s *State) divides(x Exchange) {
	whole := Thing{Name: x.Of}
	if i := slices.IndexFunc(s.Things[x.From], func(t Thing) bool {
		_, _, some := Portion(x.Name, t.Name)
		return some || strings.EqualFold(t.Name, x.Of)
	}); i >= 0 {
		whole = s.Things[x.From][i]
	}
	s.parts(x.From, whole.Name)
	s.gets(x.From, Thing{Name: Without(whole.Name, x.Many), Notes: whole.Notes})
}
