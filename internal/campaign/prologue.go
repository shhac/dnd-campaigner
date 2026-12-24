package campaign

import (
	"fmt"
	"path"
	"slices"
	"strings"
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
