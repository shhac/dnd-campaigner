package web

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// Theme is how a campaign looks and sounds. Each has its own, in art/theme.json, and what
// it leaves out stays as it is in plain.
type Theme struct {
	Style
	// People are colours for party members, by folder name.
	People map[string]string `json:"people,omitempty"`
	// Others are colours for everyone else, in the order they turn up.
	Others []string `json:"others,omitempty"`
}

// Style is the part of a theme that the page is sent.
type Style struct {
	Sky    string `json:"sky"`    // behind everyone
	Ground string `json:"ground"` // the colour under their feet, and of anything that needs attention
	Ink    string `json:"ink"`
	Paper  string `json:"paper"`
	Hush   string `json:"hush"` // what is said quietly
	// Slant is how far shapes lean, in degrees, and Ragged how uneven their edges
	// are, from 0 to 1. Movement is how much people bounce about, from 0 to 1.
	Slant    float64 `json:"slant"`
	Ragged   float64 `json:"ragged"`
	Movement float64 `json:"movement"`
	// Dots is a print texture on the ground, from 0 to 1.
	Dots float64 `json:"dots"`
	// Heading and Reading are typefaces: poster, serif, plain or typewriter.
	Heading string `json:"heading"`
	Reading string `json:"reading"`
	Music   Music  `json:"music"`
}

// Music is what the page plays quietly under the story. The page makes it up as
// it goes, from these, in band.js.
type Music struct {
	Key   string  `json:"key"`
	Scale string  `json:"scale"`
	Pace  float64 `json:"pace"`  // beats a minute
	Beats int     `json:"beats"` // in a bar
	Pad   string  `json:"pad"`   // holds the chords
	Lead  string  `json:"lead"`  // plays the tune
	Air   string  `json:"air"`   // the sound of the place itself
}

func plain() Theme {
	return Theme{Style: Style{
		Sky: "#1d2329", Ground: "#4a5a66", Ink: "#111417", Paper: "#f1ece1", Hush: "#17353b",
		Slant: 1.5, Ragged: .3, Movement: .6, Heading: "plain", Reading: "serif",
		Music: Music{Key: "D", Scale: "dorian", Pace: 54, Beats: 4, Pad: "strings", Lead: "harp", Air: "still"},
	},
		Others: []string{"#f5bd3a", "#e8a07a", "#c9d18b", "#d3b2e6", "#9fd0c0", "#e6c9a8"},
	}
}

// palette is for party members a theme gives no colour.
var palette = []string{"#35c9cf", "#ff7fbd", "#6f9bff", "#8fd04a", "#ff9d57", "#b79bff", "#e9e06a", "#ff8a80", "#6fd8a8"}

var (
	colour = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	faces  = []string{"poster", "serif", "plain", "typewriter"}
	keys   = []string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
	scales = []string{"major", "lydian", "dorian", "minor", "harmonic", "phrygian"}
	pads   = []string{"reed", "strings", "glass", "choir"}
	leads  = []string{"musicbox", "bell", "harp", "kantele", "plucked", "flute"}
	airs   = []string{"still", "wind", "sea", "steam", "embers", "drips", "clockwork"}
)

// ReadTheme loads a campaign's look from its folder.
func ReadTheme(dir string) (Theme, error) {
	t := plain()
	raw, err := os.ReadFile(filepath.Join(dir, "art", "theme.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return t, fmt.Errorf("art/theme.json: %w", err)
	}
	return t, t.check()
}

func (t Theme) check() error {
	all := append([]string{t.Sky, t.Ground, t.Ink, t.Paper, t.Hush}, t.Others...)
	for _, c := range append(all, slices.Collect(maps.Values(t.People))...) {
		if !colour.MatchString(c) {
			return fmt.Errorf("art/theme.json: %q should be a colour such as #ff4f1a", c)
		}
	}
	if len(t.Others) == 0 {
		return errors.New("art/theme.json: others needs at least one colour")
	}
	for _, f := range []string{t.Heading, t.Reading} {
		if !slices.Contains(faces, f) {
			return fmt.Errorf("art/theme.json: %q isn't a typeface. Use one of: %s", f, strings.Join(faces, ", "))
		}
	}
	for _, n := range []float64{t.Ragged, t.Movement, t.Dots} {
		if n < 0 || n > 1 {
			return errors.New("art/theme.json: ragged, movement and dots run from 0 to 1")
		}
	}
	if t.Slant < 0 || t.Slant > 12 {
		return errors.New("art/theme.json: slant runs from 0 to 12 degrees")
	}
	return t.Music.check()
}

func (m Music) check() error {
	for _, c := range []struct {
		what, is string
		from     []string
	}{{"key", m.Key, keys}, {"scale", m.Scale, scales}, {"pad", m.Pad, pads}, {"lead", m.Lead, leads}, {"air", m.Air, airs}} {
		if !slices.Contains(c.from, c.is) {
			return fmt.Errorf("art/theme.json: music has no %s called %q. Use one of: %s", c.what, c.is, strings.Join(c.from, ", "))
		}
	}
	if m.Pace < 30 || m.Pace > 140 {
		return errors.New("art/theme.json: the music's pace runs from 30 to 140 beats a minute")
	}
	if m.Beats < 2 || m.Beats > 7 {
		return errors.New("art/theme.json: the music has from 2 to 7 beats in a bar")
	}
	return nil
}

// look is what every viewer's lines are drawn with. It never changes during a
// run, so they can share it.
type look struct {
	theme   Theme
	gallery art.Gallery
	party   map[string]string // colours
	words   map[string]bool   // everything the campaign writes in lower case
	key     []byte
}

func newLook(c *campaign.Campaign, t Theme, g art.Gallery) *look {
	l := &look{theme: t, gallery: g, party: partyColours(c, t), words: ordinaryWords(c), key: make([]byte, 32)}
	rand.Read(l.key) // it never fails, by its own account
	return l
}

func ordinaryWords(c *campaign.Campaign) map[string]bool {
	words := map[string]bool{}
	for _, d := range c.Common() {
		for _, w := range strings.FieldsFunc(d.Text, func(r rune) bool { return !inWord(r) }) {
			if strings.ToLower(w) == w {
				words[w] = true
			}
		}
	}
	return words
}

// partyColours gives everyone in the party the theme's colour for them, or one
// of the palette's that nobody has, for as long as there are any.
func partyColours(c *campaign.Campaign, t Theme) map[string]string {
	order := slices.Clone(c.Starting)
	for _, m := range c.Party {
		if !slices.Contains(order, m.ID) {
			order = append(order, m.ID)
		}
	}
	taken := slices.Collect(maps.Values(t.People))
	free := slices.DeleteFunc(slices.Clone(palette), func(p string) bool { return slices.Contains(taken, p) })
	if len(free) == 0 {
		free = slices.Clone(palette)
	}
	colours := map[string]string{}
	for _, id := range order {
		colours[id] = t.People[id]
		if colours[id] == "" {
			colours[id] = free[0]
			free = append(free[1:], free[0])
		}
	}
	return colours
}

// handle is how the page refers to someone.
func (l *look) handle(id string) string {
	if id == game.GM {
		return id
	}
	mac := hmac.New(sha256.New, l.key)
	mac.Write([]byte(id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:9])
}
