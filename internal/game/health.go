package game

import (
	"cmp"
	"slices"
	"strings"
)

// Points is a change to somebody's hit points, and what it left them with.
type Points struct {
	Change int `json:"change"`
	Left   int `json:"left"`
	Of     int `json:"of"`
}

// Saves is how somebody dying has fared: three passes and they're out of danger,
// three failures and they're dead.
type Saves struct {
	Passed int `json:"passed"`
	Failed int `json:"failed"`
}

const enough = 3

func (s Saves) Stable() bool { return s.Passed >= enough }
func (s Saves) Dead() bool   { return s.Failed >= enough }

// Condition is something that has hold of somebody, for good or ill. It can be
// anything the GM likes. These few are ones the table acts on by itself.
type Condition struct {
	Name  string `json:"name"`
	Notes string `json:"notes,omitempty"` // what it means for them
	Turns int    `json:"turns,omitempty"` // how many more of their turns it lasts, if it's counted
	Until string `json:"until,omitempty"` // or what ends it, which the GM decides
	// Kept is whether the table gave them it, and takes it away.
	Kept bool `json:"kept,omitempty"`
}

const (
	Asleep      = "asleep"
	Blinded     = "blinded"
	Deafened    = "deafened"
	Exhausted   = "exhausted"
	Frightened  = "frightened"
	Paralysed   = "paralysed"
	Petrified   = "petrified"
	Poisoned    = "poisoned"
	Restrained  = "restrained"
	Stunned     = "stunned"
	Unconscious = "unconscious"
)

var acted = map[string]bool{
	Asleep: true, Blinded: true, Deafened: true, Exhausted: true, Frightened: true, Paralysed: true,
	Petrified: true, Poisoned: true, Restrained: true, Stunned: true, Unconscious: true,
}

// other spellings of those, so that the table still acts on them.
var other = map[string]string{
	"paralyzed": Paralysed, "exhaustion": Exhausted, "blind": Blinded, "deaf": Deafened, "scared": Frightened, "afraid": Frightened,
	"sleeping": Asleep, "sleep": Asleep, "knocked out": Unconscious, "turned to stone": Petrified, "poison": Poisoned,
}

// ConditionName is how a condition is known, however it was written.
func ConditionName(written string) string {
	written = strings.Join(strings.Fields(written), " ")
	name := strings.ToLower(written)
	if acted[name] || Bodily(name) {
		return name
	}
	return cmp.Or(other[name], written)
}

// Is is whether two names are for the same condition.
func (c Condition) Is(name string) bool { return strings.EqualFold(c.Name, name) }

// Held is a condition somebody has, and who knows of it. That may not include
// them.
type Held struct {
	Condition
	KnownTo []string
}

// Body is what play has done to somebody. Things they own don't belong here,
// because it's all wiped when they're brought back from the dead.
type Body struct {
	Points     *Points // nothing until they're first hurt
	Saves      Saves   // how they're faring, if they're down
	Conditions []Held
}

// hurt takes in what a change of hit points did.
func (s *State) hurt(e Event) {
	b := s.Bodies[e.Actor]
	b.Points = e.Points
	if e.Points.Left > 0 {
		b.Saves = Saves{}
	}
	s.Bodies[e.Actor] = b
}

// fare takes in how somebody dying is doing. The dead leave the game, though they
// can be brought back into it.
func (s *State) fare(id string, saves Saves) {
	b := s.Bodies[id]
	b.Saves = saves
	s.Bodies[id] = b
	if saves.Dead() {
		delete(s.Places, id)
		s.Dead = append(s.Dead, id)
	}
}

func (s *State) condition(e Event) {
	b := s.Bodies[e.Actor]
	b.Conditions = slices.DeleteFunc(slices.Clone(b.Conditions), func(h Held) bool { return h.Is(e.Condition.Name) })
	if !e.Closed {
		b.Conditions = append(b.Conditions, Held{Condition: *e.Condition, KnownTo: e.SeenBy})
	}
	s.Bodies[e.Actor] = b
}

// tick is one more of somebody's turns gone.
func (s *State) tick(id string) {
	b := s.Bodies[id]
	b.Conditions = slices.Clone(b.Conditions)
	for i := range b.Conditions {
		b.Conditions[i].Turns = max(0, b.Conditions[i].Turns-1)
	}
	s.Bodies[id] = b
}

// revive is somebody who died being in the game again.
func (s *State) revive(id string) {
	if !slices.Contains(s.Dead, id) {
		return
	}
	s.Dead = slices.DeleteFunc(s.Dead, func(dead string) bool { return dead == id })
	points := Points{Left: 1}
	if had := s.Bodies[id].Points; had != nil {
		points.Of = had.Of
	}
	s.Bodies[id] = Body{Points: &points}
}

// Down is whether somebody has no hit points left.
func (s State) Down(id string) bool {
	p := s.Bodies[id].Points
	return p != nil && p.Left <= 0
}

// Senseless is whether somebody perceives nothing of what's around them.
func (s State) Senseless(id string) bool { return s.Down(id) || s.Has(id, Unconscious, Asleep) }

// Helpless is whether somebody can't do anything at all.
func (s State) Helpless(id string) bool {
	return s.Senseless(id) || s.Has(id, Paralysed, Petrified, Stunned)
}

// Has is whether somebody has any of these conditions.
func (s State) Has(id string, names ...string) bool {
	return slices.ContainsFunc(s.Bodies[id].Conditions, func(h Held) bool { return slices.Contains(names, h.Name) })
}
