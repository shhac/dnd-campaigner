// Package campaign loads a campaign's design and decides who may read each part
// of it. The folder a file sits in is the only thing that decides.
package campaign

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// Doc is one file of a campaign, with its path relative to the campaign folder.
type Doc struct{ Path, Text string }

// Character is one member of the party.
type Character struct {
	ID       string // the folder's name
	Name     string // as people at the table say it
	FullName string
	Sheet    Sheet

	sheet, appearance, notes Doc
	money                    map[string]int // what they start with
	answersTo                []string
}

// Campaign is a loaded campaign folder.
type Campaign struct {
	ID, Title string
	Party     []Character
	Starting  []string
	Cast      []Person
	Prologue  *Prologue // nil if the campaign has none
	Cover     Cover
	Money     Money
	Time      Time
	Early     []Early
	Known     []game.Name // people and places that everybody knows of

	docs []Doc
}

// Cover is what somebody choosing how to play is shown, before they are anybody.
// It gives nothing away.
type Cover struct {
	// Pitch is one line for somebody choosing between campaigns.
	Pitch string `json:"pitch"`
	// Text is what anyone has to know about the world to follow the first scene.
	Text string `json:"text"`
	// Lines say who each character is to the others, by their folder's name.
	Lines map[string]string `json:"lines"`
}

// Early is something that nobody watching could follow the story without, and the
// scene by whose end it should have been said or shown.
type Early struct {
	What  string `json:"what"`
	Scene int    `json:"scene"`
}

type settings struct {
	StartingParty []string  `json:"starting_party"`
	Prologue      *Prologue `json:"prologue"`
	Cover         Cover     `json:"cover"`
	Money         Money     `json:"money"`
	Time          Time      `json:"time"`
	Places        []string  `json:"places"`
	Early         []Early   `json:"early"`
}

// Load reads the whole campaign once, so nothing written to the folder during a
// game can change what anyone at the table is given.
func Load(dir string) (*Campaign, error) {
	docs, err := readDocs(os.DirFS(dir))
	if err != nil {
		return nil, fmt.Errorf("reading the campaign in %s: %w", dir, err)
	}
	c := &Campaign{ID: filepath.Base(filepath.Clean(dir)), docs: docs}
	overview, ok := c.doc("gm/overview.md")
	if !ok {
		return nil, fmt.Errorf("%s isn't a campaign: it has no gm/overview.md", dir)
	}
	c.Title = heading(overview.Text, c.ID)
	if c.Party, err = c.party(); err != nil {
		return nil, err
	}
	chosen, err := readSettings(dir)
	if err != nil {
		return nil, err
	}
	if c.Starting, err = c.starting(chosen); err != nil {
		return nil, err
	}
	if c.Prologue, err = c.prologue(chosen.Prologue); err != nil {
		return nil, err
	}
	c.Cover, c.Time, c.Early = chosen.Cover, chosen.Time, chosen.Early
	if err := c.Time.settle(); err != nil {
		return nil, err
	}
	if c.Money = chosen.Money; len(c.Money) == 0 {
		c.Money = ordinary
	}
	for i, m := range c.Party {
		purse, err := c.Money.begins(m.sheet.Text)
		c.Party[i].money = purse
		if err != nil {
			c.Party[i].Sheet.problems = append(m.Sheet.problems, err.Error())
		}
	}
	c.Cast = c.people()
	c.Known = c.known(chosen.Places)
	return c, nil
}

func readDocs(root fs.FS) ([]Doc, error) {
	var docs []Doc
	err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || path.Ext(p) != ".md" {
			return nil
		}
		text, err := fs.ReadFile(root, p)
		docs = append(docs, Doc{Path: p, Text: strings.TrimSpace(string(text))})
		return err
	})
	return docs, err
}

func (c *Campaign) party() ([]Character, error) {
	var party []Character
	for _, d := range c.docs {
		if match, _ := path.Match("party/*/sheet.md", d.Path); !match {
			continue
		}
		folder := path.Dir(d.Path)
		sheet, err := ParseSheet(d.Text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", d.Path, err)
		}
		appearance, ok := c.doc(folder + "/appearance.md")
		if !ok {
			return nil, fmt.Errorf("%s has no appearance.md, so nobody could be told what they look like", folder)
		}
		notes, _ := c.doc(folder + "/gm.md")
		id := path.Base(folder)
		full := heading(d.Text, id)
		party = append(party, Character{
			ID: id, Name: shortName(full), FullName: full, Sheet: sheet,
			sheet: d, appearance: appearance, notes: notes, answersTo: names(id, full),
		})
	}
	return party, nil
}

func readSettings(dir string) (settings, error) {
	var s settings
	raw, err := os.ReadFile(filepath.Join(dir, "campaign.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, fmt.Errorf("campaign.json: %w", err)
	}
	return s, nil
}

func (c *Campaign) starting(s settings) ([]string, error) {
	everyone := make([]string, 0, len(c.Party))
	for _, m := range c.Party {
		everyone = append(everyone, m.ID)
	}
	for _, id := range s.StartingParty {
		if !slices.Contains(everyone, id) {
			return nil, fmt.Errorf("campaign.json starts the game with %q, who isn't in party/", id)
		}
	}
	if len(s.StartingParty) == 0 {
		return everyone, nil
	}
	return s.StartingParty, nil
}

func (c *Campaign) doc(p string) (Doc, bool) {
	i := slices.IndexFunc(c.docs, func(d Doc) bool { return d.Path == p })
	if i < 0 {
		return Doc{}, false
	}
	return c.docs[i], true
}

func (c *Campaign) under(prefix string) []Doc {
	var found []Doc
	for _, d := range c.docs {
		if strings.HasPrefix(d.Path, prefix) {
			found = append(found, d)
		}
	}
	return found
}

// Character finds a party member by folder name.
func (c *Campaign) Character(id string) (Character, bool) {
	i := slices.IndexFunc(c.Party, func(m Character) bool { return m.ID == id })
	if i < 0 {
		return Character{}, false
	}
	return c.Party[i], true
}

// InParty is whether an id is one of the party's.
func (c *Campaign) InParty(id string) bool {
	_, ok := c.Character(id)
	return ok
}

// PartySaw is whether any of the party perceived something, which is what anybody
// watching the whole table has seen.
func (c *Campaign) PartySaw(e game.Event) bool { return slices.ContainsFunc(e.SeenBy, c.InParty) }

// Playing is who in the party is in the game, or who will be there when it starts.
func (c *Campaign) Playing(s game.State) []string {
	if present := s.Present(); len(present) > 0 {
		return present
	}
	return c.Starting
}

// Points is how many hit points somebody has: their sheet's, until play changes
// them.
func (m Character) Points(s game.State) game.Points {
	if p := s.Bodies[m.ID].Points; p != nil {
		return *p
	}
	return game.Points{Left: m.Sheet.Left, Of: m.Sheet.HitPoints}
}
