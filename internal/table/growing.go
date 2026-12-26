package table

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has the party go up a level. The GM says when they've come through
// something that earns it, no oftener than every other session, and code and the
// tutor work out what each could become. Whoever plays them chooses.

const (
	// between is how many sessions there are, at least, from one level to the next.
	between = 2
	// longSince is how many there can be before the GM has to have a reason.
	longSince = 3

	maxCameThrough = 160
	maxWhyGrow     = 300
)

type milestoneArgs struct {
	CameThrough string `json:"came_through"`
}

// earned is whether the party could go up a level at the end of this session.
func (t *Table) earned() bool {
	s := t.state()
	return s.SinceMilestone()+1 >= between && slices.ContainsFunc(s.Present(), t.canGrow)
}

func (t *Table) canGrow(id string) bool {
	c, ok := t.Campaign.Character(id)
	if !ok {
		return false
	}
	_, err := c.Next()
	return err == nil
}

// onMilestones is what the GM is told of levels when a session is over.
func (t *Table) onMilestones() string {
	if !t.earned() {
		return ""
	}
	since := t.state().SinceMilestone() + 1
	when := fmt.Sprintf("The party last went up a level %d sessions ago. If they've come through something that will stay with them, whether it went well or cost them, use milestone before you write your note.", since)
	if t.state().Milestone == nil {
		when = fmt.Sprintf("The party has played %d sessions without going up a level. If they've come through something that will stay with them, whether it went well or cost them, use milestone before you write your note.", since)
	}
	if since >= longSince {
		when += " It's about time, so leave it only if they truly got nowhere."
	}
	return "\n\n" + when
}

func (t *Table) milestoneTool() seat.Tool {
	return seat.NewTool("milestone", "Only once the session is over, and when you're told that they could: everyone in the party goes up a level for what they've come through together. They're told what you say it was.",
		seat.Object(seat.Brief("came_through", maxCameThrough, "What they came through, in one plain sentence that begins \"You\", such as: You got everybody out of the mill before the roof went. It says only what all of them know.")),
		vetted(t, t.cameThrough, during(t, game.GM, wondering, func(now *turn, a milestoneArgs) (string, error) {
			text := strings.TrimSpace(a.CameThrough)
			switch {
			case !now.closing():
				return "", seat.Refuse("That's for when the session is over.")
			case t.growing():
				return "", seat.Refuse("You've said so already. Write your note.")
			case !t.earned():
				return "", seat.Refuse("It's too soon since the last one. Write your note.")
			case needs(text) != nil:
				return "", needs(text)
			case tooLong(text, maxCameThrough):
				return "", seat.Refuse("Say it in one sentence of up to %d letters.", maxCameThrough)
			}
			return t.record(game.Event{Kind: game.Reached, Text: text, SeenBy: withGM(t.state().Present())}, "They all go up a level. Now write your note.")
		})))
}

func (t *Table) cameThrough(a milestoneArgs) []passage {
	return []passage{{text: a.CameThrough, to: t.state().Present(), after: true}}
}

// growing is whether there's a milestone in the session that is ending now.
func (t *Table) growing() bool {
	s := t.state()
	return s.Milestone != nil && s.SinceMilestone() < 0
}

// unoffered is whoever has yet to be told what they could become.
func (t *Table) unoffered() []string {
	s := t.state()
	if !t.growing() {
		return nil
	}
	return slices.DeleteFunc(s.Present(), func(id string) bool {
		_, told := s.Milestone.Ways[id]
		return told || !t.canGrow(id)
	})
}

type offer struct {
	who  string
	ways []game.Way
	// plain is why there's nothing of their class's own in it, if there isn't.
	plain error
}

// teach starts working out what each of the party could become. That takes about
// as long as writing a journal, and goes on meanwhile.
func (t *Table) teach(ctx context.Context) <-chan []offer {
	var work []func() offer
	for _, id := range t.unoffered() {
		c, _ := t.Campaign.Character(id)
		work = append(work, func() offer { return t.waysFor(ctx, c) })
	}
	return together(&t.work, work)
}

// together does several things at once in the background, for whoever waits for
// them, and hands back what came of them all, in order.
func together[T any](by *sync.WaitGroup, work []func() T) <-chan []T {
	all, done := make([]T, len(work)), make(chan []T, 1)
	var working sync.WaitGroup
	for i, do := range work {
		working.Go(func() { all[i] = do() })
	}
	by.Go(func() {
		working.Wait()
		done <- all
	})
	return done
}

// waysFor never comes to nothing: without a tutor, what the rules give everybody
// is enough for a level.
func (t *Table) waysFor(ctx context.Context, c campaign.Character) offer {
	next, _ := c.Next()
	if t.Tutor == nil {
		return offer{who: c.ID, ways: c.Plainly(next)}
	}
	ways, err := t.Tutor(ctx, c, next)
	if err != nil {
		return offer{who: c.ID, ways: c.Plainly(next), plain: err}
	}
	return offer{who: c.ID, ways: ways}
}

// grow has each of the party become something. People go first: they have been
// waiting, and what anybody becomes makes no difference to the others.
func (t *Table) grow(ctx context.Context, offers []offer) error {
	for _, o := range offers {
		if ctx.Err() != nil {
			return ctx.Err() // what was worked out may have been cut short
		}
		if o.plain != nil {
			t.Status(t.name(o.who) + " goes up a level without anything of their class's own: " + o.plain.Error())
		}
		if _, err := t.write(game.Event{Kind: game.Offered, Actor: o.who, Choices: o.ways, SeenBy: []string{o.who}}); err != nil {
			return err
		}
	}
	if !t.growing() {
		return nil
	}
	who := t.state().Present()
	people := t.sitting(who)
	for _, id := range append(people, except(who, people)...) {
		if err := t.becomes(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// becomes has somebody go up their level, choosing how if there's a choice.
func (t *Table) becomes(ctx context.Context, id string) error {
	ways := t.state().Milestone.Ways[id]
	if len(ways) == 0 {
		return nil
	}
	if len(ways) > 1 {
		if _, err := t.next(ctx, &turn{who: id, purpose: toGrow}, t.choosing(id, ways), "Choose with grow."); err != nil {
			return err
		}
	}
	if len(t.state().Milestone.Ways[id]) == 0 {
		return nil
	}
	_, err := t.write(grew(id, ways[0], "")) // whoever offered them put the likeliest first
	return err
}

func grew(id string, w game.Way, why string) game.Event {
	return game.Event{Kind: game.Grew, Actor: id, Name: w.Name, Text: why, Growth: &w.Growth, SeenBy: []string{id}}
}

// choosing is what a model is told of what its character could become.
func (t *Table) choosing(id string, ways []game.Way) string {
	c, _ := t.Campaign.Character(id)
	lines := []string{t.state().Milestone.Text, fmt.Sprintf("You're going up to level %d, and this is how you could have grown:", ways[0].Growth.Level)}
	for _, w := range ways {
		grown, _ := c.Grow(w.Growth)
		var brings []string
		for _, d := range c.Differences(grown) {
			brings = append(brings, strings.TrimSpace(d.What+" "+d.From)+" to "+d.To)
		}
		for _, g := range w.Growth.Gains {
			brings = append(brings, g.Name+": "+g.Text)
		}
		lines = append(lines, "- "+w.Name+". "+strings.Join(brings, "; "))
	}
	lines = append(lines, "Choose with grow, by what you've been through and what you want, and not by what would be cleverest.")
	return strings.Join(lines, "\n") + t.lessons(id)
}

type growArgs struct {
	Way string `json:"way"`
	Why string `json:"why"`
}

func (t *Table) growTool(id string) seat.Tool {
	return seat.NewTool("grow", "Only when you're told that you're going up a level: choose how you've grown.",
		seat.Object(seat.Text("way", "The name of the one you choose."),
			seat.Maybe(seat.Brief("why", maxWhyGrow, "What in your story led to it, in a sentence, as you'd put it yourself. Nobody else hears it."))),
		during(t, id, recording, func(now *turn, a growArgs) (string, error) {
			if now.purpose != toGrow {
				return "", seat.Refuse("You aren't going up a level just now.")
			}
			ways := t.state().Milestone.Ways[id]
			i := slices.IndexFunc(ways, func(w game.Way) bool { return strings.EqualFold(w.Name, strings.TrimSpace(a.Way)) })
			why := strings.TrimSpace(a.Why)
			switch {
			case len(ways) == 0:
				return "", seat.Refuse("You've chosen already.")
			case i < 0:
				return "", seat.Refuse("Choose one of these by its name: %s.", wayNames(ways))
			case tooLong(why, maxWhyGrow):
				return "", seat.Refuse("Say why in a sentence.")
			}
			return t.record(grew(id, ways[i], why), "That's what you've become.")
		}))
}

func wayNames(ways []game.Way) string {
	names := make([]string, len(ways))
	for i, w := range ways {
		names[i] = w.Name
	}
	return strings.Join(names, "; ")
}

const (
	maxLesson  = 180
	manyLately = 6
)

func lessonField() seat.Field {
	return seat.Maybe(seat.Brief("learnt", maxLesson, "One thing that today taught you, which you'd act on from now on, in a sentence, such as: People who ask twice already know. It can be wrong. You'll be reminded of it. Leave it out if nothing did."))
}

// lessons is what somebody has taken to heart, lately.
func (t *Table) lessons(id string) string {
	all := t.state().Lessons[id]
	if len(all) == 0 {
		return ""
	}
	return "\n\nWhat you've learnt, as you see it: " + strings.Join(all[max(0, len(all)-manyLately):], " / ")
}
