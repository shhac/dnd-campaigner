package web

import (
	"regexp"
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
	Pages     []sheet  `json:"pages"`
}

type check struct {
	Name  string `json:"name"`
	Bonus int    `json:"bonus"`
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
	c, ok := s.Campaign.Character(id)
	if !ok {
		return nil
	}
	mine := &self{}
	for _, name := range c.Sheet.Everything() {
		bonus, _ := c.Sheet.Modifier(name) // every one of these is on the sheet
		mine.Checks = append(mine.Checks, check{name, bonus})
	}
	for _, conflict := range c.Sheet.Conflicts {
		mine.Conflicts = append(mine.Conflicts, conflict.When)
	}
	if owned := s.Gallery.Wardrobe(id); len(owned) > 1 {
		for _, o := range owned {
			mine.Outfits = append(mine.Outfits, outfit(o))
		}
	}
	docs := s.Campaign.ForPlayer(id, game.Replay(s.Events()).Past)
	slices.Reverse(docs) // who they are matters before what everyone knows
	for _, d := range docs {
		if strings.HasSuffix(d.Path, "/sheet.md") {
			mine.Pages = append(mine.Pages, apart(body(d.Text))...)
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

// abilities are the parts of a character sheet that are about what somebody can
// do rather than who they are.
var abilities = []string{"Ability Scores", "Combat Stats", "Skills", "Languages", "Features & Traits", "Spellcasting", "Equipment"}

var (
	fullPoints = regexp.MustCompile(`(\*\*Hit Points\*\* \| )\d+/(\d+)`)
	deathSaves = regexp.MustCompile(`(?m)^\*\*Death Saves\*\*.*\n`)
)

// apart is a character sheet in two pages, who they are first, because that is
// what somebody needs to start playing them. What play changes is left out: the
// page says how they are now.
func apart(text string) []sheet {
	var who, can strings.Builder
	for i, part := range strings.Split("\n"+text, "\n## ") {
		heading, words, _ := strings.Cut(part, "\n")
		switch {
		case i == 0: // which campaign it's for
		case heading == "Basic Information":
			for line := range strings.Lines(words) {
				into := &who
				if strings.HasPrefix(line, "|") {
					into = &can
				}
				into.WriteString(line)
			}
		case slices.Contains(abilities, heading):
			can.WriteString("\n## " + part + "\n")
		default:
			who.WriteString("\n## " + part + "\n")
		}
	}
	skills := deathSaves.ReplaceAllString(fullPoints.ReplaceAllString(can.String(), "${1}${2} at most"), "")
	return []sheet{{"Who you are", strings.TrimSpace(who.String())}, {"What you can do", strings.TrimSpace(skills)}}
}
