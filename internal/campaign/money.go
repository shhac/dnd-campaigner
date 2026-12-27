package campaign

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// Money is what a campaign's people pay with. Coins that can be changed for each
// other go together, by what each is worth in the smallest of them.
type Money []map[string]int

var ordinary = Money{{"gp": 100, "sp": 10, "cp": 1}}

// Sum is an amount of one sort of money, in its smallest coin.
type Sum struct {
	Coin string
	Many int
}

var (
	coins       = regexp.MustCompile(`^` + many + ` (.+)$`)
	inBrackets  = regexp.MustCompile(`\s*\([^)]*\)`)
	betweenSums = regexp.MustCompile(`\s*(?:,|\band\b)\s*`)
	theirs      = regexp.MustCompile(`^(?:the|those|these|all|my|your|his|her|their|our) `)
	counting    = strings.Fields("none one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen")
	tens        = strings.Fields("none ten twenty thirty forty fifty sixty seventy eighty ninety")
)

// many is a number in figures or words, up to ninety-nine if it's in words.
const many = `(\d{1,6}|an?|(?:(?:twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety)(?:[- ](?:one|two|three|four|five|six|seven|eight|nine))?)|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen)`

// Read is how much money some words mean, such as "2 crowns and a bit", and
// whether they are about money at all. What comes after several coins only says which
// ones, as in "the forty bits on the table".
func (m Money) Read(text string) (Sum, bool) {
	var total Sum
	for _, part := range betweenSums.Split(theirs.ReplaceAllString(strings.ToLower(strings.TrimSpace(text)), ""), -1) {
		found := coins.FindStringSubmatch(part)
		if found == nil {
			return Sum{}, false
		}
		smallest, worth, ok := m.coin(found[2])
		if !ok && number(found[1]) > 1 {
			smallest, worth, ok = m.which(found[2])
		}
		if !ok || (total.Coin != "" && total.Coin != smallest) {
			return Sum{}, false
		}
		total.Coin = smallest
		total.Many += worth * number(found[1])
	}
	return total, total.Many > 0
}

func number(word string) int {
	if n, err := strconv.Atoi(word); err == nil {
		return n
	}
	ten, one, _ := strings.Cut(strings.ReplaceAll(word, "-", " "), " ")
	if n := slices.Index(tens, ten); n > 1 {
		return 10*n + max(0, slices.Index(counting, one))
	}
	return max(1, slices.Index(counting, word)) // or "a"
}

// which finds the coins that some words start with, if there are more after them. "Bits
// of string" aren't coins.
func (m Money) which(text string) (smallest string, worth int, ok bool) {
	for _, sort := range m {
		for coin, worth := range sort {
			if rest, found := strings.CutPrefix(text, plural(coin)+" "); found && !strings.HasPrefix(rest, "of ") {
				return ordered(sort)[len(sort)-1], worth, true
			}
		}
	}
	return "", 0, false
}

// Telling is what tells whether some words speak of at least this much money.
func (m Money) Telling(s Sum) func(text string) bool {
	var names []string
	for _, sort := range m {
		for coin := range sort {
			names = append(names, regexp.QuoteMeta(plural(coin)), regexp.QuoteMeta(coin))
		}
	}
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	amounts := regexp.MustCompile(`\b` + many + ` (` + strings.Join(names, "|") + `)\b`)
	return func(text string) bool {
		text = strings.ToLower(text)
		told, end := 0, 0
		for _, at := range amounts.FindAllStringSubmatchIndex(text, -1) {
			if told > 0 && !slices.Contains([]string{",", "and", ", and"}, strings.TrimSpace(text[end:at[0]])) {
				told = 0 // it's another amount, and not more of the last one
			}
			end = at[1]
			if smallest, worth, ok := m.coin(text[at[4]:at[5]]); ok && smallest == s.Coin {
				told += worth * number(text[at[2]:at[3]])
			}
			if told >= s.Many {
				return true
			}
		}
		return false
	}
}

// coin finds a coin by its name, and the smallest one that goes with it.
func (m Money) coin(name string) (smallest string, worth int, ok bool) {
	for _, sort := range m {
		for coin, worth := range sort {
			if name == coin || name == plural(coin) {
				return ordered(sort)[len(sort)-1], worth, true
			}
		}
	}
	return "", 0, false
}

// ordered is some coins that go together, the most valuable first.
func ordered(sort map[string]int) []string {
	return slices.SortedFunc(maps.Keys(sort), func(a, b string) int { return cmp.Or(sort[b]-sort[a], cmp.Compare(a, b)) })
}

func plural(coin string) string {
	switch {
	case len(coin) <= 2: // gp
		return coin
	case strings.HasSuffix(coin, "y"):
		return strings.TrimSuffix(coin, "y") + "ies"
	}
	return coin + "s"
}

// Say puts an amount into as few coins as it can.
func (m Money) Say(s Sum) string {
	i := slices.IndexFunc(m, func(sort map[string]int) bool { _, ok := sort[s.Coin]; return ok })
	if i < 0 || s.Many == 0 {
		return "no " + plural(s.Coin)
	}
	var parts []string
	for _, coin := range ordered(m[i]) {
		many := s.Many / m[i][coin]
		s.Many %= m[i][coin]
		switch many {
		case 0:
		case 1:
			parts = append(parts, "1 "+coin)
		default:
			parts = append(parts, fmt.Sprintf("%d %s", many, plural(coin)))
		}
	}
	return strings.Join(parts, ", ")
}

// First is the most valuable coin, in the plural.
func (m Money) First() string { return plural(ordered(m[0])[0]) }

// Names are the coins there are, for somebody who asks for another.
func (m Money) Names() string {
	var all []string
	for _, sort := range m {
		for _, coin := range ordered(sort) {
			all = append(all, plural(coin))
		}
	}
	return strings.Join(all, ", ")
}

// begins is the money a sheet starts somebody with. What follows the first full
// stop is prose.
func (m Money) begins(sheet string) (map[string]int, error) {
	_, after, _ := strings.Cut(sheet, "\n### Currency\n")
	line, _, _ := strings.Cut(strings.TrimSpace(after), "\n")
	line, _, _ = strings.Cut(inBrackets.ReplaceAllString(line, ""), ".")
	purse := map[string]int{}
	if line = strings.TrimSpace(line); line == "" || strings.EqualFold(line, "None") {
		return purse, nil
	}
	for part := range strings.SplitSeq(line, ",") {
		sum, ok := m.Read(part)
		if !ok {
			return purse, fmt.Errorf("the Currency starts with %q, which isn't money here. Write it like \"2 %s\", then a full stop before anything else, or \"None.\" The money here is: %s", strings.TrimSpace(part), m.First(), m.Names())
		}
		purse[sum.Coin] += sum.Many
	}
	return purse, nil
}

// Purse is the money somebody has: what they started with, until play changes it.
func (m Character) Purse(s game.State) map[string]int {
	purse := maps.Clone(m.money)
	if purse == nil {
		purse = map[string]int{}
	}
	maps.Copy(purse, s.Purses[m.ID])
	return purse
}

// Wealth is a purse in words, or nothing if it's empty.
func (m Money) Wealth(purse map[string]int) string {
	var all []string
	for _, coin := range slices.Sorted(maps.Keys(purse)) {
		if purse[coin] > 0 {
			all = append(all, m.Say(Sum{coin, purse[coin]}))
		}
	}
	return strings.Join(all, ", ")
}
