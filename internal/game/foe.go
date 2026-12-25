package game

import (
	"maps"
	"strings"
)

// Foe is somebody or something the party might fight. The table counts its hit
// points, which only the GM is told. Everybody else sees how it looks.
type Foe struct {
	ID     string // for somebody with a player of their own
	Name   string // for anybody else, in words the party would use
	Points Points
	Armour int
}

// Key is what a foe is kept under. The rest of the game knows somebody with a
// player by their own name, and a dog only by what it's called.
func (f Foe) Key() string {
	if Outside(f.ID) {
		return f.ID
	}
	name := strings.ToLower(strings.Join(strings.Fields(f.Name), " "))
	for _, article := range []string{"the ", "a ", "an "} {
		name = strings.TrimPrefix(name, article)
	}
	return name
}

// How somebody looks who has lost some of their hit points.
const (
	Wounds = "hurt"
	Barely = "barely standing"
	Fallen = "down"
)

// Shows is how somebody with this many looks to whoever sees them, or nothing if
// they look well enough.
func (p Points) Shows() string {
	switch {
	case p.Left == 0:
		return Fallen
	case p.Left*3 <= p.Of:
		return Barely
	case p.Left < p.Of:
		return Wounds
	}
	return ""
}

// Looks puts how a foe looks now into words that follow its name.
func Looks(shows string) string {
	switch shows {
	case Fallen:
		return "goes down"
	case "":
		return "looks well again"
	}
	return "is " + shows
}

// forget lets go of foes the story is done with. Those with a player of their own
// can come back, and stay as they were.
func (s *State) forget(done func(Foe) bool) {
	maps.DeleteFunc(s.Foes, func(_ string, f Foe) bool { return !Outside(f.ID) && done(f) })
}

func (s *State) foe(e Event) {
	f := Foe{ID: e.Actor, Name: e.Text, Points: *e.Points, Armour: e.Need}
	s.Foes[f.Key()] = f
}
