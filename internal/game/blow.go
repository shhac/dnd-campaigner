package game

import "slices"

// Effect is what somebody's reaction does to an attack that is about to land.
type Effect string

const (
	Raise  Effect = "raise"  // it has more to reach
	Worsen Effect = "worsen" // it's rolled again, and the worse one counts
	Lower  Effect = "lower"  // something comes off the roll
	Reduce Effect = "reduce" // it lands, but does less harm
	Cover  Effect = "cover"  // it goes for whoever did this instead
)

// Option is something somebody could do about an attack. Says is what it would do
// and Cost what it takes, in words for them.
type Option struct {
	Name string `json:"name"`
	Says string `json:"says"`
	Cost string `json:"cost,omitempty"`
}

// Strike is what an attack does if it lands, and To everyone who can tell.
type Strike struct {
	Damage string   `json:"damage"`
	Halved bool     `json:"halved,omitempty"`
	Unseen bool     `json:"unseen,omitempty"` // nobody can see who it comes from
	To     []string `json:"to"`
}

// Blow is an attack that will land unless somebody does something about it: the
// roll, whoever has been asked and hasn't answered, and the answers.
type Blow struct {
	Event
	Asked   *Event
	Answers []Event
}

// Made is whether a roll reached what it had to. An attack always lands with a 20
// on the die, and never with a 1.
func (e Event) Made() bool {
	if n, thrown := e.Roll.Natural(); e.Attack && thrown && (n == 1 || n == 20) {
		return n == 20
	}
	return e.Roll.Total >= e.Need
}

// Answered is whether somebody has had their chance.
func (b Blow) Answered(id string) bool {
	return slices.ContainsFunc(b.Answers, func(a Event) bool { return a.Actor == id })
}

// Comes is the attack with everybody's answers taken into account, and how much
// less harm it does.
func (b Blow) Comes() (after Event, less int) {
	after = b.Event
	roll := *b.Roll
	for _, a := range b.Answers {
		if a.Effect == Worsen {
			roll = *a.Roll
		}
	}
	for _, a := range b.Answers {
		switch a.Effect {
		case Raise:
			after.Need += a.Need
		case Lower:
			roll = roll.Plus(-a.Roll.Total)
		case Reduce:
			less += a.Roll.Total
		}
	}
	after.Roll = &roll
	return after, less
}

func (s *State) blow(e Event) {
	switch {
	case e.Kind == Struck:
		s.Blow = &Blow{Event: e}
	case s.Blow == nil:
	case e.Kind == Braced:
		b := *s.Blow
		b.Asked = &e
		s.Blow = &b
	case e.Kind == Reacted:
		b := *s.Blow
		b.Asked, b.Answers = nil, append(slices.Clone(b.Answers), e)
		if e.Effect == Cover {
			b.turnsTo(e)
		}
		s.Blow = &b
	case e.Of == s.Blow.Seq:
		s.Blow = nil
	}
}

// turnsTo has an attack go for whoever got in its way. What the one it was meant
// for did for themselves is no help to them.
func (b *Blow) turnsTo(e Event) {
	for i, a := range b.Answers {
		if a.Actor == b.Who[0] && (a.Effect == Raise || a.Effect == Reduce) {
			b.Answers[i].Effect = ""
		}
	}
	b.Who, b.Need = e.Who, e.Need
}
