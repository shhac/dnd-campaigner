// Package game is the record of play: an append-only log of what happened and
// who witnessed it. Everything else about a game in progress is worked out from
// that log.
package game

import (
	"slices"
	"time"

	"github.com/shhac/dnd-campaigner/internal/dice"
)

// GM is the Game Master's name in an event's audience. Characters use their
// folder names, which are never this.
const GM = "gm"

// Kind is what sort of thing happened.
type Kind string

const (
	Narration Kind = "narration" // the GM describes something
	Speech    Kind = "speech"
	Action    Kind = "action"
	Attempt   Kind = "attempt" // an action whose outcome the GM must settle
	Roll      Kind = "roll"
	Ruling    Kind = "ruling"  // why a roll was made, its DC and how it went
	Prompt    Kind = "prompt"  // the GM asking one character what they do
	Inner     Kind = "inner"   // a private roll on a character's own conflict
	Journal   Kind = "journal" // a character's private record
	Note      Kind = "note"    // the GM's private record
	Move      Kind = "move"
	Arrival   Kind = "arrival"
	Beat      Kind = "beat"    // the GM closed a scene
	Session   Kind = "session" // a session opened or closed
)

// Event is one thing that happened. SeenBy lists everyone who knows of it, the
// GM included, and is fixed when the event is recorded. There is no implicit
// audience: someone who isn't listed never learns of it.
type Event struct {
	Seq    int       `json:"seq"`
	At     time.Time `json:"at"`
	Kind   Kind      `json:"kind"`
	Actor  string    `json:"actor,omitempty"` // a character, or GM
	Voice  string    `json:"voice,omitempty"` // the NPC speaking, for the GM's speech
	Text   string    `json:"text"`
	To     []string  `json:"to,omitempty"` // for a whisper: who it was meant for
	SeenBy []string  `json:"seen_by"`

	Roll   *dice.Result `json:"roll,omitempty"`
	Who    []string     `json:"who,omitempty"`    // for a move, an arrival or a session
	Place  string       `json:"place,omitempty"`  // for a move or an arrival
	Settle int          `json:"settle,omitempty"` // for a ruling: the attempt it answers
	Closed bool         `json:"closed,omitempty"` // for a session: this ended it
}

// Witnessed reports whether someone knows of the event.
func (e Event) Witnessed(by string) bool { return slices.Contains(e.SeenBy, by) }

// Witnessed is every event one person knows of, in order.
func Witnessed(events []Event, by string) []Event {
	var known []Event
	for _, e := range events {
		if e.Witnessed(by) {
			known = append(known, e)
		}
	}
	return known
}
