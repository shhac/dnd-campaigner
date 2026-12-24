package campaign

import (
	"regexp"
	"slices"
	"strings"
)

// prowess is the parts of a character sheet that are about what somebody can
// do rather than who they are.
var prowess = []string{"Ability Scores", "Combat Stats", "Skills", "Languages", "Features & Traits", "Spellcasting", runsOut, buildsUp, "Equipment"}

const innerConflict = "Inner Conflict"

var (
	fullPoints    = regexp.MustCompile(`(\*\*Hit Points\*\* \| )\d+/(\d+)`)
	whichCampaign = regexp.MustCompile(`(?m)^\*\*Campaign\*\*.*$`)
	deathSaves    = regexp.MustCompile(`(?m)^\*\*Death Saves\*\*.*\n`)
)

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
		case heading == innerConflict:
			is.WriteString("\n## What pulls at you\n" + pulls(words))
		case slices.Contains(prowess, heading):
			does.WriteString("\n## " + part + "\n")
		default:
			is.WriteString("\n## " + part + "\n")
		}
	}
	can = deathSaves.ReplaceAllString(fullPoints.ReplaceAllString(does.String(), "${1}${2} at most"), "")
	return strings.TrimSpace(is.String()), strings.TrimSpace(can)
}

// pulls is somebody's inner conflicts as a person would want to read them: what
// might win, without the numbers it takes.
func pulls(table string) string {
	rows, err := parseConflicts(table)
	if err != nil {
		return table
	}
	told := "\nWhen you can't decide, *Torn* rolls one of these for you. Nobody else sees it.\n\n"
	for _, row := range rows {
		var ends []string
		for _, o := range row.Outcomes {
			ends = append(ends, o.Means)
		}
		told += "- **" + row.When + "**: " + strings.Join(ends, "; or ") + ". " + row.Why + "\n"
	}
	return told
}
