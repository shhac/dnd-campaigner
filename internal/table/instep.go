package table

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/continuity"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file keeps what's on record in step with the story. A GM who tells of a
// door opening, or of somebody leaving, often changes nothing on record, and
// everybody else goes by that.

// maxStory is how much of what has happened the reader is given.
const maxStory = 60

// putRight is how the GM can bring each part of the record up to date.
var putRight = map[string]string{
	continuity.Place:  "Use alter, with how it is now.",
	continuity.People: "Use enter, exit or move. If they've all walked on, move them, and describe where they are now.",
	continuity.Ways:   "Use alter, with opens or shuts.",
	continuity.Time:   "Use pass_time, or put the hour right in what you tell them.",
}

// lag is something for the GM to put right when they next have a turn, unless somebody
// has seen to the place by then.
type lag struct {
	place, line string
	after       int
}

// misleads is whether people would do something they can't by going by this: speak to
// somebody who has gone, or walk through a door that's shut. A bucket that's empty by now
// can wait.
func misleads(l continuity.Lag) bool {
	return l.About == continuity.People || l.About == continuity.Ways
}

// handsOn hands over, once somebody else has read what's asked for anything that
// gives a secret away, and what has happened for anything the record has missed.
// Both are only advice, and are read at once, because everybody is waiting.
func (t *Table) handsOn(ctx context.Context, a handOverArgs) (string, error) {
	if answer, err := gmTool(t, func(now *turn, a handOverArgs) (string, error) {
		_, err := t.nextUp(now, a)
		return "", err
	})(ctx, a); err != nil {
		return answer, err
	}
	var (
		reading    sync.WaitGroup
		slip, late error
	)
	reading.Go(func() { slip = t.vet(ctx, t.asked(a)) })
	reading.Go(func() { late = t.behind(ctx) })
	reading.Wait()
	if slip != nil && late != nil {
		return "", seat.Refuse("%s\n\n%s", slip, late)
	}
	for _, warning := range []error{slip, late} {
		if warning != nil {
			return "", warning
		}
	}
	return gmTool(t, t.handOver)(ctx, a)
}

// behind stops the GM, once in a turn, if what's on record of who is where or how to
// get about has been left behind by the story. The rest keeps until their next turn. It
// doesn't hold the table while it waits.
func (t *Table) behind(ctx context.Context) error {
	if t.Compare == nil {
		return nil
	}
	t.mu.Lock()
	now, s, from := t.turn, t.state(), t.compared
	open := now != nil && now.who == game.GM && !now.over && now.purpose == toPlay && s.Past != game.Telling && !slices.Contains(now.warned, notInStep)
	t.mu.Unlock()
	if !open {
		return nil
	}
	story := t.sinceCompared(from)
	if len(story) == 0 {
		return nil
	}
	lags := t.Compare(ctx, t.onRecord(s), t.linesOf(story))
	t.mu.Lock()
	defer t.mu.Unlock()
	t.compared = len(t.Log.Events())
	t.lagging = nil
	for _, l := range lags {
		line := fmt.Sprintf("- On record, at %q: %s. But then this: “%s”. %s", l.Where, sentence(l.Still), game.Unquoted(l.Words), putRight[l.About]+t.missed(s, l, story))
		t.lagging = append(t.lagging, lag{t.samePlace(l.Where), line, t.compared})
	}
	if !slices.ContainsFunc(lags, misleads) || !now.once(notInStep) {
		return nil
	}
	lines := append([]string{"What everyone goes by no longer fits what has happened, and they're about to act on it:"}, t.lagged()...)
	return seat.Refusal(strings.Join(append(lines, "Put it right, then hand over again. If the record is right as it is, hand over again just as you did."), "\n"))
}

// lagged is what's still to be put right, which the GM is told of only once.
func (t *Table) lagged() []string {
	var lines []string
	for _, l := range t.lagging {
		if !slices.ContainsFunc(t.Log.Events()[l.after:], func(e game.Event) bool {
			return (e.Kind == game.Described || e.Kind == game.Altered) && strings.EqualFold(e.Place, l.place)
		}) {
			lines = append(lines, l.line)
		}
	}
	t.lagging = nil
	return lines
}

const notInStep = "a record that has fallen behind"

// onRecord is what everybody goes by: the hour, what each place is like, who is
// there and where they could walk to.
func (t *Table) onRecord(s game.State) string {
	var lines []string
	if s.Clock > 0 {
		lines = append(lines, "It's "+t.Campaign.Time.Dated(s.Clock)+".")
	}
	for _, place := range occupied(s) {
		there := s.Sights[place].Now()
		if there == "" {
			there = "Not described yet."
		}
		about := fmt.Sprintf("At %q: %s", place, there)
		if ways := s.Sights[place].Ways; len(ways) > 0 {
			about += " From there people can walk to: " + strings.Join(ways, "; ") + "."
		}
		lines = append(lines, about+" Who is there: "+strings.Join(t.bothNames(s.Company(place)), ", ")+".")
	}
	return strings.Join(lines, "\n\n")
}

// bothNames is who people are, with what the party calls them if that's different.
func (t *Table) bothNames(ids []string) []string {
	var all []string
	for _, id := range ids {
		name := t.fullName(id)
		if called := t.name(id); called != name {
			name += " (the party says " + called + ")"
		}
		all = append(all, name)
	}
	return all
}

// missed warns the GM of who didn't see what the record has missed, since they'd be
// told of it by a description that's for everybody.
func (t *Table) missed(s game.State, l continuity.Lag, story []game.Event) string {
	i := slices.IndexFunc(story, func(e game.Event) bool { return seat.Quotes(t.tell(game.GM, e), l.Words) })
	if i < 0 || l.About == continuity.Time {
		return ""
	}
	unaware := slices.DeleteFunc(s.Company(t.samePlace(l.Where)), story[i].Witnessed)
	if len(unaware) == 0 {
		return ""
	}
	return fmt.Sprintf(" But %s didn't see that. What everyone is told mustn't give it away, so put it in known_to for those who did, and leave the record alone if that's all there is to it.", strings.Join(t.names(unaware), ", "))
}

func (t *Table) linesOf(story []game.Event) []string {
	var lines []string
	for _, e := range story {
		lines = append(lines, t.tell(game.GM, e)+" [seen by "+strings.Join(t.fullest(e.SeenBy), ", ")+"]")
	}
	return lines
}

// sinceCompared is what has been done and told in this scene since the record was
// last looked at. Talk is left out, since saying something doesn't make it so.
func (t *Table) sinceCompared(from int) []game.Event {
	var story []game.Event
	told := false
	for _, e := range slices.Backward(t.Log.Events()[from:]) {
		if slices.Contains([]game.Kind{game.Beat, game.Session, game.Prologue}, e.Kind) || len(story) == maxStory {
			break
		}
		if slices.Contains([]game.Kind{game.Narration, game.Action, game.Attempt, game.Roll, game.Move}, e.Kind) {
			story = append(story, e)
			told = told || e.Kind != game.Move
		}
	}
	if !told {
		return nil
	}
	slices.Reverse(story)
	return story
}
