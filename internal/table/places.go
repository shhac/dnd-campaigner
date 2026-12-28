package table

import (
	"fmt"
	"maps"
	"regexp"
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
	Ways  []string `json:"ways"`
	Near  []string `json:"earshot"`
	Sort  string   `json:"sort"`
	Over  string   `json:"over"`
	Air   string   `json:"air"`
}

func (t *Table) describeTool() seat.Tool {
	var sort []seat.Field
	if t.DrawPlace != nil {
		sort = []seat.Field{seat.Maybe(seat.Brief("sort", maxSort, "What sort of place it is, in a few words, such as: a cramped cobbler's shop. Needed the first time for a place that no picture shows, because it's drawn from this and what. Name nobody, and nothing that happened there."))}
	}
	return seat.NewTool("describe", "Set down what a place is like, once somebody is there. Everyone in it is told on each of their turns, and so is anyone who comes later, so they all picture the same thing. When one thing about it changes, use alter. It isn't narration: the party still hears how it strikes them from narrate.",
		seat.Object(append([]seat.Field{
			seat.Text("place", "The place, by the name it has in play."),
			seat.Brief("what", maxSight, "What anybody there can plainly see, in two or three sentences: whether it's indoors, how big, the ways in and out, and what's in it that could be used or matters. Nothing hidden, and none of the people, who come and go. It takes the place of what you said before."),
			seat.Maybe(seat.OneOf("over", "What's over their heads. Under the sky, whatever falls from it falls on them.", game.OpenSky, game.Roof)),
			seat.Maybe(seat.OneOf("air", "What fills the air there besides the weather, if anything does. Dripping and spray leave people damp.", game.Airs...)),
			seat.Maybe(seat.List("ways", "Every place that anybody here could simply walk to in a minute or two, by name, such as: the yard; the loft. People get about by these on their own, so think of everywhere they'd go. Leave out what's barred, locked, guarded or hidden, and say it again without a way that gets closed.")),
			seat.Maybe(seat.List("earshot", "Every other place where a shout from here would be heard, such as through a gate or a thin wall.")),
			seat.Maybe(seat.List("known_to", "Leave out for what anybody can see. For something only some people know about the place, such as a loose board, name them, and put only that in what.")),
		}, sort...)...),
		gmTool(t, t.describe))
}

func (t *Table) describe(now *turn, a describeArgs) (string, error) {
	if err := needs(a.What); err != nil {
		return "", err
	}
	if tooLong(a.What, maxSight) {
		return "", seat.Refuse("Keep it to two or three sentences, because they're told it every turn.")
	}
	s, place := t.state(), t.samePlace(a.Place)
	company := s.Company(place)
	if len(company) == 0 && !t.nextDoor(s, place) {
		return "", seat.Refuse("Nobody is there. People are at: %s. If they're about to walk there, use alter first, with opens, so that it's somewhere they could.", strings.Join(occupied(s), "; "))
	}
	e := game.Event{Kind: game.Described, Actor: game.GM, Place: place, Text: strings.TrimSpace(a.What)}
	if len(a.Known) == 0 {
		if who := t.namesIn(a.What); who != "" && now.once("peopling "+place) {
			return "", inPlace(who)
		}
		e.Sort = strings.TrimSpace(a.Sort)
		if err := t.sorted(s, place, e.Sort); err != nil {
			return "", err
		}
		e.Over, e.Air = a.Over, a.Air
		if s.Falling() && e.Over == "" && s.Sights[place].Over == "" {
			return "", seat.Refuse("%s Say in over whether they're under the sky there or a roof.", doing[s.Sky])
		}
		e.Ways, e.Earshot = t.nearby(place, a.Ways), t.nearby(place, a.Near)
		e.SeenBy = withGM(perceiving(s, company, "", game.Blinded))
		return t.record(e, "Everyone there knows what it's like, and so will anyone who comes."+takesTheirPlace(s.Sights[place]))
	}
	ids, err := t.people(a.Known)
	if err != nil {
		return "", err
	}
	e.Who, e.SeenBy = ids, withGM(ids)
	return t.record(e, "Only "+strings.Join(t.names(ids), ", ")+" will know.")
}

// nextDoor is whether anybody could walk into a place from where they are, or means to go
// there, so that it can be described before they do.
func (t *Table) nextDoor(s game.State, place string) bool {
	return slices.ContainsFunc(slices.Collect(maps.Keys(s.Sights)), func(from string) bool {
		return slices.Contains(s.Sights[from].Ways, place) && len(s.Company(from)) > 0
	}) || slices.ContainsFunc(slices.Collect(maps.Values(s.Wishes)), func(w game.Event) bool { return w.Place != "" && t.samePlace(w.Place) == place })
}

// nearby is the names already in use for some places, without the one they're
// near.
func (t *Table) nearby(place string, names []string) []string {
	var all []string
	for _, name := range names {
		if name = t.samePlace(name); name != "" && name != place && !slices.Contains(all, name) {
			all = append(all, name)
		}
	}
	return all
}

// blank says which places these people are in that nobody has described.
func (t *Table) blank(ids []string) string {
	s := t.state()
	var blank []string
	for _, id := range ids {
		place, ok := s.Where(id)
		if quoted := fmt.Sprintf("%q", place); ok && s.Sights[place].Open == "" && !slices.Contains(blank, quoted) {
			blank = append(blank, quoted)
		}
	}
	if len(blank) == 0 {
		return ""
	}
	return fmt.Sprintf("Nobody has been told what it's like at %s, so each of them would picture it differently. Use describe.", strings.Join(blank, " or "))
}

var placedBy = regexp.MustCompile(`(?i)^(?:in|on|at|by|inside|outside|under|beneath|below|above|behind|beside|near|aboard|between|among) `)

// standingAt is a place's name after "you're", since some say where they are.
func standingAt(place string) string {
	if placedBy.MatchString(place) {
		return place
	}
	return "at " + place
}

// surroundings is where somebody is, as their turn starts.
func (t *Table) surroundings(id string) string {
	s := t.state()
	place, ok := s.Where(id)
	if !ok {
		return ""
	}
	told := "You're " + standingAt(place) + "."
	if place == game.OpeningPlace {
		told = "You're still where the story opened."
	}
	if like := t.likeness(id, s); like != "" {
		told += t.asBefore(id, place, like, t.differences(id, s))
	}
	if t.changedSince(id, place) {
		told += " Whatever you've seen happen here since that was said counts for more."
	}
	return told + t.among(id, s) + t.weathered(id, s) + "\n\n"
}

// asBefore is what a place is like and what's different about it, without what they were
// last told of either.
func (t *Table) asBefore(id, place, like, since string) string {
	known, same := t.heard.again(id, "place", place+like), t.heard.again(id, "changes", place+like+since)
	switch {
	case known && same:
		return " It's as you were last told."
	case known && since != "":
		return " It's as you were first told." + since
	}
	return like + since
}

// differences is what has changed about a place since it was described, to somebody in
// it.
func (t *Table) differences(id string, s game.State) string {
	place, _ := s.Where(id)
	if s.Has(id, game.Blinded) {
		return ""
	}
	return s.Sights[place].Changes()
}

// likeness is what somebody has been told a place they're in is like.
func (t *Table) likeness(id string, s game.State) string {
	place, _ := s.Where(id)
	sight, like := s.Sights[place], ""
	if sight.Open != "" && !s.Has(id, game.Blinded) {
		like = " " + sight.Open
	}
	if known := sight.Known[id]; known != "" {
		like += " Only you know this about it, unless you've told somebody: " + known
	}
	return like
}

// changedSince is whether somebody has seen anything done where they are since it
// was last described, so that what they were told of it may not hold any more.
func (t *Table) changedSince(id, place string) bool {
	for _, e := range slices.Backward(t.Log.Events()) {
		if alters(e, place) || e.Puts(id) {
			return false
		}
		if e.Witnessed(id) && slices.Contains([]game.Kind{game.Narration, game.Action, game.Attempt, game.Roll}, e.Kind) {
			return t.state().Sights[place].Open != ""
		}
	}
	return false
}

// sight reminds the GM what a place is like, and who knows more about it.
func (t *Table) sight(s game.State, place string) string {
	sight := s.Sights[place]
	if sight.Open == "" {
		return " Nobody has been told what it's like. Use describe."
	}
	told := " What's there: " + sight.Open + sight.Changes() + wornThin(sight) + overhead(s, place)
	if len(sight.Ways) > 0 {
		told += " People can walk to: " + strings.Join(sight.Ways, "; ") + "."
	} else {
		told += " Nobody can walk anywhere from there by themselves. If somewhere's close by, describe it again as it is, with ways."
	}
	if len(sight.Earshot) > 0 {
		told += " A shout is heard at: " + strings.Join(sight.Earshot, "; ") + "."
	}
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
	if e.Kind == game.Altered {
		return fmt.Sprintf("[What's different now at %q, as %s knows] %s", e.Place, who, e.Text)
	}
	return fmt.Sprintf("[What %s knows of %q] %s", who, e.Place, e.Text)
}
