package game

import "testing"

// Somebody who has left the game waits for nothing, or the GM could never be done
// with them.
func TestWhoeverLeavesTheGameWaitsForNothing(t *testing.T) {
	guard := CastID("guard")
	waiting := []Event{
		{Kind: Arrival, Who: []string{"ana"}, Place: "the gate"}, {Kind: Enter, Who: []string{guard}, Place: "the gate"},
		{Seq: 3, Kind: Attempt, Actor: "ana"}, {Seq: 4, Kind: Wish, Actor: "ana", Wants: ToGo, Place: "the sea"}, {Seq: 5, Kind: Wish, Actor: guard, Wants: ToGo, Place: "the sea"},
	}
	for _, c := range []struct {
		what             Event
		pending, wishing int
	}{
		{Event{Kind: Ruling, Of: 4}, 1, 1},
		{Event{Kind: Dying, Actor: "ana", Saves: &Saves{Failed: 3}}, 0, 1},
		{Event{Kind: Exit, Who: []string{guard}}, 1, 1},
		{Event{Kind: Session, Closed: true}, 0, 0},
		{Event{Kind: Beat}, 1, 2}, // whatever nobody has answered is still to be
	} {
		s := Replay(append(waiting[:len(waiting):len(waiting)], c.what))
		if len(s.Pending) != c.pending || len(s.Wished()) != c.wishing {
			t.Errorf("after a %s, %d attempts and %d wishes are left", c.what.Kind, len(s.Pending), len(s.Wished()))
		}
	}
}
