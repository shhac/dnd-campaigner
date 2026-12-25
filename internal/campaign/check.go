package campaign

import (
	"fmt"
	"path"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// NoParty is the problem of a campaign that has no characters yet.
const NoParty = "party/ has nobody to play"

// Problems lists what would stop this campaign being played well, or would let a
// player read something they shouldn't.
func (c *Campaign) Problems() []string {
	var found []string
	for _, p := range []string{"common/world.md", "party/opening.md", "gm/overview.md", "gm/opening.md", "gm/style.md", "gm/story-arcs/UNLOCK.md", "gm/story-arcs/act-1.md"} {
		if d, ok := c.doc(p); !ok || d.Text == "" {
			found = append(found, p+" is missing or empty")
		}
	}
	if len(c.Party) == 0 {
		found = append(found, NoParty)
	}
	for _, m := range c.Party {
		if m.notes.Text == "" {
			found = append(found, "party/"+m.ID+"/gm.md is missing or empty")
		}
		for _, skill := range m.Sheet.unscored {
			found = append(found, fmt.Sprintf("party/%s/sheet.md lists %s without its total bonus, so it would roll as if untrained", m.ID, skill))
		}
		for _, problem := range m.Sheet.problems {
			found = append(found, fmt.Sprintf("party/%s/sheet.md: %s", m.ID, problem))
		}
		if len(c.answering(fold(m.Name))) > 1 {
			found = append(found, fmt.Sprintf("party/%s is called %s at the table, and so is someone else, so neither could be spoken to by that name", m.ID, m.Name))
		}
	}
	if p := c.Prologue; p != nil && p.before.Text == "" {
		found = append(found, "party/"+p.Who+"/before.md is missing or empty, so in a game that leaves the prologue out they wouldn't know what happened")
	}
	if c.Cover.Text != "" && c.Cover.Pitch == "" {
		found = append(found, "campaign.json has no pitch in its cover, for whoever is choosing between campaigns")
	}
	for id := range c.Cover.Lines {
		if !c.InParty(id) {
			found = append(found, fmt.Sprintf("campaign.json has a line about %q, who isn't in party/", id))
		}
	}
	for _, e := range c.Early {
		if e.What == "" || e.Scene < 1 {
			found = append(found, fmt.Sprintf("campaign.json has something to say early that needs both what and a scene from 1: %q", e.What))
		}
	}
	common := c.common()
	for _, k := range c.Known {
		if !strings.Contains(common, game.Bare(k.Name)) {
			found = append(found, fmt.Sprintf("campaign.json lists the place %q, which neither common/ nor party/opening.md mentions, so nobody should know of it yet", k.Name))
		}
	}
	for _, d := range c.docs {
		found = append(found, misplaced(d)...)
	}
	return found
}

// misplaced finds player files that point at the GM's, and files no rule covers.
func misplaced(d Doc) []string {
	switch top, _, _ := strings.Cut(d.Path, "/"); top {
	case "gm":
		return nil
	case "common", "party", "cast":
	default:
		return []string{d.Path + " is outside common/, party/, cast/ and gm/, so only the GM will see it"}
	}
	if path.Base(d.Path) == "gm.md" {
		return nil
	}
	var found []string
	for _, pointer := range []string{"gm/", "gm.md", "story-arcs/"} {
		if strings.Contains(d.Text, pointer) {
			found = append(found, fmt.Sprintf("%s is read by whoever plays, not only the GM, but mentions %q", d.Path, pointer))
		}
	}
	return found
}
