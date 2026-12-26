// Package art finds the pictures a campaign has. Each lies in art/, in a folder
// for whoever it shows, with a file of tags beside it that say what can be seen
// in it and how it was made.
package art

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// Usual is how someone looks unless something has changed it.
	Usual = "usual"
	// Before is how someone looked in the prologue, if they have changed since. It
	// isn't an outfit, so nobody can change into it.
	Before = "before"
	// Worn begins the name of an outfit that was first drawn during a game. Nobody
	// has it of their own, whether it's that game's alone or the campaign has kept it
	// for whenever they next put on something like it.
	Worn = "worn-"
	// Neutral is the picture every other of the same look is drawn from.
	Neutral = "neutral"
)

// Moods are how someone can look besides neutral. Being hurt is in the feelings,
// and being injured is in the body.
var Moods = []string{"amused", "angry", "worried", "sad", "surprised", "determined", "hurt", "injured"}

// Tags describe a picture. They hold only what the party could see for
// themselves, because choices the players notice are made from them.
type Tags struct {
	Who  string `json:"who"`
	Look string `json:"look"`
	// For is what these clothes are worn for, if they aren't the usual ones. It
	// goes after "dressed", such as "for bed".
	For    string `json:"for,omitempty"`
	Mood   string `json:"mood"`
	Stance string `json:"stance"`
	// Shows is what is in the picture: age, build, hair and so on.
	Shows map[string]string `json:"shows"`
	Head  Head              `json:"head"`
	Made  struct {
		By     string `json:"by"`
		On     string `json:"on"`
		From   string `json:"from,omitempty"`   // the description it was drawn from
		SHA256 string `json:"sha256,omitempty"` // of that description, to tell when it changes
	} `json:"made"`
	Approved bool `json:"approved"`
}

// Head is where the head is, as parts of the picture's width and height.
type Head struct {
	X   float64 `json:"x"`
	Top float64 `json:"top"`
}

// Picture is a file and its tags.
type Picture struct {
	Tags
	File string
}

// Gallery is a campaign's approved pictures. Copies of one share its pictures, so
// what is added to it during play is seen by everyone who has it.
type Gallery struct {
	mu       *sync.RWMutex // guards pictures and stocked
	pictures map[string]Picture
	stocked  map[string]Place
	places   []Place
	// Cover is what somebody choosing between campaigns sees, by its shape.
	Cover map[string]string
}

// Shapes are those a cover is drawn in: for a phone, and for a wide screen.
var Shapes = []string{"tall", "wide"}

// Load reads the tags of every picture in a campaign's folder.
func Load(dir string) (Gallery, error) {
	g := Gallery{mu: &sync.RWMutex{}, pictures: map[string]Picture{}, stocked: map[string]Place{}}
	for _, folder := range []string{"party", "cast", "extras"} {
		if err := g.add(filepath.Join(dir, "art"), folder); err != nil {
			return g, err
		}
	}
	g.Cover = cover(filepath.Join(dir, "art", "cover"))
	var err error
	g.places, err = loadPlaces(filepath.Join(dir, "art"))
	return g, errors.Join(err, distinct(g.places))
}

func cover(dir string) map[string]string {
	found := map[string]string{}
	for _, shape := range Shapes {
		file := filepath.Join(dir, shape+".webp")
		if _, err := os.Stat(file); err == nil {
			found[shape] = file
		}
	}
	return found
}

// Stock adds the extras and places kept on this computer.
func (g Gallery) Stock(dir string) error {
	return errors.Join(g.add(dir, "extras"), g.stockPlaces(dir))
}

// Dress adds what people have been drawn in during one game.
func (g Gallery) Dress(dir string) error {
	return errors.Join(g.add(dir, "party"), g.add(dir, "cast"), g.add(dir, "extras"))
}

func (g Gallery) add(dir, folder string) error {
	root := os.DirFS(dir)
	files, err := fs.Glob(root, path.Join(folder, "*", "*", "*.webp"))
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, file := range files {
		p, err := read(root, file)
		if err != nil {
			return err
		}
		p.File = filepath.Join(dir, filepath.FromSlash(file))
		if p.Approved {
			g.pictures[strings.TrimSuffix(file, ".webp")] = p
		}
	}
	return nil
}

func read(root fs.FS, file string) (Picture, error) {
	var p Picture
	raw, err := fs.ReadFile(root, strings.TrimSuffix(file, ".webp")+".json")
	if errors.Is(err, fs.ErrNotExist) {
		return p, fmt.Errorf("%s has no tags beside it", file)
	}
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(raw, &p.Tags); err != nil {
		return p, fmt.Errorf("the tags of %s: %w", file, err)
	}
	return p, nil
}

// Of finds a picture of someone as the log refers to them: a party member by
// folder name, anyone else with cast/ in front, and an extra by what Extras calls
// them.
func (g Gallery) Of(id, look, mood string) (Picture, bool) {
	if !strings.Contains(id, "/") {
		id = "party/" + id
	}
	if g.mu == nil {
		return Picture{}, false
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	p, ok := g.pictures[id+"/"+look+"/"+mood]
	return p, ok
}

// Face is whose pictures show someone: their own, or else those of the extra
// who has been chosen for them.
func (g Gallery) Face(id, chosen string) string {
	if _, drawn := g.Of(id, Usual, Neutral); drawn {
		return id
	}
	return cmp.Or(chosen, id)
}

// MoodsOf are the moods someone has been drawn in, for a given look.
func (g Gallery) MoodsOf(id, look string) []string {
	var drawn []string
	for _, mood := range Moods {
		if _, ok := g.Of(id, look, mood); ok {
			drawn = append(drawn, mood)
		}
	}
	return drawn
}
