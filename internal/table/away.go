package table

import (
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has play go back to whoever is somewhere else before they've waited too
// long, and has nobody they've never heard of turn up in what they're told.

const (
	// maxAway is how much can happen elsewhere before play goes back to somebody it
	// doesn't reach, and maxAlone is the same for a person, who sits in front of it.
	maxAway  = 20
	maxAlone = 10
)

// putOffs is how many rounds in a row have stopped before they got to each person who
// was to have a turn in them.
type putOffs map[string]int

// maxPutOff is how many of them there can be before that person is where play goes next,
// when it does cut away. With the party in several places, whoever is last in the queue
// could be last for ever.
const maxPutOff = 2

func (p putOffs) again(owed []string) {
	maps.DeleteFunc(p, func(id string, _ int) bool { return !slices.Contains(owed, id) })
	for _, id := range owed {
		p[id]++
	}
}

func (p putOffs) tooOften(id string) bool { return p[id] >= maxPutOff }

// missedBy is how much has been said, done and told in this scene since anything last
// reached somebody.
func (t *Table) missedBy(id string) int {
	missed := 0
	for _, e := range slices.Backward(t.Log.Events()) {
		if e.Kind == game.Beat || e.Kind == game.Session || e.Puts(id) || (e.Witnessed(id) && (e.Played() || e.Walked())) {
			break
		}
		if e.Played() {
			missed++
		}
	}
	return missed
}

// leftWaiting is whoever of the party has been out of it for too long, the one who has
// missed most first. Seated is whether a person plays somebody: t.seated, or t.sits for
// a caller who holds mu.
func (t *Table) leftWaiting(seated func(string) bool) []string {
	if t.view.place == "" { // play hasn't begun anywhere
		return nil
	}
	missed := map[string]int{}
	waiting := slices.DeleteFunc(t.able(t.state().Present()), func(id string) bool {
		if t.inView(id) {
			return true
		}
		missed[id] = t.missedBy(id)
		if seated(id) {
			return missed[id] < maxAlone
		}
		return missed[id] < maxAway
	})
	slices.SortStableFunc(waiting, func(a, b string) int { return missed[b] - missed[a] })
	return waiting
}

// forgotten stops the GM once in a turn from handing over without anybody whom play
// hasn't reached for too long. They can go as well as the others.
func (t *Table) forgotten(now *turn, next []string) error {
	waiting := t.leftWaiting(t.sits)
	if len(waiting) == 0 || t.lingers(t.sits) || slices.ContainsFunc(waiting, func(id string) bool { return slices.Contains(next, id) }) || !now.once("somebody left waiting") {
		return nil
	}
	return seat.Refuse("Nothing has reached %s for a good while, at %q. Narrate what they see or hear there, and hand over to them, as well as whoever you like. If it really can't be now, do it again just as you did.", t.name(waiting[0]), t.whereabouts(waiting[0]))
}

// goBack has play go to whoever has waited too long, if they've a turn coming, or if it
// has only just been sent somewhere else, to whoever has been put off too often. A
// person who is next where play is has theirs first, unless a person is waiting as well.
func (t *Table) goBack(queue []string) {
	waiting, cutting := t.leftWaiting(t.seated), t.view.turns == 0 && !t.stays()
	if cutting {
		waiting = append(waiting, slices.DeleteFunc(t.able(queue), func(id string) bool { return !t.late.tooOften(id) || t.inView(id) })...)
	}
	i := slices.IndexFunc(waiting, func(id string) bool { return slices.Contains(queue, id) })
	if i < 0 || (!cutting && t.lingers(t.seated)) || len(t.state().Pending) > 0 {
		return
	}
	theirs := slices.ContainsFunc(queue, func(id string) bool { return t.inView(id) && t.seated(id) })
	if !theirs || t.seated(waiting[i]) {
		t.turnTo(waiting[i])
	}
}

// unheardOf stops the GM once in a turn from telling people of somebody by name whom
// they've never been told of, as happens when somebody turned up where they weren't.
func (t *Table) unheardOf(now *turn, a narrateArgs) error {
	s := t.state()
	if s.Past == game.Telling {
		return nil
	}
	to, err := t.audience(a.To)
	if err != nil {
		return err
	}
	for _, id := range s.Outsiders() {
		if !campaign.Named(a.Text, s.Cast[id].Name) {
			continue
		}
		lost := slices.DeleteFunc(slices.Clone(to), func(who string) bool {
			return !t.Campaign.InParty(who) || t.known(who).About[id].Known != "" || slices.ContainsFunc(t.Log.Events(), func(e game.Event) bool { return e.Actor == id && e.Witnessed(who) })
		})
		if len(lost) > 0 && now.once("somebody nobody has heard of") {
			return seat.Refuse("Nobody has told %s who %s is. Use introduce first, with them in to. If the name should mean nothing to them yet, do it again just as you did, or say what they'd see instead of it.", strings.Join(t.names(lost), " or "), t.name(id))
		}
	}
	return nil
}
