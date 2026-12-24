package campaign

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// Prologue is a short scene from before the opening. Only one character was
// there, so only they and whoever watches the whole table ever hear of it.
type Prologue struct {
	Who   string `json:"who"`
	Place string `json:"place"`
	Light string `json:"light"`
	// Then is what the story says as it goes on to the opening, such as "Two
	// weeks later".
	Then string `json:"then"`

	about Doc
	parts []string
	mine  Doc // what the character's player has instead of a sheet, which knows what comes next
	// before is how the character remembers it in a game that left it out.
	before Doc
}

const (
	prologueFile = "gm/prologue.md"
	// prologuePage is who somebody was in the prologue, in their own folder.
	prologuePage = "prologue.md"
)

// Parts are what has to happen, in order. The Game Master is given each as its
// turn comes.
func (p *Prologue) Parts() []string { return p.parts }

func (c *Campaign) prologue(p *Prologue) (*Prologue, error) {
	if p == nil {
		return nil, nil
	}
	if !slices.Contains(c.Starting, p.Who) {
		return nil, fmt.Errorf("campaign.json has a prologue for %q, who isn't there at the start", p.Who)
	}
	if p.Place == "" || p.Then == "" {
		return nil, fmt.Errorf("campaign.json has a prologue without a place, or without what comes then")
	}
	doc, _ := c.doc(prologueFile)
	about, rest, _ := strings.Cut(doc.Text, "\n## ")
	p.about = Doc{Path: doc.Path, Text: strings.TrimSpace(about)}
	for part := range strings.SplitSeq(rest, "\n## ") {
		if part = strings.TrimSpace(part); part != "" {
			p.parts = append(p.parts, part)
		}
	}
	if len(p.parts) == 0 {
		return nil, fmt.Errorf("%s has no parts. Give each a heading that starts with ##", prologueFile)
	}
	var ok bool
	if p.mine, ok = c.doc(path.Join("party", p.Who, prologuePage)); !ok {
		return nil, fmt.Errorf("party/%s has no prologue.md, so whoever plays them couldn't be told who they are in the prologue", p.Who)
	}
	p.before, _ = c.doc(path.Join("party", p.Who, "before.md"))
	return p, nil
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
