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
