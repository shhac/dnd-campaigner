package game

import "slices"

// How a promise can end.
const (
	PromiseKept   = "kept"
	PromiseBroken = "broken"
	LetOff        = "let off"
)

// Promise is something somebody said they'd do, in the words they said it in.
// Heard is everyone who knows of it, and How what came of it, if anything has.
type Promise struct {
	Seq   int // where it was recorded, which is what it goes by
	Said  int // where the words were
	From  string
	To    []string
	Words string
	Heard []string
	How   string
}

// Between is whether somebody made a promise or was made it.
func (p Promise) Between(id string) bool { return p.From == id || slices.Contains(p.To, id) }

func (s *State) promise(e Event) {
	if e.Outcome == "" {
		s.Promises = append(s.Promises, Promise{Seq: e.Seq, Said: e.Settle, From: e.Who[0], To: e.To, Words: e.Text, Heard: e.SeenBy})
		return
	}
	// Those who made a copy of the state before this still have it as it was.
	s.Promises = slices.Clone(s.Promises)
	for i := range s.Promises {
		if s.Promises[i].Seq == e.Settle {
			s.Promises[i].How = e.Outcome
		}
	}
}

// Question is something a character is still wondering about somebody.
type Question struct {
	About string `json:"about"`
	What  string `json:"what"`
}
