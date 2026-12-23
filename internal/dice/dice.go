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

// D20 rolls a check with a modifier.
func (r Roller) D20(modifier int, mode Mode) Result {
	count, keep := 1, ""
	switch mode {
	case Advantage:
		count, keep = 2, "kh1"
	case Disadvantage:
		count, keep = 2, "kl1"
	}
	return r.roll(expression{count: count, sides: 20, keep: keep, modifier: modifier})
}

// Roll rolls an expression such as "2d6+3", "4d6kh3" or "d8".
func (r Roller) Roll(text string) (Result, error) {
	e, err := parse(text)
	if err != nil {
		return Result{}, err
	}
	return r.roll(e), nil
}

type expression struct {
	count, sides int
	keep         string
	modifier     int
}

func (e expression) String() string {
	s := fmt.Sprintf("%dd%d%s", e.count, e.sides, e.keep)
	if e.modifier == 0 {
		return s
	}
	return fmt.Sprintf("%s%+d", s, e.modifier)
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
	keep := number(m[4], 0)
	if keep < 1 || keep > e.count {
		return expression{}, fmt.Errorf("%q keeps %d of %d dice", text, keep, e.count)
	}
	direction := "kh"
	if m[3] == "kl" {
		direction = "kl"
	}
	e.keep = direction + strconv.Itoa(keep)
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
	kept := keep(rolled, e.keep)
	total := e.modifier
	for _, d := range kept {
		total += d
	}
	return Result{Expr: e.String(), Dice: rolled, Kept: kept, Modifier: e.modifier, Total: total}
}

func keep(rolled []int, rule string) []int {
	if rule == "" {
		return rolled
	}
	sorted := slices.Sorted(slices.Values(rolled))
	n := number(rule[2:], len(sorted))
	if strings.HasPrefix(rule, "kl") {
		return sorted[:n]
	}
	return sorted[len(sorted)-n:]
}
