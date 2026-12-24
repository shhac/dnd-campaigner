package table

import (
	"context"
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
	done  chan backdrop
}

type backdrop struct{ place, picture string }

func newBackdrops() backdrops {
	return backdrops{asked: map[string]bool{}, done: make(chan backdrop, maxPlaces)}
}

// furnish has wherever the party is drawn, if the owner wants that and no picture
// shows it. By now the GM has had a turn in which to choose one.
func (t *Table) furnish() {
	if t.DrawPlace == nil {
		return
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
			t.sendFor(place, place, art.Scene{Sort: sight.Sort, What: sight.Open, Light: light})
		case shown && p.Stocked && chosen.Light == light && !slices.Contains(p.Lights, light):
			t.sendFor(p.ID+" "+light, place, art.Scene{Of: p.ID, Light: light})
		}
	}
}

// sendFor has a background drawn once. If it can't be, there is none.
func (t *Table) sendFor(key, place string, scene art.Scene) {
	if t.backdrops.asked[key] || len(t.backdrops.asked) == maxPlaces {
		return
	}
	t.backdrops.asked[key] = true
	t.atADesk(func(ctx context.Context) error {
		picture, err := t.DrawPlace(ctx, scene)
		if err == nil {
			t.backdrops.done <- backdrop{place, picture}
		}
		return err
	})
}

// unveil puts up a background that has been finished, for whoever is there.
func (t *Table) unveil(b backdrop) error {
	s := t.state()
	if p, _, shown := t.Gallery.Shown(b.place, s.Scenery(b.place)); shown && p.ID != b.picture {
		return nil // the GM has chosen another meanwhile
	}
	_, err := t.write(game.Event{Kind: game.Setting, Actor: game.GM, Place: b.place, Look: b.picture, SeenBy: withGM(perceiving(s, s.Company(b.place), "", game.Blinded))})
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
