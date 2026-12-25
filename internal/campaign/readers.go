package campaign

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// ForPlayer is everything in the campaign one character's player may read: the
// common files, their own sheet, and how the story opens if they are there when
// it does. What others look like comes separately, because it depends on who has
// been met. During the prologue their sheet and the opening would tell them what
// is about to happen, so they have who they were then.
func (c *Campaign) ForPlayer(id string, past game.Past) []Doc {
	m, ok := c.Character(id)
	if !ok {
		return nil
	}
	if c.inPrologue(id, past) {
		return append(c.Common(), c.Prologue.mine)
	}
	docs := c.Common()
	if slices.Contains(c.Starting, id) {
		docs = c.ForParty()
	}
	return append(append(docs, c.earlier(id, past)...), m.sheet)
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
func (c *Campaign) ForGM(present []string, act int, past game.Past) []Doc {
	docs := c.ForParty()
	for _, p := range []string{"gm/overview.md", "gm/opening.md", "gm/style.md", "gm/story-arcs/UNLOCK.md", fmt.Sprintf("gm/story-arcs/act-%d.md", act)} {
		if d, ok := c.doc(p); ok {
			docs = append(docs, d)
		}
	}
	if past == game.Telling && c.Prologue != nil {
		docs = append(docs, c.Prologue.about)
	}
	for _, id := range present {
		docs = append(docs, c.CharacterForGM(id, past)...)
	}
	return docs
}

// CharacterForGM is what the Game Master is given about one character.
func (c *Campaign) CharacterForGM(id string, past game.Past) []Doc {
	m, ok := c.Character(id)
	if !ok {
		return nil
	}
	docs := append([]Doc{m.sheet, m.appearance}, c.earlier(id, past)...)
	if c.inPrologue(id, past) {
		docs = append(docs, c.Prologue.mine)
	}
	if m.notes.Text != "" {
		docs = append(docs, m.notes)
	}
	return docs
}

var actFile = regexp.MustCompile(`(?:^|/)act-(\d+)\b`)

// Acts is how many acts the story has.
func (c *Campaign) Acts() int {
	last := 1
	for _, d := range c.docs {
		last = max(last, actOf(d.Path))
	}
	return last
}

// actOf is the act that a file is kept back for, or 0.
func actOf(file string) int {
	m := actFile.FindStringSubmatch(file)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// GMFiles lists what the Game Master may look up, leaving out any later act.
func (c *Campaign) GMFiles(act int) []string {
	var files []string
	for _, d := range c.docs {
		if actOf(d.Path) > act || c.ofPrologue(d.Path) {
			continue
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

// ForPerson is all that whoever plays someone outside the party may read:
// what everyone knows, and that person's own page if they have one. In the
// prologue it's who they were then, because their page knows what comes later.
func (c *Campaign) ForPerson(id string, past game.Past) []Doc {
	i := slices.IndexFunc(c.Cast, func(p Person) bool { return p.ID == id })
	switch {
	case i < 0:
		return c.Common()
	case past == game.Telling:
		return append(c.Common(), c.Cast[i].then)
	}
	return append(c.Common(), c.Cast[i].page)
}

// InPrologue is whether someone with a page may be met in the prologue.
func (c *Campaign) InPrologue(id string) bool {
	return !slices.ContainsFunc(c.Cast, func(p Person) bool { return p.ID == id && p.then.Text == "" })
}

// PersonForGM is what the Game Master is given about someone in cast/.
func (c *Campaign) PersonForGM(id string, past game.Past) []Doc {
	if past == game.Telling {
		if d, ok := c.doc(path.Join("cast", id, prologuePage)); ok {
			return []Doc{d}
		}
	}
	var docs []Doc
	for _, p := range []string{"cast/" + id + ".md", "gm/npcs/" + id + ".md"} {
		if d, ok := c.doc(p); ok {
			docs = append(docs, d)
		}
	}
	return docs
}

// earlier is what one character's player is given about the time before the
// opening, besides what they have played themselves.
func (c *Campaign) earlier(id string, past game.Past) []Doc {
	if c.Prologue == nil || c.Prologue.Who != id || past != game.Untold || c.Prologue.before.Text == "" {
		return nil
	}
	return []Doc{c.Prologue.before}
}

// inPrologue is whether a character is in the prologue, and it is being played.
func (c *Campaign) inPrologue(id string, past game.Past) bool {
	return past == game.Telling && c.Prologue != nil && c.Prologue.Who == id
}

// ofPrologue is whether a file is one that is handed out only when it applies.
func (c *Campaign) ofPrologue(file string) bool {
	if strings.HasPrefix(file, "cast/") && path.Base(file) == prologuePage {
		return true
	}
	return c.Prologue != nil && slices.Contains([]string{prologueFile, c.Prologue.mine.Path, c.Prologue.before.Path}, file)
}
