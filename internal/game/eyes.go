package game

import "strings"

// Eyes are whose knowledge something is being shown to: the GM's, a character's,
// or nobody's in particular, for someone watching the whole table. SeenBy says who
// perceived an event. These say which parts of it are only for some of them.
type Eyes struct {
	As string
	// Private adds journals, private rolls and the Game Master's side for someone
	// watching the whole table. A character always has their own.
	Private bool
}

// Everyone is whether they look at the whole table, not through a character.
func (w Eyes) Everyone() bool { return w.As == "" }

// Secrets is whether private things that reach them are shown.
func (w Eyes) Secrets() bool { return w.Private || !w.Everyone() }

// Counts is whether they may know somebody's numbers.
func (w Eyes) Counts(id string) bool { return w.Everyone() || w.Means(id) }

// Means is whether they may know what somebody's condition means, since that can
// say what others can't tell.
func (w Eyes) Means(id string) bool {
	return w.As == GM || w.As == id || (w.Everyone() && w.Private)
}

// TriedWith is the skill behind something somebody tried. Being told that it was
// deception would give it away.
func (w Eyes) TriedWith(e Event) string {
	if strings.EqualFold(e.Skill, "deception") && !w.Everyone() && !w.Means(e.Actor) {
		return ""
	}
	return e.Skill
}
