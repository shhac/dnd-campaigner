package recap

import (
	"strings"
	"testing"
)

func TestOnlyPagesThatCanBeShownAreTaken(t *testing.T) {
	s := Story{Places: []string{"the yard"}, People: []string{"Hepzibah"}}
	page := func(text, place string, who ...string) Page { return Page{Text: text, Place: place, Who: who} }
	good := page(" It rained. ", "the yard", "Hepzibah", "a stranger")
	for name, c := range map[string]struct {
		pages   []Page
		refused bool
	}{
		"two":           {[]Page{good, good}, false},
		"one":           {[]Page{good}, true},
		"too many":      {[]Page{good, good, good, good, good, good}, true},
		"empty":         {[]Page{good, page(" ", "the yard")}, true},
		"long":          {[]Page{good, page(strings.Repeat("a", MaxText+1), "the yard")}, true},
		"unknown place": {[]Page{good, page("It rained.", "the moon")}, true},
	} {
		if err := s.takes(c.pages); (err != nil) != c.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
	taken := []Page{good, good}
	if err := s.takes(taken); err != nil || taken[0].Text != "It rained." || len(taken[0].Who) != 1 {
		t.Errorf("%v, %+v", err, taken[0])
	}
}

func TestOnlyWhatFollowedFromAChoiceIsTaken(t *testing.T) {
	s := Session{Moments: []Moment{{N: 4, Text: "You ran.", Choice: true}, {N: 6, Text: "It rained."}, {N: 9, Text: "You hid.", Choice: true}}}
	change := func(choice, later int, after string) Change {
		return Change{Choice: choice, Did: "You ran.", Later: later, After: after}
	}
	good := change(4, 6, "You got wet.")
	for name, c := range map[string]struct {
		all     []Change
		refused bool
	}{
		"none":                {nil, false},
		"one":                 {[]Change{good}, false},
		"not a choice":        {[]Change{change(6, 9, "You got wet.")}, true},
		"never happened":      {[]Change{change(5, 9, "You got wet.")}, true},
		"never seen":          {[]Change{change(4, 7, "You got wet.")}, true},
		"before the choice":   {[]Change{change(9, 6, "You got wet.")}, true},
		"the choice itself":   {[]Change{change(4, 4, "You got wet.")}, true},
		"what might have":     {[]Change{change(4, 6, "You could have stayed dry.")}, true},
		"what is still to be": {[]Change{change(4, 6, "Nobody has found out yet.")}, true},
		"empty":               {[]Change{change(4, 6, " ")}, true},
		"long":                {[]Change{change(4, 6, strings.Repeat("a", maxAfter+1))}, true},
		"the same twice":      {[]Change{good, change(4, 9, "You hid.")}, true},
		"too many":            {[]Change{good, good, good, good}, true},
	} {
		if err := s.takes(c.all); (err != nil) != c.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
	if told := s.String(); !strings.Contains(told, "[4, a choice] You ran.\n[6] It rained.") {
		t.Error(told)
	}
}
