package art

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// Place is somewhere that has been drawn. Its folder is named after it, and has
// a picture for each light and place.json to describe them.
type Place struct {
	ID string `json:"-"`
	// Name and Called are what a Game Master would call it.
	Name   string   `json:"name"`
	Called []string `json:"called"`
	// Inside is the larger place it is part of, if that has been drawn too.
	Inside string `json:"inside,omitempty"`
	// Lights are what it has been drawn in, the usual one first.
	Lights []string `json:"lights"`
	Shows  string   `json:"shows"`
	Made   struct {
		By string `json:"by"`
		On string `json:"on"`
	} `json:"made"`
	Approved bool `json:"approved"`

	dir string
}

// File is its picture in one light.
func (p Place) File(light string) string { return filepath.Join(p.dir, light+".webp") }

func loadPlaces(dir string) ([]Place, error) {
	files, err := filepath.Glob(filepath.Join(dir, "art", "places", "*", "place.json"))
	if err != nil {
		return nil, err
	}
	var places []Place
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		p := Place{dir: filepath.Dir(file)}
		p.ID = filepath.Base(p.dir)
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if len(p.Lights) == 0 {
			return nil, fmt.Errorf("%s names no lights", file)
		}
		for _, light := range p.Lights {
			if _, err := os.Stat(p.File(light)); err != nil {
				return nil, fmt.Errorf("%s has no picture for %s", p.ID, light)
			}
		}
		if p.Approved {
			places = append(places, p)
		}
	}
	return places, distinct(places)
}

// distinct makes sure that a name can only mean one place.
func distinct(places []Place) error {
	taken := map[string]string{}
	var clashes []error
	for _, p := range places {
		for _, name := range append([]string{p.Name}, p.Called...) {
			if other, ok := taken[plainly(name)]; ok && other != p.ID {
				clashes = append(clashes, fmt.Errorf("%s and %s are both called %q", other, p.ID, name))
			}
			taken[plainly(name)] = p.ID
		}
	}
	return errors.Join(clashes...)
}

// Places are everywhere that has been drawn.
func (g Gallery) Places() []Place { return slices.Clone(g.places) }

// Place finds one by its folder's name.
func (g Gallery) Place(id string) (Place, bool) {
	i := slices.IndexFunc(g.places, func(p Place) bool { return p.ID == id })
	if i < 0 {
		return Place{}, false
	}
	return g.places[i], true
}

// Shown is the picture for a place in play, and the light it's in: the one the GM
// chose, or else one that goes by exactly that name. Nothing is guessed from a
// name that is only similar, since the wrong room is worse than none.
func (g Gallery) Shown(name string, chosen game.Look) (p Place, light string, ok bool) {
	p, ok = g.Place(chosen.Picture)
	if !ok {
		i := slices.IndexFunc(g.places, func(p Place) bool { return p.goesBy(name) })
		if i < 0 {
			return Place{}, "", false
		}
		p = g.places[i]
	}
	if !slices.Contains(p.Lights, chosen.Light) {
		return p, p.Lights[0], true
	}
	return p, chosen.Light, true
}

func (p Place) goesBy(name string) bool {
	same := func(other string) bool { return plainly(other) == plainly(name) }
	return same(p.Name) || slices.ContainsFunc(p.Called, same)
}

func plainly(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	return strings.TrimPrefix(name, "the ")
}
