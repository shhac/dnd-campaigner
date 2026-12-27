package game

import (
	"slices"
	"testing"
)

func TestWhatPeopleHaveHadShows(t *testing.T) {
	const noon = DayLong + 12*Hour
	for name, c := range map[string]struct {
		had   []string
		after int
		want  []string
		full  bool
	}{
		"nothing yet":            {nil, 0, nil, false},
		"a meal":                 {[]string{Meal}, Hour, nil, true},
		"a meal, wearing off":    {[]string{Meal}, 2 * Hour, nil, false},
		"no lunch":               {nil, 6 * Hour, []string{Hungry}, false},
		"nothing all day":        {nil, 22 * Hour, []string{Famished, Thirsty}, false},
		"a bite":                 {[]string{Bite}, 0, nil, false},
		"another":                {[]string{Bite, Bite}, 0, nil, true},
		"a bite, then a meal":    {[]string{Bite, Meal}, 0, nil, true},
		"four bites":             {[]string{Bite, Bite, Bite, Bite}, 0, []string{Overfull}, true},
		"two meals":              {[]string{Meal, Meal}, 0, []string{Overfull}, true},
		"one drink":              {[]string{Strong}, 0, nil, false},
		"two":                    {[]string{Strong, Strong}, 0, []string{Tipsy}, false},
		"two, and an hour later": {[]string{Strong, Strong}, Hour, nil, false},
		"four":                   {[]string{Strong, Strong, Strong, Strong}, 0, []string{Drunk}, false},
		"four, later on":         {[]string{Strong, Strong, Strong, Strong}, Hour, []string{Tipsy}, false},
		"six":                    {[]string{Strong, Strong, Strong, Strong, Strong, Strong}, 0, []string{Legless}, false},
	} {
		s := Begin()
		s.Clock = noon
		s.Apply(Event{Kind: Ate, Who: []string{"a"}, Had: Settled})
		for _, what := range c.had {
			s.Apply(Event{Kind: Action, Actor: "a", Had: what})
		}
		s.Apply(Event{Kind: Time, Clock: noon + c.after})
		if got := s.Needs["a"].Ails(s.Clock, 2); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, not %v", name, got, c.want)
		}
		if s.Needs["a"].Full(s.Clock) != c.full {
			t.Errorf("%s: full is %v", name, !c.full)
		}
	}
}

func TestNobodyWakesStarving(t *testing.T) {
	s := Begin()
	s.Clock = DayLong + 20*Hour
	s.Apply(Event{Kind: Ate, Who: []string{"a"}, Had: Meal})
	s.Apply(Event{Kind: Ate, Who: []string{"a"}, Had: Strong})
	s.Apply(Event{Kind: Rest, Long: true, Who: []string{"a"}, Clock: 2*DayLong + 6*Hour})
	if got := s.Needs["a"].Ails(s.Clock, 1); len(got) > 0 {
		t.Errorf("they woke up %v", got)
	}
}
