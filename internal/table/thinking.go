package table

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/remember"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file lets people think back, for whatever nobody thought to keep count of.
// A model finds the lines, among only what that person has seen, and code counts
// them.

const (
	// maxSearched is how many letters of what they've seen somebody thinks back over.
	maxSearched = 400_000
	maxQuestion = 200
	// maxRecalled is how many of the times they're shown. All of them are counted.
	maxRecalled = 8
	recalledFor = 160
)

type thinkArgs struct {
	Of string `json:"of"`
}

func (t *Table) thinkTools(id string) []seat.Tool {
	if t.Search == nil {
		return nil
	}
	return []seat.Tool{seat.NewTool("think_back", "Call something to mind from everything you've seen and heard, however long ago, such as how often it has happened. You're told how many times, and when. It takes a moment, so do it only when the answer would change what you say or do. Once a turn.",
		seat.Object(seat.Brief("of", maxQuestion, "What you're trying to remember, as a question that names people, such as: How many times has my brother changed the subject when I asked about the money?")),
		func(ctx context.Context, a thinkArgs) (string, error) { return t.thinkBack(ctx, id, a) })}
}

// thinkBack doesn't hold the table while somebody thinks.
func (t *Table) thinkBack(ctx context.Context, id string, a thinkArgs) (string, error) {
	var lines []remember.Line
	if _, err := during(t, id, wondering, func(now *turn, a thinkArgs) (string, error) {
		if err := needs(a.Of); err != nil {
			return "", err
		}
		if tooLong(a.Of, maxQuestion) {
			return "", seat.Refuse("Ask yourself one thing, in a sentence.")
		}
		if now.thought {
			return "", seat.Refuse("You've thought back once already. Get on with your turn.")
		}
		now.thought = true
		lines = t.memories(id)
		return "", nil
	})(ctx, a); err != nil {
		return "", err
	}
	times, err := t.Search(ctx, a.Of, lines)
	if err != nil {
		return "", seat.Refuse("It won't come to you just now. Go on without it.")
	}
	if len(times) == 0 {
		return "Nothing like that comes to mind, in all you've seen and heard.", nil
	}
	return t.recalled(times, lines), nil
}

// memories is all that somebody has seen, or as much of the latest as can be
// gone through.
func (t *Table) memories(id string) []remember.Line {
	return t.lines(id, 0, func(game.Event) bool { return true })
}

// lines is what somebody has seen since an event, the oldest first, if it's wanted.
func (t *Table) lines(id string, since int, wanted func(game.Event) bool) []remember.Line {
	var lines []remember.Line
	size := 0
	for _, e := range slices.Backward(game.Witnessed(t.Log.Events()[since:], id)) {
		if !happens(e) || !wanted(e) {
			continue
		}
		text := t.tell(id, e)
		if text == "" {
			continue
		}
		if size += len(text); size > maxSearched {
			break
		}
		lines = append(lines, remember.Line{N: e.Seq, Text: text})
	}
	slices.Reverse(lines)
	return lines
}

func (t *Table) recalled(times []int, lines []remember.Line) string {
	hours, now := t.hours(), t.state().Clock
	told := []string{fmt.Sprintf("That comes to mind %s:", game.Often(len(times)))}
	for _, n := range times[max(0, len(times)-maxRecalled):] {
		i := slices.IndexFunc(lines, func(l remember.Line) bool { return l.N == n })
		when := "Just now"
		if at := hours[n]; cmp.Or(at, now) < now {
			when = capital(game.Span(now-at)) + " ago"
		}
		told = append(told, "- "+when+": "+clipped(lines[i].Text, recalledFor))
	}
	return strings.Join(told, "\n")
}

func clipped(text string, most int) string {
	letters := []rune(strings.Join(strings.Fields(text), " "))
	if len(letters) <= most {
		return string(letters)
	}
	return string(letters[:most]) + "…"
}
