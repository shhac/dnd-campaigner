// Package dice rolls the game's dice. Every roll in play goes through a Roller,
// so a test can fix the results and a model can never supply one.
package dice

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	maxDice  = 100
	maxSides = 1000
)

// Roller returns a whole number from 1 to sides.
type Roller func(sides int) int

// Fair rolls from the operating system's random source.
func Fair(sides int) int {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(sides)))
	if err != nil {
		panic("dice: no source of randomness: " + err.Error())
	}
	return int(n.Int64()) + 1
}

// Mode is whether a d20 is rolled with advantage or disadvantage.
type Mode string

const (
	Normal       Mode = "normal"
	Advantage    Mode = "advantage"
	Disadvantage Mode = "disadvantage"
)

// Result is one finished roll.
type Result struct {
	Expr     string `json:"expr"`
	Dice     []int  `json:"dice"`
	Kept     []int  `json:"kept"`
	Modifier int    `json:"modifier"`
	Total    int    `json:"total"`
}

// String shows the working, such as "2d20kh1+3: [4 17] → 20".
func (r Result) String() string { return fmt.Sprintf("%s: %v → %d", r.Expr, r.Dice, r.Total) }

// Mode is whether it was a roll with advantage or disadvantage.
func (r Result) Mode() Mode {
	e, err := parse(r.Expr)
	switch {
	case err != nil || e.sides != 20 || e.count != 2 || e.keep != 1:
		return Normal
	case e.lowest:
		return Disadvantage
	}
	return Advantage
}

// Sides is how many sides each die had, or 0 if that can't be told.
func (r Result) Sides() int {
	e, err := parse(r.Expr)
	if err != nil {
		return 0
	}
	return e.sides
}

// D20 rolls a check with a modifier.
func (r Roller) D20(modifier int, mode Mode) Result {
	e := expression{count: 1, sides: 20, modifier: modifier}
	if mode == Advantage || mode == Disadvantage {
		e.count, e.keep, e.lowest = 2, 1, mode == Disadvantage
	}
	return r.roll(e)
}

// Roll rolls an expression such as "2d6+3", "4d6kh3" or "d8".
func (r Roller) Roll(text string) (Result, error) {
	e, err := parse(text)
	if err != nil {
		return Result{}, err
	}
	return r.roll(e), nil
}

// Natural is what a single d20 showed, and whether that is what was thrown.
func (r Result) Natural() (int, bool) {
	if r.Sides() != 20 || len(r.Kept) != 1 {
		return 0, false
	}
	return r.Kept[0], true
}

// Plus is the same throw with something more added to it.
func (r Result) Plus(n int) Result {
	r.Modifier += n
	r.Total += n
	if e, err := parse(r.Expr); err == nil {
		e.modifier = r.Modifier
		r.Expr = e.String()
	}
	return r
}

// Hinder puts a d20 that has been thrown at a disadvantage: a second one is thrown
// and the lower counts, or if there were two because of an advantage, only the
// first does.
func (r Roller) Hinder(was Result) Result {
	e := expression{count: 1, sides: 20, modifier: was.Modifier}
	thrown := was.Dice[:1]
	if was.Mode() == Normal {
		e.count, e.keep, e.lowest = 2, 1, true
		thrown = []int{was.Dice[0], r(20)}
	}
	return e.of(thrown)
}

// Check says what is wrong with a roll, if anything is.
func Check(text string) error {
	_, err := parse(text)
	return err
}

// Twice is the same roll with twice the dice, but nothing more added to them. A
// plain number stays as it is.
func Twice(text string) string {
	e, err := parse(text)
	if err != nil {
		return text
	}
	e.count, e.keep = min(2*e.count, maxDice), 2*e.keep
	return e.String()
}

// Most is as much as a roll can come to.
func Most(text string) int {
	e, err := parse(text)
	if err != nil {
		return 0
	}
	n := e.count
	if e.keep > 0 {
		n = e.keep
	}
	return n*e.sides + e.modifier
}

type expression struct {
	count, sides int
	keep         int  // how many dice count, or 0 for all of them
	lowest       bool // keep the lowest rather than the highest
	modifier     int
}

func (e expression) String() string {
	s := fmt.Sprintf("%dd%d", e.count, e.sides)
	if e.keep > 0 && e.lowest {
		s += fmt.Sprintf("kl%d", e.keep)
	}
	if e.keep > 0 && !e.lowest {
		s += fmt.Sprintf("kh%d", e.keep)
	}
	if e.modifier != 0 {
		s += fmt.Sprintf("%+d", e.modifier)
	}
	return s
}

var pattern = regexp.MustCompile(`^(\d{0,4})d(\d{1,4})(?:(k[hl]?)(\d{1,4}))?([+-]\d{1,4})?$`)

func parse(text string) (expression, error) {
	m := pattern.FindStringSubmatch(strings.ToLower(strings.ReplaceAll(text, " ", "")))
	if m == nil {
		return expression{}, fmt.Errorf("%q isn't a dice roll. Write it like 2d6+3 or 4d6kh3", text)
	}
	e := expression{count: number(m[1], 1), sides: number(m[2], 0), modifier: number(m[5], 0)}
	if e.count < 1 || e.count > maxDice || e.sides < 2 || e.sides > maxSides {
		return expression{}, fmt.Errorf("%q is out of range: at most %d dice of 2 to %d sides", text, maxDice, maxSides)
	}
	if m[3] == "" {
		return e, nil
	}
	e.keep, e.lowest = number(m[4], 0), m[3] == "kl"
	if e.keep < 1 || e.keep > e.count {
		return expression{}, fmt.Errorf("%q keeps %d of %d dice", text, e.keep, e.count)
	}
	return e, nil
}

func number(s string, otherwise int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return otherwise
	}
	return n
}

func (r Roller) roll(e expression) Result {
	rolled := make([]int, e.count)
	for i := range rolled {
		rolled[i] = r(e.sides)
	}
	return e.of(rolled)
}

// of is what the roll comes to with these dice.
func (e expression) of(rolled []int) Result {
	kept := e.kept(rolled)
	total := e.modifier
	for _, d := range kept {
		total += d
	}
	return Result{Expr: e.String(), Dice: rolled, Kept: kept, Modifier: e.modifier, Total: total}
}

func (e expression) kept(rolled []int) []int {
	if e.keep == 0 {
		return rolled
	}
	sorted := slices.Sorted(slices.Values(rolled))
	if e.lowest {
		return sorted[:e.keep]
	}
	return sorted[len(sorted)-e.keep:]
}
