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
	"regexp"
	"slices"
	"strconv"
	"strings"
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
	answersTo                []string
}

// Campaign is a loaded campaign folder.
type Campaign struct {
	ID, Title string
	Party     []Character
	Starting  []string
	Cast      []Person

	docs []Doc
}

type settings struct {
	StartingParty []string `json:"starting_party"`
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
	if c.Starting, err = c.starting(dir); err != nil {
		return nil, err
	}
	c.Cast = c.people()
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

func (c *Campaign) starting(dir string) ([]string, error) {
	everyone := make([]string, 0, len(c.Party))
	for _, m := range c.Party {
		everyone = append(everyone, m.ID)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "campaign.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return everyone, nil
	}
	if err != nil {
		return nil, err
	}
	var s settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("campaign.json: %w", err)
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

// Resolve finds the one party member who answers to a name. A name that two of
// them share finds neither, since guessing could tell one of them a secret meant
// for the other.
func (c *Campaign) Resolve(name string) (Character, bool) {
	found := c.answering(fold(name))
	if len(found) != 1 {
		return Character{}, false
	}
	return found[0], true
}

func (c *Campaign) answering(folded string) []Character {
	var found []Character
	for _, m := range c.Party {
		if slices.Contains(m.answersTo, folded) {
			found = append(found, m)
		}
	}
	return found
}

// Mentioned reports whether spoken text names this character.
func (m Character) Mentioned(text string) bool {
	return slices.ContainsFunc(words(text), func(w string) bool { return slices.Contains(m.answersTo, w) })
}

// ForPlayer is everything in the campaign one character's player may read: the
// common files, their own sheet, and how the story opens if they are there when
// it does. What others look like comes separately, because it depends on who has
// been met.
func (c *Campaign) ForPlayer(id string) []Doc {
	m, ok := c.Character(id)
	if !ok {
		return nil
	}
	if !slices.Contains(c.Starting, id) {
		return append(c.Common(), m.sheet)
	}
	return append(c.ForParty(), m.sheet)
}

// ForParty is what everyone there at the start may read: what anyone knows, and their
// own situation, which nobody outside the party would.
func (c *Campaign) ForParty() []Doc {
	d, ok := c.doc("party/opening.md")
	if !ok {
		return c.Common()
	}
	return append(c.Common(), d)
}

// Common is what everyone at the table may read.
func (c *Campaign) Common() []Doc { return c.under("common/") }

// Appearance is what anyone present can see of a character.
func (c *Campaign) Appearance(id string) Doc {
	m, _ := c.Character(id)
	return m.appearance
}

// ForGM is what the Game Master always has to hand for this party.
func (c *Campaign) ForGM(present []string, act int) []Doc {
	docs := c.ForParty()
	for _, p := range []string{"gm/overview.md", "gm/opening.md", "gm/style.md", "gm/story-arcs/UNLOCK.md", fmt.Sprintf("gm/story-arcs/act-%d.md", act)} {
		if d, ok := c.doc(p); ok {
			docs = append(docs, d)
		}
	}
	for _, id := range present {
		docs = append(docs, c.CharacterForGM(id)...)
	}
	return docs
}

// CharacterForGM is what the Game Master is given about one character.
func (c *Campaign) CharacterForGM(id string) []Doc {
	m, ok := c.Character(id)
	if !ok {
		return nil
	}
	docs := []Doc{m.sheet, m.appearance}
	if m.notes.Text != "" {
		docs = append(docs, m.notes)
	}
	return docs
}

var actFile = regexp.MustCompile(`(?:^|/)act-(\d+)\b`)

// GMFiles lists what the Game Master may look up, leaving out any later act.
func (c *Campaign) GMFiles(act int) []string {
	var files []string
	for _, d := range c.docs {
		if m := actFile.FindStringSubmatch(d.Path); m != nil {
			if n, _ := strconv.Atoi(m[1]); n > act {
				continue
			}
		}
		files = append(files, d.Path)
	}
	return files
}

// ReadForGM opens a file the Game Master asked for. Campaign files refer to each
// other by paths relative to the campaign, to gm/ or to themselves, so an
// unambiguous ending is enough. Nothing outside GMFiles can be reached.
func (c *Campaign) ReadForGM(name string, act int) (Doc, error) {
	files := c.GMFiles(act)
	wanted := strings.TrimPrefix(path.Clean("/"+strings.TrimSpace(name)), "/")
	for _, p := range []string{wanted, "gm/" + wanted, "gm/npcs/" + wanted} {
		if slices.Contains(files, p) {
			d, _ := c.doc(p)
			return d, nil
		}
	}
	var matches []string
	for _, p := range files {
		if strings.HasSuffix(p, "/"+wanted) {
			matches = append(matches, p)
		}
	}
	switch len(matches) {
	case 0:
		return Doc{}, fmt.Errorf("there is no file called %q in the list you were given", name)
	case 1:
		d, _ := c.doc(matches[0])
		return d, nil
	}
	return Doc{}, fmt.Errorf("%q could be any of: %s", name, strings.Join(matches, ", "))
}
