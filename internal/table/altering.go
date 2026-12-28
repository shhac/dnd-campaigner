package table

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file keeps what a place is like up with what people do there. A GM describes a
// room once, and then the shutters are closed and the lamp goes out, and whoever goes
// next would be told that they're open and that it's lit.

const (
	// maxChange is how long one thing that has changed can be.
	maxChange = 120
	// manyChanges is when a place has changed so much that it's easier to follow if it's
	// described afresh.
	manyChanges = 5
)

type alterArgs struct {
	Place string   `json:"place"`
	Now   string   `json:"now"`
	Stale string   `json:"instead_of"`
	Opens []string `json:"opens"`
	Shuts []string `json:"shuts"`
	Known []string `json:"known_to"`
}

func (t *Table) alterTool() seat.Tool {
	return seat.NewTool("alter", "Set down one thing that's different about a place now, without describing all of it again: a door barred, a lamp out, something brought in or gone. It isn't for where people are or what they're doing, which changes by the minute. Everyone there is told on their turns, and so is anyone who comes later. The party do it for what they change themselves.",
		seat.Object(
			seat.Text("place", "The place, by the name it has in play."),
			seat.Brief("now", maxChange, "How it is now, in a few words, as somebody would find it who had never been there, such as: the shutters are closed."),
			seat.Maybe(seat.Text("instead_of", "If its description says otherwise: a few words from the sentence that isn't true any more, exactly as they are. That whole sentence goes, so say in now whatever of it still holds.")),
			seat.Maybe(seat.List("opens", "Every place that people can walk to from here now, and couldn't before.")),
			seat.Maybe(seat.List("shuts", "Every place that they can't walk to from here any more.")),
			seat.Maybe(seat.List("known_to", "Leave out if anybody there could see it. Otherwise only those who know."))),
		gmTool(t, t.alter))
}

func (t *Table) alter(now *turn, a alterArgs) (string, error) {
	if err := needs(a.Now); err != nil {
		return "", err
	}
	if tooLong(a.Now, maxChange) {
		return "", seat.Refuse("Say it in a few words. If a lot has changed, use describe.")
	}
	s, place := t.state(), t.samePlace(a.Place)
	if s.Sights[place].Open == "" {
		return "", seat.Refuse("Nobody has been told what it's like at %q, so use describe.", place)
	}
	if who := t.namesIn(a.Now); len(a.Known) == 0 && who != "" && now.once("peopling "+place) {
		return "", inPlace(who)
	}
	e := game.Event{Kind: game.Altered, Actor: game.GM, Place: place, Text: asItIs(a.Now), Ways: t.nearby(place, a.Opens), Shut: t.nearby(place, a.Shuts), SeenBy: withGM(perceiving(s, s.Company(place), "", game.Blinded))}
	if len(a.Known) == 0 {
		e.Stale = s.Sights[place].Says(a.Stale)
		return t.record(e, "Everyone there knows."+contradicts(s.Sights[place], e))
	}
	if len(e.Ways)+len(e.Shut) > 0 {
		return "", seat.Refuse("Ways are the same for everybody. Leave opens and shuts out, and say in now what these people know.")
	}
	ids, err := t.people(a.Known)
	if err != nil {
		return "", err
	}
	e.Who, e.SeenBy = ids, withGM(ids)
	return t.record(e, "Only "+strings.Join(t.names(ids), ", ")+" will know.")
}

// contradicts tells the GM that a description may still say how something was, since
// whoever comes in is told that first, and only then how it is.
func contradicts(sight game.Sight, e game.Event) string {
	said := sight.StillSays(e.Text)
	if e.Stale != "" || said == "" {
		return ""
	}
	return fmt.Sprintf(" It's still described like this: “%s” If that isn't so any more, use alter to say how it is, with some of those words in instead_of. If that's all there is to its description, use describe.", said)
}

func leavingField() seat.Field {
	return seat.Maybe(seat.Brief("leaves", maxChange, "Only if this leaves the place itself different for whoever comes in next, such as a door bolted, a lamp out, or something set down or gone: how it is now, in a few words that name nobody, such as: the shutters are closed. Leave it out for anything you carry or wear, and for how anybody feels."))
}

// leaving checks how somebody says they've left a place, before they do it. It's told to
// people who weren't there, so it can't say who did it.
func (t *Table) leaving(now string) error {
	if strings.TrimSpace(now) == "" {
		return nil
	}
	if tooLong(now, maxChange) {
		return seat.Refuse("Say in leaves how it is now in a few words.")
	}
	if t.namesIn(now) != "" {
		return seat.Refuse("Name nobody in leaves, because it's told to people who weren't there. Say only what they'd find.")
	}
	return nil
}

// inPlace is for a GM who has put people in what a place is like. They'd still be there,
// to whoever's told of it, when they've long gone.
func inPlace(who string) error {
	return seat.Refuse("That names %s. Leave people out of what a place is like: they come and go, everyone's told who's with them, and whoever comes later may not know the name. Say only what stays there, or do it again just as you did if that's what the name is there for, such as their shop.", who)
}

// namesIn is somebody in play whom this names, if it does.
func (t *Table) namesIn(text string) string {
	for _, c := range t.Campaign.Party {
		if c.Mentioned(text) {
			return c.Name
		}
	}
	cast := t.state().Cast
	for _, id := range slices.Sorted(maps.Keys(cast)) {
		if campaign.Named(text, cast[id].Name) {
			return cast[id].Name
		}
	}
	return ""
}

// asItIs is that as a sentence of its own, since it's told beside others.
func asItIs(now string) string { return capital(sentence(now)) + "." }

// remains records how somebody has left the place they're in. If they did it unseen, only
// they and the GM know, and what the others find is for the GM to say.
func (t *Table) remains(id, now string, hidden bool) error {
	place := t.whereabouts(id)
	if strings.TrimSpace(now) == "" || t.state().Sights[place].Open == "" {
		return nil
	}
	e := game.Event{Kind: game.Altered, Actor: id, Place: place, Text: asItIs(now), SeenBy: t.sees(id, false)}
	if hidden && t.watched(id) {
		e.Who, e.SeenBy = []string{id}, []string{game.GM, id}
	}
	still := contradicts(t.state().Sights[place], e)
	if _, err := t.write(e); err != nil {
		return err
	}
	if still != "" && len(e.Who) == 0 {
		t.lagging = append(t.lagging, lag{place, fmt.Sprintf("- %s left %q like this: “%s”%s", t.name(id), place, e.Text, still), len(t.Log.Events())})
	}
	return nil
}

// takesTheirPlace tells the GM which changes a new description has taken the place of,
// since one that was forgotten would be undone by it.
func takesTheirPlace(before game.Sight) string {
	if len(before.Since) == 0 {
		return ""
	}
	return " It takes the place of what had changed since you last did: " + strings.Join(before.Since, " ") + " If any of that still holds and isn't in it, use alter."
}

// wornThin asks the GM to describe a place afresh once a lot about it has changed.
func wornThin(sight game.Sight) string {
	if len(sight.Since) < manyChanges {
		return ""
	}
	return " That's a lot to keep in mind, so use describe with all of it as it is now."
}

// alters is whether this says, for anybody, what a place is like.
func alters(e game.Event, place string) bool {
	return slices.Contains([]game.Kind{game.Described, game.Altered}, e.Kind) && e.Place == place && len(e.Who) == 0
}
