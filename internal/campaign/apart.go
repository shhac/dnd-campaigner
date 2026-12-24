package campaign

import (
	"regexp"
	"slices"
	"strings"
)

// prowess is the parts of a character sheet that are about what somebody can
// do rather than who they are.
var prowess = []string{"Ability Scores", "Combat Stats", "Skills", "Languages", "Features & Traits", "Spellcasting", runsOut, buildsUp, "Equipment"}

var (
	fullPoints    = regexp.MustCompile(`(\*\*Hit Points\*\* \| )\d+/(\d+)`)
	whichCampaign = regexp.MustCompile(`(?m)^\*\*Campaign\*\*.*$`)
	deathSaves    = regexp.MustCompile(`(?m)^\*\*Death Saves\*\*.*\n`)
)

// holding is how hard a secret is for an AI to tell. A person decides for
// themselves.
var holding = regexp.MustCompile(`(?m)^- \*\*Hold\*\*: \d+\n?`)

// Apart is a character sheet in two halves: who somebody is, and what they can
// do. What play changes is left out, because a sheet has only how they began.
func Apart(sheet string) (who, can string) {
	var is, does strings.Builder
	for i, part := range strings.Split("\n"+sheet, "\n## ") {
		heading, words, _ := strings.Cut(part, "\n")
		switch {
		case i == 0:
			is.WriteString(whichCampaign.ReplaceAllString(part, ""))
		case heading == "Basic Information":
			for line := range strings.Lines(words) {
				into := &is
				if strings.HasPrefix(line, "|") {
					into = &does
				}
				into.WriteString(line)
			}
		case slices.Contains(prowess, heading):
			does.WriteString("\n## " + part + "\n")
		default:
			is.WriteString("\n## " + holding.ReplaceAllString(part, "") + "\n")
		}
	}
	can = deathSaves.ReplaceAllString(fullPoints.ReplaceAllString(does.String(), "${1}${2} at most"), "")
	return strings.TrimSpace(is.String()), strings.TrimSpace(can)
}
