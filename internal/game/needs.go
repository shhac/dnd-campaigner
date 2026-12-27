package game

import "slices"

// What somebody can have. Settled is where the count begins, for whoever nobody
// was counting for: neither full nor hungry.
const (
	Bite    = "a bite"
	Meal    = "a meal"
	Drink   = "a drink"
	Strong  = "strong drink"
	Settled = "settled"
)

// Fare is what there is to have.
var Fare = []string{Bite, Meal, Drink, Strong}

// Bodily conditions are ones that the table keeps by itself, by what somebody has
// had and how long ago.
const (
	Hungry   = "hungry"
	Famished = "famished"
	Thirsty  = "thirsty"
	Parched  = "parched"
	Tipsy    = "tipsy"
	Drunk    = "drunk"
	Legless  = "legless"
	Overfull = "overfull"
)

// Bodily is whether the table keeps a condition by itself.
func Bodily(name string) bool {
	return slices.Contains([]string{Hungry, Famished, Thirsty, Parched, Tipsy, Drunk, Legless, Overfull}, name)
}

const (
	stays     = 2 * Hour  // how long a meal, or part of one, leaves somebody full
	quenched  = Hour      // and a drink not wanting another
	hungry    = 8 * Hour  // when they start to want a meal
	famished  = 24 * Hour // and when it tells on them
	thirsty   = 12 * Hour
	parched   = 24 * Hour
	overnight = 6 * Hour // how much of a night isn't felt
	overfull  = 2        // how many bites it takes, for somebody who is full already
)

// Need is when somebody last had enough, by the clock, and how much drink is in
// them, in the minutes it takes to wear off.
type Need struct {
	Ate, Drank int
	Drink, At  int
	Over       int // how many bites they've had since they were full, or -1 after the first of all
}

func (n Need) in(clock int) int { return max(0, n.Drink-(clock-n.At)) }

// Full is whether they've no room for more to eat, and Quenched to drink.
func (n Need) Full(clock int) bool     { return clock-n.Ate < stays && n.Over >= 0 }
func (n Need) Quenched(clock int) bool { return clock-n.Drank < quenched }

// Drinks is how many strong drinks they still feel.
func (n Need) Drinks(clock int) int { return (n.in(clock) + Hour - 1) / Hour }

// Ails is what all that makes them. Head is how many strong drinks it takes for
// them to feel it.
func (n Need) Ails(clock, head int) []string {
	var all []string
	for _, of := range [][]struct {
		name string
		so   bool
	}{
		{{Famished, clock-n.Ate >= famished}, {Hungry, clock-n.Ate >= hungry}},
		{{Overfull, n.Over >= overfull && n.Full(clock)}},
		{{Parched, clock-n.Drank >= parched}, {Thirsty, clock-n.Drank >= thirsty}},
		{{Legless, n.Drinks(clock) >= 3*head}, {Drunk, n.Drinks(clock) >= 2*head}, {Tipsy, n.Drinks(clock) >= head}},
	} {
		for _, stage := range of {
			if stage.so {
				all = append(all, stage.name)
				break
			}
		}
	}
	return all
}

// had takes in what somebody ate or drank.
func (s *State) had(id, what string) {
	n, counted := s.Needs[id]
	now := s.Clock
	if !counted || what == Settled {
		n = Need{Ate: now - stays, Drank: now - quenched, Drink: n.in(now), At: now}
	}
	if now-n.Ate >= stays {
		n.Over = map[string]int{Bite: -1}[what] // one bite takes the edge off, and fills nobody
	} else if what == Bite || what == Meal {
		n.Over += map[string]int{Bite: 1, Meal: overfull}[what]
	}
	switch what {
	case Bite:
		n.Ate = min(now, max(n.Ate, now-hungry)+3*Hour)
	case Meal:
		n.Ate = now
	case Drink:
		n.Drank = min(now, max(n.Drank, now-thirsty)+3*Hour)
	case Strong:
		n.Drank = min(now, max(n.Drank, now-thirsty)+Hour)
		n.Drink, n.At = n.in(now)+Hour, now
	}
	s.Needs[id] = n
}

// slept is a night in which nobody notices how long it is since supper.
func (s *State) slept(ids []string) {
	for _, id := range ids {
		if n, ok := s.Needs[id]; ok {
			n.Ate, n.Drank = min(s.Clock, n.Ate+overnight), min(s.Clock, n.Drank+overnight)
			s.Needs[id] = n
		}
	}
}
