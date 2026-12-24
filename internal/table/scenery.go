package table

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

type settingArgs struct {
	Place   string `json:"place"`
	Picture string `json:"picture"`
	Light   string `json:"light"`
}

// sceneryTools let the GM choose what players see behind the people, in a
// campaign that has pictures of its places.
func (t *Table) sceneryTools() []seat.Tool {
	var ids, all []string
	for _, p := range t.Gallery.Places() {
		ids = append(ids, p.ID)
		all = append(all, fmt.Sprintf("%s (%s)", p.ID, strings.Join(p.Lights, ", ")))
	}
	if len(ids) == 0 {
		return nil
	}
	return []seat.Tool{
		seat.NewTool("show_place", "Choose the picture behind a place where people are, and its light. Do it when they go somewhere that has a picture, and it follows the clock from day to night by itself. The pictures, with the light each has: "+strings.Join(all, "; ")+".",
			seat.Object(
				seat.Text("place", "The place, by the name it has in play."),
				seat.OneOf("picture", "The one that shows it. If none does, leave it as it is.", ids...),
				seat.Maybe(seat.Text("light", "One of the lights that picture has. Leave out to go by the hour."))),
			gmTool(t, t.setting)),
	}
}

func (t *Table) setting(_ *turn, a settingArgs) (string, error) {
	p, ok := t.Gallery.Place(a.Picture)
	if !ok {
		return "", seat.Refuse("There is no picture called %s.", a.Picture)
	}
	s, place := t.state(), t.samePlace(a.Place)
	company := s.Company(place)
	if len(company) == 0 {
		return "", seat.Refuse("Nobody is there. People are at: %s", strings.Join(occupied(s), "; "))
	}
	if a.Light != "" && !slices.Contains(p.Lights, a.Light) {
		return "", seat.Refuse("%s has been drawn in: %s.", p.ID, strings.Join(p.Lights, ", "))
	}
	if s.Clock > 0 && (a.Light == game.Day || a.Light == game.Night) && a.Light != s.Light {
		return "", seat.Refuse("It's %s, so it's %s. Leave light out to follow the clock, or move it on with pass_time.", t.Campaign.Time.Dated(s.Clock), s.Light)
	}
	return t.record(game.Event{Kind: game.Setting, Actor: game.GM, Place: place, Look: p.ID, Light: a.Light, SeenBy: withGM(perceiving(s, company, "", game.Blinded))}, "Shown.")
}

// scenery tells the GM what the players see behind the people somewhere.
func (t *Table) scenery(s game.State, place string) string {
	if len(t.Gallery.Places()) == 0 {
		return ""
	}
	p, light, ok := t.Gallery.Shown(place, s.Scenery(place))
	if !ok {
		if t.backdrops.asked[place] {
			return " A picture of it is being drawn."
		}
		if t.DrawPlace != nil && s.Sights[place].Sort == "" {
			return " No picture is shown. Use show_place if one fits. If none does, describe it again with sort, and it'll be drawn."
		}
		return " No picture is shown. Use show_place if one fits."
	}
	return fmt.Sprintf(" The picture is %s, %s.", p.ID, light)
}

// occupied is everywhere that anyone is, the party's places first.
func occupied(s game.State) []string {
	all := places(s)
	for _, id := range s.Outsiders() {
		if place := s.Cast[id].Place; !slices.Contains(all, place) {
			all = append(all, place)
		}
	}
	return all
}

func places(s game.State) []string {
	var all []string
	for _, id := range s.Present() {
		if !slices.Contains(all, s.Places[id]) {
			all = append(all, s.Places[id])
		}
	}
	return all
}

// samePlace is the name already in use for a place, so that a capital letter
// doesn't leave two people in one room unable to hear each other.
func (t *Table) samePlace(name string) string {
	name = strings.TrimSpace(name)
	s := t.state()
	for _, known := range append(occupied(s), slices.Sorted(maps.Keys(s.Sights))...) {
		if strings.EqualFold(known, name) {
			return known
		}
	}
	return name
}
