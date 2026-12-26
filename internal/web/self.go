package web

import (
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// self is what somebody has in front of them to play a character. It is theirs
// alone, so only a page that looks through their eyes is sent it.
type self struct {
	Checks    []check  `json:"checks"`
	Conflicts []string `json:"conflicts"`
	Outfits   []outfit `json:"outfits,omitempty"` // their usual one first, if they have more than that
	Cures     []cure   `json:"cures,omitempty"`
	Pages     []sheet  `json:"pages"`
}

type check struct {
	Name  string `json:"name"`
	Bonus int    `json:"bonus"`
}

// cure is something they can heal with. Uses is what it takes, if that's counted
// by a name of its own, and Self whether it helps only them.
type cure struct {
	Name string `json:"name"`
	Uses string `json:"uses,omitempty"`
	Self bool   `json:"self,omitempty"`
}

type outfit struct {
	Look    string `json:"look"`
	For     string `json:"for"`
	Clothes string `json:"clothes"`
}

type sheet struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

func (s *Server) selfOf(id string) *self {
	now := game.Replay(s.Events())
	grown := s.Campaign.Grown(now)
	c, ok := grown.Character(id)
	if !ok {
		return nil
	}
	mine, past := &self{}, now.Past
	var gained []string
	for _, h := range now.Bodies[id].Conditions {
		if slices.Contains(h.KnownTo, id) { // they may have something without knowing it
			gained = append(gained, h.Skills...)
		}
	}
	for _, name := range c.Sheet.Everything() {
		attack := slices.ContainsFunc(c.Sheet.Attacks, func(a campaign.Attack) bool { return strings.EqualFold(a.Name, name) })
		if attack && past == game.Telling {
			continue // their sheet is who they are later, and what they can do then would give it away
		}
		bonus, _ := c.Bonus(name, gained) // every one of these is on the sheet
		mine.Checks = append(mine.Checks, check{name, bonus})
	}
	for _, one := range c.Sheet.Cures {
		if past != game.Telling { // for the same reason
			mine.Cures = append(mine.Cures, cure{one.Name, one.Uses, one.Self})
		}
	}
	for _, conflict := range c.Sheet.Conflicts {
		mine.Conflicts = append(mine.Conflicts, conflict.When)
	}
	if owned := s.Gallery.Wardrobe(id); len(owned) > 1 {
		for _, o := range owned {
			mine.Outfits = append(mine.Outfits, outfit(o))
		}
	}
	docs := grown.ForPlayer(id, past)
	slices.Reverse(docs) // who they are matters before what everyone knows
	for _, d := range docs {
		if strings.HasSuffix(d.Path, "/sheet.md") {
			who, can := campaign.Apart(body(d.Text))
			mine.Pages = append(mine.Pages, sheet{"Who you are", who}, sheet{"What you can do", can})
			continue
		}
		mine.Pages = append(mine.Pages, sheet{titled(d), body(d.Text)})
	}
	return mine
}

// titled is a page's own heading.
func titled(d campaign.Doc) string {
	heading, _, _ := strings.Cut(strings.TrimPrefix(d.Text, "# "), "\n")
	return strings.TrimSpace(heading)
}
