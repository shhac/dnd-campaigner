package campaign

import (
	"fmt"
	"path"
	"strings"
)

// NoParty is the problem of a campaign that has no characters yet.
const NoParty = "party/ has nobody to play"

// Problems lists what would stop this campaign being played well, or would let a
// player read something they shouldn't.
func (c *Campaign) Problems() []string {
	var found []string
	for _, p := range []string{"common/world.md", "common/opening.md", "gm/overview.md", "gm/opening.md", "gm/style.md", "gm/story-arcs/UNLOCK.md", "gm/story-arcs/act-1.md"} {
		if d, ok := c.doc(p); !ok || d.Text == "" {
			found = append(found, p+" is missing or empty")
		}
	}
	if len(c.Party) == 0 {
		found = append(found, NoParty)
	}
	answers := map[string]string{}
	for _, m := range c.Party {
		if m.notes.Text == "" {
			found = append(found, "party/"+m.ID+"/gm.md is missing or empty")
		}
		for _, skill := range m.Sheet.unscored {
			found = append(found, fmt.Sprintf("party/%s/sheet.md lists %s without its total bonus, so it would roll as if untrained", m.ID, skill))
		}
		first := fold(m.Name)
		if other, taken := answers[first]; taken {
			found = append(found, fmt.Sprintf("%s and %s are both called %s, so the table couldn't tell them apart", other, m.ID, m.Name))
		}
		answers[first] = m.ID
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
	case "common", "party":
	default:
		return []string{d.Path + " is outside common/, party/ and gm/, so only the GM will see it"}
	}
	if path.Base(d.Path) == "gm.md" {
		return nil
	}
	var found []string
	for _, pointer := range []string{"gm/", "gm.md", "story-arcs/"} {
		if strings.Contains(d.Text, pointer) {
			found = append(found, fmt.Sprintf("%s is read by players but mentions %q", d.Path, pointer))
		}
	}
	return found
}
