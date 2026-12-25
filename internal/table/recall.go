package table

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/recap"
)

// This file reminds whoever is watching of what happened last time. Each of the
// party has a reminder of their own, made from what they witnessed and nothing
// else, so that nobody's gives away what only another knows. The models that play
// them aren't told of it: they have the story itself.

// watching stands for whoever looks on without being anybody.
const watching = ""

// reminder is what one person is shown.
type reminder struct {
	who   string
	pages []recap.Page
	ids   map[string]string // people, by what the reminder calls them
}

// gather opens everyone's seats, and has them reminded of last time meanwhile.
func (t *Table) gather(ctx context.Context) error {
	reminders := make(chan []reminder, 1)
	go func() { reminders <- t.recall(ctx) }()
	seated := t.sit()
	all := <-reminders
	if seated != nil {
		return seated
	}
	return t.remember(all)
}

// recall reminds everyone of the last session, once, as the next one opens.
func (t *Table) recall(ctx context.Context) []reminder {
	last := t.lastSession()
	if t.Recap == nil || last == nil {
		return nil
	}
	who := append(t.state().Present(), watching)
	all := make([]reminder, len(who))
	var writing sync.WaitGroup
	for i, id := range who {
		writing.Go(func() { all[i] = t.remind(ctx, id, last) })
	}
	writing.Wait()
	return slices.DeleteFunc(all, func(r reminder) bool { return len(r.pages) == 0 })
}

// lastSession is everything that happened in the session before this one, if
// this one has only just opened.
func (t *Table) lastSession() []game.Event {
	events := t.Log.Events()
	var opened []int
	for i, e := range events {
		if e.Kind == game.Session && !e.Closed {
			opened = append(opened, i)
		}
	}
	if len(opened) < 2 {
		return nil
	}
	began, now := opened[len(opened)-2], opened[len(opened)-1]
	if slices.ContainsFunc(events[now+1:], func(e game.Event) bool { return e.Kind != game.Sorted }) {
		return nil // it was stopped, and is only going on
	}
	return events[began:now]
}

func (t *Table) remind(ctx context.Context, who string, last []game.Event) reminder {
	r := reminder{who: who, ids: map[string]string{}}
	story := recap.Story{Now: t.outstandingFor(who)}
	if who != watching {
		story.For = t.fullName(who)
	}
	for _, e := range t.Log.Events() {
		if e.Kind == game.Recap && t.recalls(who, e) {
			story.Before = append(story.Before, e.Text)
		}
	}
	s := game.Replay(t.Log.Events()[:last[0].Seq-1])
	for _, e := range last {
		s.Apply(e)
		if !t.took(who, e) {
			continue
		}
		if line := t.tell(who, e); line != "" {
			story.Lately = append(story.Lately, line)
		}
		t.recognise(&r, &story, e, s)
	}
	if len(story.Lately) == 0 || len(story.Places) == 0 {
		return r
	}
	story.Lately = []string{recent(story.Lately)}
	pages, err := t.Recap(ctx, story)
	if err != nil {
		if ctx.Err() == nil {
			t.Status("nobody could be reminded of last time: " + err.Error())
		}
		return r
	}
	r.pages = pages
	return r
}

// took is whether somebody perceived something worth telling again. Whoever is
// watching has seen what any of the party has.
func (t *Table) took(who string, e game.Event) bool {
	switch e.Kind {
	case game.Narration, game.Speech, game.Action, game.Attempt, game.Move, game.Time, game.Hand, game.Hurt, game.Dying, game.Wounded, game.Rest, game.Prologue, game.Introduced:
	default:
		return false
	}
	if who == watching {
		return slices.ContainsFunc(e.SeenBy, t.Campaign.InParty)
	}
	return e.Witnessed(who)
}

// recognise notes where something happened and who was seen to do it, by what
// this person calls them.
func (t *Table) recognise(r *reminder, story *recap.Story, e game.Event, s game.State) {
	for _, id := range slices.Concat([]string{e.Actor, r.who}, e.SeenBy) {
		if place, ok := s.Where(id); ok {
			if !slices.Contains(story.Places, place) {
				story.Places = append(story.Places, place)
			}
			break
		}
	}
	if e.Actor == "" || e.Actor == game.GM {
		return
	}
	name := t.name(e.Actor)
	if game.Outside(e.Actor) {
		name = t.namesTo(r.who, []string{e.Actor})[0]
	}
	if _, known := r.ids[name]; !known {
		r.ids[name] = e.Actor
		story.People = append(story.People, name)
	}
}

// outstandingFor is what somebody is trying to do, and what they know is coming.
func (t *Table) outstandingFor(who string) []string {
	s := t.state()
	about := []string{who}
	if who == watching {
		about = s.Present()
	}
	var lines []string
	for _, id := range about {
		if what := s.Aims[id].What; what != "" && !slices.Contains(lines, what) {
			lines = append(lines, what)
		}
	}
	for _, p := range s.Promises {
		if p.How == "" && slices.ContainsFunc(about, p.Between) && slices.ContainsFunc(about, func(id string) bool { return slices.Contains(p.Heard, id) }) {
			lines = append(lines, fmt.Sprintf("%s promised %s: “%s”", t.namesTo(who, []string{p.From})[0], strings.Join(t.namesTo(who, p.To), " and "), p.Words))
		}
	}
	for _, d := range s.Deadlines {
		if slices.ContainsFunc(d.Known, func(id string) bool { return slices.Contains(about, id) }) {
			lines = append(lines, d.What+", by "+t.Campaign.Time.Say(d.Due))
		}
	}
	return lines
}

// recalls is whether a page of a reminder was this person's.
func (t *Table) recalls(who string, e game.Event) bool {
	if who == watching {
		return !slices.ContainsFunc(e.SeenBy, t.Campaign.InParty)
	}
	return e.Witnessed(who)
}

// remember records the reminders, each for whoever it's for. The last page is
// about now, so it's shown wherever they are.
func (t *Table) remember(all []reminder) error {
	for _, r := range all {
		seen := []string{r.who}
		if r.who == watching {
			seen = withGM(nil)
		}
		for i, p := range r.pages {
			e := game.Event{Kind: game.Recap, Text: strings.TrimSpace(p.Text), Place: p.Place, SeenBy: seen}
			for _, name := range p.Who {
				e.Who = append(e.Who, r.ids[name])
			}
			if i == len(r.pages)-1 && r.who != watching {
				e.Place, e.Who = "", nil
			}
			if _, err := t.write(e); err != nil {
				return err
			}
		}
	}
	return nil
}
