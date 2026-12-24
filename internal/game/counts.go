package game

import "maps"

// Count is something of somebody's that is counted, after a change to it.
type Count struct {
	Name   string `json:"name"`
	Change int    `json:"change"`
	Now    int    `json:"now"`
	Of     int    `json:"of,omitempty"` // how many they could have. Nothing for what builds up, such as heat
}

// Rises is whether it builds up, and isn't used up.
func (c Count) Rises() bool { return c.Of == 0 }

// Untouched is whether it is as it would be after a good rest.
func (c Count) Untouched() bool { return c.Now == c.Of }

// tally takes in what somebody used up or got back. A body's troubles are wiped
// when somebody is brought back from the dead, but what they had spent is still
// spent.
func (s *State) tally(e Event) {
	counts := maps.Clone(s.Counts[e.Actor])
	if counts == nil {
		counts = map[string]Count{}
	}
	for _, c := range e.Counts {
		counts[c.Name] = c
	}
	s.Counts[e.Actor] = counts
}
