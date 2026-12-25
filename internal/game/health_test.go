package game

import "testing"

func ordeal() []Event {
	return []Event{
		{Kind: Arrival, Who: []string{"ann"}, Place: "the inn"},
		{Kind: Afflict, Actor: "ann", Condition: &Condition{Name: "poisoned"}},
		{Kind: Hurt, Actor: "ann", Points: &Points{Change: -9, Left: 0, Of: 9}},
		{Kind: Dying, Actor: "ann", Saves: &Saves{Failed: 3}},
	}
}

func TestComingBackFromTheDeadIsAFreshStart(t *testing.T) {
	s := Replay(append(ordeal(), Event{Kind: Arrival, Who: []string{"ann"}, Place: "the inn"}))
	b := s.Bodies["ann"]
	if len(s.Dead) > 0 || b.Points == nil || *b.Points != (Points{Left: 1, Of: 9}) || b.Saves != (Saves{}) || len(b.Conditions) > 0 {
		t.Errorf("dead %v, %+v", s.Dead, b)
	}
}

func TestWoundsHealBetweenThePrologueAndTheGame(t *testing.T) {
	s := Replay(append([]Event{{Kind: Prologue, Who: []string{"ann"}}}, append(ordeal()[:3], Event{Kind: Prologue, Closed: true})...))
	if len(s.Bodies) > 0 {
		t.Errorf("%+v", s.Bodies)
	}
}

// Going up a level gives them more of what they have, not back what they've used.
func TestGrowingKeepsWhatWasSpent(t *testing.T) {
	s := Replay([]Event{
		{Seq: 1, Kind: Hurt, Actor: "x", Points: &Points{Left: 3, Of: 10}},
		{Seq: 2, Kind: Tally, Actor: "x", Counts: []Count{{Name: "Slots", Now: 1, Of: 2}, {Name: "Old", Now: 1, Of: 1}}},
		{Seq: 3, Kind: Grew, Actor: "x", Growth: &Growth{Level: 2, HitPoints: 6, Limits: []Limit{{Name: "Slots", Of: 3}, {Name: "Old"}}}},
	})
	if p := s.Bodies["x"].Points; p.Of != 16 || p.Left != 9 {
		t.Errorf("%+v", p)
	}
	if got := s.Counts["x"]; len(got) != 1 || got["Slots"].Now != 2 || got["Slots"].Of != 3 {
		t.Errorf("%+v", got)
	}
}
