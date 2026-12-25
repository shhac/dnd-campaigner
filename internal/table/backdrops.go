package table

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	// maxPlaces is how many backgrounds one session may have drawn.
	maxPlaces = 8
	// maxSort is how long the name for a sort of place can be.
	maxSort = 60
)

// backdrops are the backgrounds being drawn while play goes on without them.
type backdrops struct {
	asked map[string]bool // what has been sent for: a place, or a picture and its new light
}

// furnish has wherever the party is drawn, if the owner wants that and no picture
// shows it. By now the GM has had a turn in which to choose one.
func (t *Table) furnish() error {
	if t.DrawPlace == nil {
		return nil
	}
	s := t.state()
	light := game.Day
	if s.Light == game.Night {
		light = s.Light
	}
	for _, place := range places(s) {
		sight, chosen := s.Sights[place], s.Scenery(place)
		p, _, shown := t.Gallery.Shown(place, chosen)
		switch {
		case !shown && sight.Open != "" && sight.Sort != "":
			if kept, ok := t.keptFor(s, sight.Sort); ok {
				if err := t.unveil(place, kept); err != nil {
					return err
				}
				continue
			}
			t.sendFor(place, place, art.Scene{Sort: sight.Sort, What: sight.Open, Light: light})
		case shown && p.Stocked && chosen.Light == light && !slices.Contains(p.Lights, light):
			t.sendFor(p.ID+" "+light, place, art.Scene{Of: p.ID, Light: light})
		}
	}
	return nil
}

// keptFor is a picture already drawn of just this sort of place, such as one that
// was finished after the game was left. One that shows somewhere else in this
// story would make two places look like the same one.
func (t *Table) keptFor(s game.State, sort string) (string, bool) {
	for _, p := range t.Gallery.Places() {
		elsewhere := slices.ContainsFunc(slices.Collect(maps.Values(s.Settings)), func(l game.Look) bool { return l.Picture == p.ID })
		if p.Stocked && !elsewhere && strings.EqualFold(p.Name, sort) {
			return p.ID, true
		}
	}
	return "", false
}

// sendFor has a background drawn once. If it can't be, there is none.
func (t *Table) sendFor(key, place string, scene art.Scene) {
	if t.backdrops.asked[key] || len(t.backdrops.asked) == maxPlaces {
		return
	}
	t.backdrops.asked[key] = true
	t.atADesk(func(ctx context.Context) func() error {
		picture, err := t.DrawPlace(ctx, scene)
		return func() error {
			if err != nil {
				return t.undrawn(err)
			}
			return t.unveil(place, picture)
		}
	})
}

// unveil puts up a background that has been finished, for whoever is there.
func (t *Table) unveil(place, picture string) error {
	s := t.state()
	if p, _, shown := t.Gallery.Shown(place, s.Scenery(place)); shown && p.ID != picture {
		return nil // the GM has chosen another meanwhile
	}
	_, err := t.write(game.Event{Kind: game.Setting, Actor: game.GM, Place: place, Look: picture, SeenBy: withGM(perceiving(s, s.Company(place), "", game.Blinded))})
	return err
}

// sorted checks what sort of place somewhere is said to be, if it's going to be
// drawn. The picture is kept by that for other games, so it can't name anybody.
func (t *Table) sorted(s game.State, place, sort string) error {
	if t.DrawPlace == nil {
		return nil
	}
	if _, _, shown := t.Gallery.Shown(place, s.Scenery(place)); shown {
		return nil
	}
	if sort == "" && s.Sights[place].Sort == "" {
		return seat.Refuse("Say what sort of place it is, in sort. No picture shows it, so it's about to be drawn.")
	}
	if len([]rune(sort)) > maxSort {
		return seat.Refuse("Keep sort to a few words, such as: a cramped cobbler's shop.")
	}
	for _, id := range slices.Concat(s.Present(), s.Outsiders()) {
		if name := t.fullName(id); len(campaign.Spellings(name)) > 0 && campaign.Named(sort, name) {
			return seat.Refuse("Leave %s out of sort. It's for any place like this one.", strings.TrimSpace(name))
		}
	}
	return nil
}
