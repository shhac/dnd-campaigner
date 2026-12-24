package table

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file keeps what places are like, so that everyone in one pictures the
// same room, whoever came late included.

// maxSight is how long a description can be. It's said again on every turn.
const maxSight = 600

type describeArgs struct {
	Place string   `json:"place"`
	What  string   `json:"what"`
	Known []string `json:"known_to"`
}

func (t *Table) describeTool() seat.Tool {
	return seat.NewTool("describe", "Set down what a place is like, once somebody is there. Everyone in it is told on each of their turns, and so is anyone who comes later, so they all picture the same thing. Do it again when something about it changes. It isn't narration: the party still hears how it strikes them from narrate.",
		seat.Object(
			seat.Text("place", "The place, by the name it has in play."),
			seat.Text("what", "What anybody there can plainly see, in two or three sentences: whether it's indoors, how big, the ways in and out, and what's in it that could be used or matters. Nothing hidden. It takes the place of what you said before."),
			seat.Maybe(seat.List("known_to", "Leave out for what anybody can see. For something only some people know about the place, such as a loose board, name them, and put only that in what."))),
		gmTool(t, t.describe))
}

func (t *Table) describe(_ *turn, a describeArgs) (string, error) {
	if err := needs(a.What); err != nil {
		return "", err
	}
	if len([]rune(a.What)) > maxSight {
		return "", seat.Refuse("Keep it to two or three sentences, because they're told it every turn.")
	}
	s, place := t.state(), t.samePlace(a.Place)
	company := s.Company(place)
	if len(company) == 0 {
		return "", seat.Refuse("Nobody is there. People are at: %s", strings.Join(occupied(s), "; "))
	}
	e := game.Event{Kind: game.Described, Actor: game.GM, Place: place, Text: strings.TrimSpace(a.What)}
	if len(a.Known) == 0 {
		e.SeenBy = withGM(perceiving(s, company, "", game.Blinded))
		return t.record(e, "Everyone there knows what it's like.")
	}
	ids, err := t.people(a.Known)
	if err != nil {
		return "", err
	}
	e.Who, e.SeenBy = ids, withGM(ids)
	return t.record(e, "Only "+strings.Join(t.names(ids), ", ")+" will know.")
}

// described refuses to give people a turn somewhere that nobody has described.
func (t *Table) described(ids ...string) error {
	s := t.state()
	var blank []string
	for _, id := range ids {
		place, ok := s.Where(id)
		if quoted := fmt.Sprintf("%q", place); ok && s.Sights[place].Open == "" && !slices.Contains(blank, quoted) {
			blank = append(blank, quoted)
		}
	}
	if len(blank) == 0 {
		return nil
	}
	return seat.Refuse("Nobody has been told what it's like at %s, so each of them would picture it differently. Use describe first, then do this again.", strings.Join(blank, " or "))
}

// surroundings is where somebody is, as their turn starts.
func (t *Table) surroundings(id string) string {
	s := t.state()
	place, ok := s.Where(id)
	if !ok {
		return ""
	}
	told := "You're at " + place + "."
	if place == game.OpeningPlace {
		told = "You're still where the story opened."
	}
	sight := s.Sights[place]
	if sight.Open != "" && !s.Has(id, game.Blinded) {
		told += " " + sight.Open
	}
	if known := sight.Known[id]; known != "" {
		told += " Only you know this about it, unless you've told somebody: " + known
	}
	return told + "\n\n"
}

// sight reminds the GM what a place is like, and who knows more about it.
func (t *Table) sight(s game.State, place string) string {
	sight := s.Sights[place]
	if sight.Open == "" {
		return " Nobody has been told what it's like. Use describe."
	}
	told := " What's there: " + sight.Open
	for _, id := range slices.Sorted(maps.Keys(sight.Known)) {
		told += fmt.Sprintf(" Only %s knows: %s", t.name(id), sight.Known[id])
	}
	return told
}

// placed is a description as the GM's own record has it. Nobody else needs it
// there, because they're told on each turn.
func (t *Table) placed(to string, e game.Event) string {
	if to != game.GM {
		return ""
	}
	who := "anybody there"
	if len(e.Who) > 0 {
		who = "only " + strings.Join(t.names(e.Who), ", ")
	}
	return fmt.Sprintf("[What %s knows of %q] %s", who, e.Place, e.Text)
}
