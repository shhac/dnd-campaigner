// Package remember has a model read what some people saw, to find what's worth
// counting in it or whatever somebody is trying to call to mind. It only ever
// points at lines. Code counts them, and knows who saw each.
package remember

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	countIn  = 2 * time.Minute
	searchIn = 45 * time.Second
	// maxDeeds is how many can come of one reading, and maxWhat how long each is.
	maxDeeds = 8
	maxWhat  = 40
)

// Common are words for deeds that every game may as well share, so that one
// thing isn't counted under two names.
var Common = []string{"kissed", "slept with", "held hands with", "embraced", "comforted", "confided in", "apologised to", "forgave", "fell out with", "lied to", "threatened", "struck", "protected", "saved the life of", "healed", "gave a present to", "stole from", "wept", "sang", "got drunk"}

const counting = `You keep count for a story. The people in it need to know how often things have happened, because a second kiss isn't like a first, and somebody who has been let down three times isn't surprised by a fourth.

You are given what some people saw. Lines with a number can be counted. The others are only there to make sense of them. Hand in, with the deeds tool, the few things done there that somebody would remember having done, or having had done to them, and for which it matters whether it's the first time or the tenth.

- Most scenes have one or two, and many have none. Leave out ordinary talk, small gestures, comings and goings, and whatever is only planned, offered, remembered or joked about. Leave out promises too, which are kept count of elsewhere.
- It has to happen in that line, plainly, in front of everyone there. Never say that something was a lie, a trick or a secret unless it was said out loud that it was.
- One thing told over several lines is one deed. Give the line where it happens.
- Say what it was in the past tense, in as few words as will do, so that it reads properly between two names: "kissed", "slept with", "shouted at". Name nobody in it. It has to be a kind of thing that could happen again, on another day and between other people: "broke something of", not "cracked a blue teapot".
- If it's one of the things that are counted already, use exactly those words. Only make up new ones for something else.`

const searching = `Somebody in a story is trying to remember something. You are given their question, and everything they have seen and heard, in numbered lines. Hand in the numbers of the lines that answer it with the found tool.

- If they ask how often something happened, give one line for each time it did, where it happens, however it was worded. One occasion told over several lines is one line. Something only talked about, planned or remembered isn't a time that it happened.
- If they ask anything else, give the few lines that tell them.
- If nothing there answers it, hand in an empty list. Never give the nearest thing instead.`

// Line is something that was seen. One without a number is only there to be read.
type Line struct {
	N    int
	Text string
}

// Scene is what everyone in one group of people saw.
type Scene struct {
	Lines  []Line
	People []string // whoever could have done something, or had it done to them
	Words  []string // what's counted already
}

// Deed is something done in a line.
type Deed struct {
	Line     int      `json:"line"`
	By       string   `json:"by"`
	To       []string `json:"to"`
	What     string   `json:"what"`
	Together bool     `json:"together"`
}

// Reader asks a model, afresh each time.
type Reader struct {
	Opener seat.Opener
	Model  seat.Model
}

type (
	deedsArgs struct {
		Deeds []Deed `json:"deeds"`
	}
	foundArgs struct {
		Lines []int `json:"lines"`
	}
)

// capital is a sign of a name, even of somebody the reader wasn't told of.
var capital = regexp.MustCompile(`\p{Lu}`)

const thanks = "Thank you. That's all."

// Deeds finds what's worth counting. There may be nothing.
func (r Reader) Deeds(ctx context.Context, s Scene) ([]Deed, error) {
	var deeds []Deed
	tool := seat.NewTool("deeds", "Hand in all of them at once, or an empty list if there are none.",
		seat.Object(seat.Each("deeds", fmt.Sprintf("At most %d.", maxDeeds),
			seat.Number("line", "The number of the line where it happens."),
			seat.Text("by", "Who did it, by exactly one of these names: "+strings.Join(s.People, "; ")+"."),
			seat.List("to", "Whom they did it to or with, by the same names. An empty list if nobody."),
			seat.Text("what", "What they did, in a few words, naming nobody, in small letters."),
			seat.Flag("together", "true if they did it with each other, so that either could be said to have done it, as with a kiss that both wanted."))),
		func(_ context.Context, a deedsArgs) (string, error) {
			if err := s.takes(a.Deeds); err != nil {
				return "", err
			}
			deeds = a.Deeds
			return thanks, nil
		})
	ctx, done := context.WithTimeout(ctx, countIn)
	defer done()
	err := seat.Once(ctx, r.Opener, r.Model, counting, "Counted already: "+strings.Join(s.Words, "; ")+"\n\n"+shown(s.Lines), tool)
	return deeds, err
}

// takes refuses what couldn't be counted.
func (s Scene) takes(all []Deed) error {
	if len(all) > maxDeeds {
		return seat.Refuse("Hand in the %d that matter most.", maxDeeds)
	}
	for i := range all {
		d := &all[i]
		d.What = strings.Trim(strings.TrimSpace(d.What), ".")
		if d.Line == 0 || !slices.ContainsFunc(s.Lines, func(l Line) bool { return l.N == d.Line }) {
			return seat.Refuse("%d isn't the number of a line.", d.Line)
		}
		for _, name := range append([]string{d.By}, d.To...) {
			if !slices.Contains(s.People, name) {
				return seat.Refuse("%q isn't one of the names. They are: %s.", name, strings.Join(s.People, "; "))
			}
		}
		if slices.Contains(d.To, d.By) {
			return seat.Refuse("Nobody does something to themselves. Leave %s out of to.", d.By)
		}
		if d.What == "" || len([]rune(d.What)) > maxWhat || capital.MatchString(d.What) || campaign.Named(d.What, s.People...) {
			return seat.Refuse("Say what was done in a few words that name nobody: %q won't do.", d.What)
		}
	}
	return nil
}

// Search finds the lines that answer a question.
func (r Reader) Search(ctx context.Context, question string, lines []Line) ([]int, error) {
	var found []int
	tool := seat.NewTool("found", "Hand in every line that answers it, or an empty list.",
		seat.Object(seat.Field{Name: "lines", Type: map[string]any{"type": "array", "description": "Their numbers.", "items": map[string]any{"type": "integer"}}}),
		func(_ context.Context, a foundArgs) (string, error) {
			for _, n := range a.Lines {
				if !slices.ContainsFunc(lines, func(l Line) bool { return l.N == n }) {
					return "", seat.Refuse("%d isn't the number of a line.", n)
				}
			}
			slices.Sort(a.Lines)
			found = slices.Compact(a.Lines)
			return thanks, nil
		})
	ctx, done := context.WithTimeout(ctx, searchIn)
	defer done()
	err := seat.Once(ctx, r.Opener, r.Model, searching, shown(lines)+"\n\nWhat they're trying to remember: "+question, tool)
	return found, err
}

func shown(lines []Line) string {
	all := make([]string, 0, len(lines))
	for _, l := range lines {
		if l.N == 0 {
			all = append(all, l.Text)
			continue
		}
		all = append(all, fmt.Sprintf("[%d] %s", l.N, l.Text))
	}
	return "<what-they-saw>\n" + strings.Join(all, "\n") + "\n</what-they-saw>"
}
