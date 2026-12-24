package web

import (
	"slices"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// grown is what a level changes about somebody, in numbers and in words.
func grown(before campaign.Character, name string, g game.Growth) *Grown {
	after, err := before.Grow(g)
	if err != nil {
		return nil
	}
	return &Grown{Level: g.Level, Name: name, Changes: before.Differences(after), Gains: g.Gains}
}

// grows has somebody be what they've become from now on. What that is, is theirs
// to see, and that they have gone up a level is for whoever watches everyone.
func (v *view) grows(e game.Event, line *Line) {
	before, ok := v.campaign.Character(e.Actor)
	v.campaign = v.base.Grown(v.learnt)
	v.learnSkills()
	if ok && v.Means(e.Actor) {
		line.Grown = grown(before, e.Name, *e.Growth)
	}
}

// offer is what the character somebody is playing could become. What's the same
// whichever way they go is said once.
func (s *Server) offer(id string) *Offer {
	now := game.Replay(s.Events())
	c, ok := s.Campaign.Grown(now).Character(id)
	if !ok || now.Milestone == nil {
		return nil
	}
	var o Offer
	for _, w := range now.Milestone.Ways[id] {
		if one := grown(c, w.Name, w.Growth); one != nil {
			o.Ways = append(o.Ways, *one)
		}
	}
	if len(o.Ways) == 0 {
		return nil
	}
	first := o.Ways[0]
	all := func(d campaign.Difference) bool {
		return !slices.ContainsFunc(o.Ways, func(w Grown) bool { return !slices.Contains(w.Changes, d) })
	}
	gained := func(g game.Gain) bool {
		return !slices.ContainsFunc(o.Ways, func(w Grown) bool { return !slices.Contains(w.Gains, g) })
	}
	o.All = Grown{Level: first.Level}
	for _, d := range first.Changes {
		if all(d) {
			o.All.Changes = append(o.All.Changes, d)
		}
	}
	for _, g := range first.Gains {
		if gained(g) {
			o.All.Gains = append(o.All.Gains, g)
		}
	}
	for i := range o.Ways {
		w := &o.Ways[i]
		w.Changes = slices.DeleteFunc(slices.Clone(w.Changes), func(d campaign.Difference) bool { return slices.Contains(o.All.Changes, d) })
		w.Gains = slices.DeleteFunc(slices.Clone(w.Gains), func(g game.Gain) bool { return slices.Contains(o.All.Gains, g) })
	}
	return &o
}
