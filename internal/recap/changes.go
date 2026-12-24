package recap

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	// maxChanges is how many choices are looked back on.
	maxChanges = 3
	maxDid     = 110
	maxAfter   = 150
)

const weighing = `A session of a story has just ended. You choose what goes on its last page, which reminds somebody of what the choices in it changed. You are given what they saw, with a number for each moment, and which of those numbers are choices.

Hand in up to three pairs with the changes tool, in the order they happened. Each is a choice and something that came of it:
- The choice mattered, and somebody could well have done otherwise. Prefer what will last: something given up, told, promised, risked or refused.
- What came of it is a later moment that they saw, and it's plain from what you're given that it happened because of the choice. If you have to guess, leave it out. One good pair is better than three thin ones, and it's fine to hand in none.
- Say each in one short, plain sentence, in the past tense, with nothing that wasn't seen. Name people.
- Never say or hint at what else could have happened, what is still to come, whether it was wise, or that anything was missed.`

// Moment is one thing somebody saw, by a number of its own.
type Moment struct {
	N    int
	Text string
	// Choice is whether it's something they, or one of those they were watching,
	// decided to do.
	Choice bool
}

// Session is what one person saw of a session, in order.
type Session struct {
	For     string // the character it's for, or nobody for whoever is watching
	Moments []Moment
}

// Change is a choice and what came of it, each in a sentence and by the number
// of its moment.
type Change struct {
	Choice int    `json:"choice"`
	Did    string `json:"did"`
	Later  int    `json:"later"`
	After  string `json:"after"`
}

type changesArgs struct {
	Changes []Change `json:"changes"`
}

// Changes finds what somebody's choices changed. There may be nothing.
func (w Writer) Changes(ctx context.Context, s Session) ([]Change, error) {
	var changes []Change
	handed := false
	who, whose := "somebody watching everyone, so say who chose", "The choice"
	if s.For != "" {
		who, whose = s.For+", so call them \"you\"", "Their choice"
	}
	tool := seat.NewTool("changes", "Hand in all the pairs at once, or an empty list if there are none.",
		seat.Object(seat.Each("changes", "At most three.",
			seat.Number("choice", "The number of the choice."),
			seat.Text("did", whose+", in under 100 letters."),
			seat.Number("later", "The number of the moment that came of it."),
			seat.Text("after", "What came of it, in under 140 letters."))),
		func(_ context.Context, a changesArgs) (string, error) {
			if err := s.takes(a.Changes); err != nil {
				return "", err
			}
			changes, handed = a.Changes, true
			return "Thank you. That's all.", nil
		})
	ctx, done := context.WithTimeout(ctx, lookBackIn)
	defer done()
	err := w.hand(ctx, weighing, tool, "It's for "+who+".\n\n"+s.String(), func() bool { return handed })
	return changes, err
}

// regret is any talk of what didn't happen.
var regret = regexp.MustCompile(`(?i)\b(would|could|should|might) (have|'ve|not have)\b|\bif (you|they|he|she) had\b|\bfor now\b|\byet\b`)

func (s Session) takes(all []Change) error {
	if len(all) > maxChanges {
		return seat.Refuse("Hand in three at most.")
	}
	for i := range all {
		c := &all[i]
		c.Did, c.After = strings.TrimSpace(c.Did), strings.TrimSpace(c.After)
		choice := slices.IndexFunc(s.Moments, func(m Moment) bool { return m.N == c.Choice })
		later := slices.IndexFunc(s.Moments, func(m Moment) bool { return m.N == c.Later })
		switch {
		case choice < 0 || !s.Moments[choice].Choice:
			return seat.Refuse("%d isn't the number of a choice.", c.Choice)
		case later <= choice:
			return seat.Refuse("What came of %d has to be a later moment, and %d isn't.", c.Choice, c.Later)
		case c.Did == "" || c.After == "" || len([]rune(c.Did)) > maxDid || len([]rune(c.After)) > maxAfter:
			return seat.Refuse("Say each half in one short sentence.")
		case regret.MatchString(c.Did + " " + c.After):
			return seat.Refuse("Say only what happened, not what might have or still may: %q", c.Did+" "+c.After)
		case slices.ContainsFunc(all[:i], func(other Change) bool { return other.Choice == c.Choice || other.Later == c.Later }):
			return seat.Refuse("Two of those are about the same moment.")
		}
	}
	return nil
}

func (s Session) String() string {
	lines := make([]string, 0, len(s.Moments))
	for _, m := range s.Moments {
		choice := ""
		if m.Choice {
			choice = ", a choice"
		}
		lines = append(lines, fmt.Sprintf("[%d%s] %s", m.N, choice, m.Text))
	}
	return "<what-they-saw>\n" + strings.Join(lines, "\n") + "\n</what-they-saw>"
}
