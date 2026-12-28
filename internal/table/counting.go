package table

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/remember"
)

// This file counts how often things have happened. A model says what happened
// in which line, and that's all it's trusted with. Whoever saw the line knows of it, so
// there's no question of who may be told.

const (
	// maxCounting is how long the end of a session waits for a count.
	maxCounting = 45 * time.Second
	// maxReading is how many groups of people are read for at a time.
	maxReading = 3
	// maxRetelling is how many events apart two tellings of one thing can be.
	maxRetelling = 12
)

// tallying is the counting of one scene at a time, while play goes on.
type tallying struct {
	busy, stuck bool
	done        chan func() error
}

// reading is what somebody made of the lines that one group of people saw, and
// who everybody named in it is.
type reading struct {
	people map[string]string
	deeds  []remember.Deed
	failed error
}

// tallyUp starts on the oldest scene that hasn't been counted, if there is one.
func (t *Table) tallyUp() {
	if t.Tallies == nil || t.tallying.busy || t.tallying.stuck {
		return
	}
	scene := t.uncounted()
	if len(scene) == 0 {
		return
	}
	desks := make(chan struct{}, maxReading)
	var work []func() reading
	for _, group := range groups(scene) {
		r := reading{people: t.doers(scene, group)}
		s := remember.Scene{Lines: t.seenBy(scene, group), People: slices.Sorted(maps.Keys(r.people)), Words: t.countedAs(group)}
		work = append(work, func() reading {
			desks <- struct{}{}
			defer func() { <-desks }()
			r.deeds, r.failed = t.Tallies(t.life, s)
			return r
		})
	}
	t.tallying.busy = true
	finished := together(&t.work, work)
	t.work.Go(func() {
		all := <-finished
		t.tallying.done <- func() error { return t.entered(scene, all) }
	})
}

// entered records what was found in a scene, and goes on to the next.
func (t *Table) entered(scene []game.Event, all []reading) error {
	t.tallying.busy = false
	for _, f := range all {
		if f.failed != nil { // it's tried again when another scene is over
			t.tallying.stuck = true
			if t.life.Err() == nil {
				t.Status("what happened couldn't be counted: " + f.failed.Error())
			}
			return nil
		}
	}
	when := t.hours()
	var deeds []game.Event
	for _, f := range all {
		for _, d := range f.deeds {
			i := slices.IndexFunc(scene, func(e game.Event) bool { return e.Seq == d.Line })
			to := make([]string, 0, len(d.To))
			for _, name := range d.To {
				to = append(to, f.people[name])
			}
			deeds = append(deeds, game.Event{Kind: game.Counted, Actor: game.GM, Who: []string{f.people[d.By]}, To: to, Text: d.What, Together: d.Together, Of: d.Line, When: when[d.Line], SeenBy: scene[i].SeenBy})
		}
	}
	for _, e := range deeds {
		if slices.ContainsFunc(deeds, func(o game.Event) bool { return retold(e, o) }) {
			continue
		}
		if _, err := t.write(e); err != nil {
			return err
		}
	}
	if _, err := t.write(game.Event{Kind: game.Counted, Actor: game.GM, Closed: true, Of: scene[len(scene)-1].Seq, SeenBy: withGM(nil)}); err != nil {
		return err
	}
	t.tallyUp()
	return nil
}

// retold is whether one thing that was counted is another over again, found by
// more people a few lines away. Part of a kiss may be whispered.
func retold(e, o game.Event) bool {
	near := max(e.Of-o.Of, o.Of-e.Of) <= maxRetelling
	return near && len(o.SeenBy) > len(e.SeenBy) && everyoneSaw(o, e.SeenBy) &&
		e.Text == o.Text && e.Who[0] == o.Who[0] && slices.Equal(slices.Sorted(slices.Values(e.To)), slices.Sorted(slices.Values(o.To)))
}

// uncounted is the oldest scene that's over and hasn't been counted.
func (t *Table) uncounted() []game.Event {
	events := t.Log.Events()
	rest := events[min(t.state().Counted, len(events)):]
	i := slices.IndexFunc(rest, func(e game.Event) bool { return e.Kind == game.Beat })
	return rest[:i+1]
}

// happens is whether something could be counted, or remembered.
func happens(e game.Event) bool {
	return e.Played() || e.Walked()
}

// groups is every set of people who saw something that nobody else did. Each has
// a reading of its own, so that nothing said of what they saw can come from what
// they didn't.
func groups(scene []game.Event) [][]string {
	var all [][]string
	for _, e := range scene {
		group := slices.Sorted(slices.Values(e.SeenBy))
		if happens(e) && e.Actor != game.GM && !slices.ContainsFunc(all, func(g []string) bool { return slices.Equal(g, group) }) {
			all = append(all, group)
		}
	}
	return all
}

// seenBy is what everyone in a group saw. What others saw as well is counted
// with them, and has no number here.
func (t *Table) seenBy(scene []game.Event, group []string) []remember.Line {
	var lines []remember.Line
	for _, e := range scene {
		if !happens(e) || strings.TrimSpace(e.Text) == "" || !everyoneSaw(e, group) {
			continue
		}
		if slices.ContainsFunc(group, func(id string) bool { return slices.Contains(e.Unseen, id) }) {
			e.Text = game.Blindly(e.Text)
		}
		line := remember.Line{Text: e.Text}
		if e.Actor != game.GM {
			line.Text = t.name(e.Actor) + ": " + e.Text
		} else if len(e.SeenBy) == 2 {
			line.Text = "(To " + strings.Join(t.names(e.Others()), "") + ") " + e.Text
		}
		if len(e.SeenBy) == len(group) {
			line.N = e.Seq
		}
		lines = append(lines, line)
	}
	return lines
}

// doers is everyone who saw what a group did, or whom they all saw do something,
// by what the party calls them.
func (t *Table) doers(scene []game.Event, group []string) map[string]string {
	all := map[string]string{}
	for _, id := range group {
		if id != game.GM {
			all[t.name(id)] = id
		}
	}
	for _, e := range scene {
		if happens(e) && e.Actor != game.GM && everyoneSaw(e, group) {
			all[t.name(e.Actor)] = e.Actor
		}
	}
	return all
}

func everyoneSaw(e game.Event, group []string) bool {
	return !slices.ContainsFunc(group, func(id string) bool { return !e.Witnessed(id) })
}

// countedAs is what things have been counted as so far, where a whole group knows
// of it. Even a word for something can give it away.
func (t *Table) countedAs(group []string) []string {
	all := slices.Clone(remember.Common)
	for _, e := range t.Log.Events() {
		if e.Kind == game.Counted && !e.Closed && everyoneSaw(e, group) && !slices.Contains(all, e.Text) {
			all = append(all, e.Text)
		}
	}
	return all
}

// hours is what the time was at each event.
func (t *Table) hours() map[int]int {
	all, s := map[int]int{}, game.Begin()
	for _, e := range t.Log.Events() {
		all[e.Seq] = s.Clock
		s.Apply(e)
	}
	return all
}

// tellCounted says that something has happened again, to whoever saw it. A first
// time they'll remember well enough.
func (t *Table) tellCounted(to string, e game.Event) string {
	if to == game.GM || e.Closed {
		return ""
	}
	events := t.Log.Events()
	if slices.ContainsFunc(events[e.Seq:], func(later game.Event) bool {
		return later.Kind == game.Counted && later.Witnessed(to) && !later.Closed && later.Text == e.Text && slices.Equal(later.For(to).Who, e.Who) && slices.Equal(later.For(to).To, e.To)
	}) {
		return "" // it's said once, of the last of them
	}
	known := game.Replay(game.Witnessed(events[:e.Seq], to))
	about := e.Who[0]
	if about == to && len(e.To) > 0 {
		about = e.To[0]
	}
	for _, again := range known.Between(to, about) {
		if again.Is(e) && again.Times > 1 {
			return "[Keeping count: " + again.Says(t.calls(to)) + " so far.]"
		}
	}
	return ""
}

// settleUp waits a little for whatever is still being counted.
func (t *Table) settleUp(ctx context.Context) error {
	late := time.After(maxCounting)
	for t.tallying.busy {
		select {
		case enter := <-t.tallying.done:
			if err := enter(); err != nil {
				return err
			}
		case <-late:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}
