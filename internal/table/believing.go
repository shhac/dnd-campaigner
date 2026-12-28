package table

import (
	"slices"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// This file has what somebody believes about who is around them and what they've
// told, by what they've perceived. It can be wrong, and nothing in it may let them
// know that.

// company is who somebody would say is with them. It goes by what they've
// perceived, so it can be out of date: nobody is told that a companion has
// slipped away unseen, until the GM next describes something.
func (t *Table) company(id string) []string {
	return t.companyThrough(id, func(game.Event, []string) {})
}

// companyThrough is that, and what it was after each thing they witnessed.
func (t *Table) companyThrough(id string, after func(e game.Event, with []string)) []string {
	s := game.Begin()
	var with, unaware []string
	next := func(e game.Event) {
		who := e.Actor
		e = e.For(id)
		e.Actor = s.Beheld(id, who) // by the end of it, when they may have said who they are
		if e.Kind == game.Enter && slices.Contains(e.Who, id) {
			unaware = e.Unnoticed
		}
		unaware = except(unaware, []string{who})
		mine := slices.Contains(e.Who, id) && (e.Kind == game.Move || e.Kind == game.Arrival || e.Kind == game.Enter || e.Kind == game.Prologue)
		if mine || e.Kind == game.Session || e.Kind == game.Narration {
			with = s.BeheldAll(id, s.Beside(id))
			return
		}
		if e.Kind == game.Passing {
			if with = except(with, e.Who); !e.Closed {
				with = append(with, e.Who...)
			}
			return
		}
		if e.Actor == "" || e.Actor == game.GM {
			return
		}
		here, _ := s.Where(id)
		if at, ok := s.Where(who); ok && at == here {
			with = append(except(with, []string{e.Actor}), e.Actor)
		} else if e.Walked() {
			with = except(with, []string{e.Actor})
		}
	}
	for _, e := range t.Log.Events() {
		if with = s.Follow(id, e, with); e.Witnessed(id) {
			next(e)
			after(e, with)
		}
	}
	return t.noticed(id, except(with, s.BeheldAll(id, unaware)))
}

// noticed leaves out anyone somebody doesn't know to be there, so that being
// stopped before telling a secret can't give them away.
func (t *Table) noticed(id string, there []string) []string {
	return noticedBy(id, there, t.Log.Events())
}

func noticedBy(id string, there []string, events []game.Event) []string {
	events = game.Witnessed(events, id)
	return slices.DeleteFunc(slices.Clone(there), func(who string) bool {
		if who == game.GM || who == id {
			return true
		}
		return game.Outside(who) && !slices.ContainsFunc(events, func(e game.Event) bool {
			return e.Actor == who || (e.Kind == game.Introduced && slices.Contains(e.Who, who))
		})
	})
}

// acquaintance is everyone somebody has ever seen say or do something.
func (t *Table) acquaintance(id string) []string {
	var all []string
	for _, e := range game.Witnessed(t.Log.Events(), id) {
		if e.Actor != "" && e.Actor != game.GM && e.Actor != id && !slices.Contains(all, e.Actor) {
			all = append(all, e.Actor)
		}
	}
	return all
}

// meant is who somebody thinks they are telling something, there or not.
func (t *Table) meant(e game.Event, company []string) []string {
	if len(e.To) == 0 {
		return company
	}
	var ids []string
	for _, name := range e.To {
		if other, ok := t.meaning(e.Actor, name); ok {
			ids = append(ids, other)
		}
	}
	return ids
}

// confided is the game as somebody believes it to be where their secrets are
// concerned. They can think that a companion heard who had already slipped away.
func (t *Table) confided(id string) game.State {
	s, believed := game.Begin(), game.Begin()
	acting := map[string]bool{} // those outside the party whom they've seen do something
	var company []string
	for _, e := range t.Log.Events() {
		if company = s.Follow(id, e, company); !e.Witnessed(id) {
			continue
		}
		e = e.For(id)
		if e.Kind == game.Narration || e.Kind == game.Session || (slices.Contains(e.Who, id) && (e.Kind == game.Move || e.Kind == game.Arrival)) {
			company = slices.DeleteFunc(s.BeheldAll(id, s.Beside(id)), game.Outside)
		}
		if e.Kind == game.Passing {
			if company = except(company, e.Who); !e.Closed {
				company = append(company, slices.DeleteFunc(slices.Clone(e.Who), game.Outside)...)
			}
		}
		if e.Actor != id {
			acting[e.Actor] = true
		}
		if e.Actor == id && len(e.Reveals) > 0 {
			e.SeenBy = append(t.meant(e, company), slices.DeleteFunc(slices.Clone(e.SeenBy), func(who string) bool { return game.Outside(who) && !acting[who] })...)
		}
		believed.Apply(e)
	}
	return believed
}
