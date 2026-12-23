// Package art finds the pictures a campaign has. Each lies in art/, in a folder
// for whoever it shows, with a file of tags beside it that say what can be seen
// in it and how it was made.
package art

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	// Usual is how someone looks unless something has changed it.
	Usual = "usual"
	// Neutral is the picture every other of the same look is drawn from.
	Neutral = "neutral"
)

// Moods are how someone can look besides neutral.
var Moods = []string{"amused", "angry", "worried", "sad", "surprised", "determined", "hurt"}

// Tags describe a picture. They hold only what the party could see for
// themselves, because choices the players notice are made from them.
type Tags struct {
	Who    string `json:"who"`
	Look   string `json:"look"`
	Mood   string `json:"mood"`
	Stance string `json:"stance"`
	// Shows is what is in the picture: age, build, hair and so on.
	Shows map[string]string `json:"shows"`
	// Head is where the head is, as parts of the picture's width and height.
	Head struct {
		X   float64 `json:"x"`
		Top float64 `json:"top"`
	} `json:"head"`
	Made struct {
		By     string `json:"by"`
		On     string `json:"on"`
		From   string `json:"from"`   // the description it was drawn from
		SHA256 string `json:"sha256"` // of that description, to tell when it changes
	} `json:"made"`
	Approved bool `json:"approved"`
}

// Picture is a file and its tags.
type Picture struct {
	Tags
	File string
}

// Gallery is a campaign's approved pictures.
type Gallery struct {
	pictures map[string]Picture
	places   []Place
}

// Load reads the tags of every picture in a campaign's folder.
func Load(dir string) (Gallery, error) {
	g := Gallery{pictures: map[string]Picture{}}
	root := os.DirFS(dir)
	for _, folder := range []string{"party", "cast"} {
		files, err := fs.Glob(root, path.Join("art", folder, "*", "*", "*.webp"))
		if err != nil {
			return g, err
		}
		for _, file := range files {
			p, err := read(root, file)
			if err != nil {
				return g, err
			}
			p.File = filepath.Join(dir, filepath.FromSlash(file))
			if p.Approved {
				g.pictures[strings.TrimSuffix(strings.TrimPrefix(file, "art/"), ".webp")] = p
			}
		}
	}
	var err error
	g.places, err = loadPlaces(dir)
	return g, err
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
// folder name, and anyone else with cast/ in front.
func (g Gallery) Of(id, look, mood string) (Picture, bool) {
	if !strings.HasPrefix(id, "cast/") {
		id = "party/" + id
	}
	p, ok := g.pictures[id+"/"+look+"/"+mood]
	return p, ok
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
