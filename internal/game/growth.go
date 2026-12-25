package game

import (
	"maps"
	"slices"
)

// Growth is what going up a level changes, all of it together. The sheet itself
// is worked out from it.
type Growth struct {
	Level     int            `json:"level"`
	HitPoints int            `json:"hit_points"`          // how many more
	Abilities map[string]int `json:"abilities,omitempty"` // how much each score goes up, by STR and so on
	Skills    []string       `json:"skills,omitempty"`    // what they become proficient in, or expert if they were already
	Gains     []Gain         `json:"gains,omitempty"`
	Limits    []Limit        `json:"limits,omitempty"`
}

// Gain is something they can do now. Replaces is the one it takes over from.
type Gain struct {
	Name     string `json:"name"`
	Text     string `json:"text"`
	Replaces string `json:"replaces,omitempty"`
}

// Limit is how many they now have of something that runs out, and the rest that
// gives it back. None at all means they no longer have it.
type Limit struct {
	Name string `json:"name"`
	Of   int    `json:"of"`
	Back string `json:"back"`
}

// Way is one of the things somebody could become as they go up a level.
type Way struct {
	Name   string `json:"name"`
	Growth Growth `json:"growth"` // everything, whatever comes with the level included
}

// Milestone is something that the party has come through, and what it has made
// of each of them so far.
type Milestone struct {
	Text string
	// Ways are what each could become. Whoever has gone up a level is here with none.
	Ways map[string][]Way
}

// SinceMilestone is how many sessions have ended since the party last went up a
// level, or since the game began.
func (s State) SinceMilestone() int { return s.Closed - s.lastMilestone }

func (s *State) milestone(e Event) {
	s.lastMilestone = s.Closed + 1 // the session it came in hasn't ended yet
	s.Milestone = &Milestone{Text: e.Text}
}

// offer notes what somebody could become, or that they have.
func (s *State) offer(e Event) {
	if s.Milestone == nil {
		return
	}
	ways := maps.Clone(s.Milestone.Ways)
	if ways == nil {
		ways = map[string][]Way{}
	}
	ways[e.Actor] = e.Choices
	s.Milestone = &Milestone{Text: s.Milestone.Text, Ways: ways}
}

func (s *State) grow(e Event) {
	id, g := e.Actor, *e.Growth
	s.Grown[id] = append(slices.Clone(s.Grown[id]), g)
	s.offer(Event{Actor: id})
	body := s.Bodies[id]
	if body.Points != nil {
		body.Points = &Points{Left: body.Points.Left + g.HitPoints, Of: body.Points.Of + g.HitPoints, Extra: body.Points.Extra}
		s.Bodies[id] = body
	}
	counts := maps.Clone(s.Counts[id])
	for _, l := range append(slices.Clone(g.Limits), Limit{Name: "Hit Dice", Of: g.Level}) {
		now, changed := counts[l.Name]
		switch {
		case !changed:
		case l.Of == 0:
			delete(counts, l.Name)
		default:
			now.Now, now.Of = max(0, now.Now+l.Of-now.Of), l.Of
			counts[l.Name] = now
		}
	}
	if counts != nil {
		s.Counts[id] = counts
	}
}
