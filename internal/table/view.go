package table

import (
	"cmp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	// minStay is how many turns a place where people are together gets before the
	// game cuts away from it, so that a conversation there can be followed.
	minStay = 6
	// minAlone is the same for somebody by themselves.
	minAlone = 2
)

// view is the place that play is at, when the party is in more than one.
type view struct {
	place string
	turns int // how many there have been since play came here
}

func (t *Table) whereabouts(id string) string {
	place, _ := t.state().Where(id)
	return place
}

func (t *Table) inView(id string) bool { return t.whereabouts(id) == t.view.place }

// lingers is whether it's too soon to cut away: somebody who's there could still
// go, and hardly anything has happened since play came to them. It never is while a
// person is left waiting elsewhere.
func (t *Table) lingers(seated func(string) bool) bool {
	s := t.state()
	if len(t.able(s.At(t.view.place))) == 0 || slices.ContainsFunc(t.leftWaiting(seated), seated) {
		return false
	}
	if t.stays() {
		return true
	}
	if len(s.Company(t.view.place)) == 1 {
		return t.view.turns < minAlone
	}
	return t.view.turns < minStay
}

// gathered puts people who are in one place together, starting with whoever is
// where play already is. Otherwise they stay in order.
func (t *Table) gathered(queue []string) []string {
	order := []string{t.view.place}
	for _, id := range queue {
		order = append(order, t.whereabouts(id))
	}
	return slices.SortedStableFunc(slices.Values(queue), func(a, b string) int {
		return cmp.Compare(slices.Index(order, t.whereabouts(a)), slices.Index(order, t.whereabouts(b)))
	})
}

// turnTo moves play to where somebody is.
func (t *Table) turnTo(id string) {
	if !t.inView(id) {
		t.view = view{place: t.whereabouts(id)}
	}
}

// goWith has play follow somebody who has walked away, if they've gone to anyone
// or left nobody behind. If it's been told to stay, only the second will do.
func (t *Table) goWith(id string) {
	s := t.state()
	if (len(s.Beside(id)) > 1 && !t.stays()) || len(t.able(s.At(t.view.place))) == 0 {
		t.view = view{place: t.whereabouts(id), turns: 1}
	}
}

// tooSoon stops the GM once in a turn from cutting away from where play is, to
// these people.
func (t *Table) tooSoon(now *turn, ids ...string) error {
	if slices.ContainsFunc(ids, t.inView) {
		return nil
	}
	if t.stays() && t.lingers(t.sits) {
		return seat.Refuse("Whoever is watching has chosen to stay at %q for now, so whatever is going on elsewhere waits. Go on with somebody there: %s.", t.view.place, strings.Join(t.names(t.able(t.state().At(t.view.place))), ", "))
	}
	if t.lingers(t.sits) && now.once("cutting away") {
		return seat.Refuse("It's too soon to cut away from %q, where hardly anything has happened since we got there. Hand over to someone there: %s. If this really can't wait, do it again just as you did.", t.view.place, strings.Join(t.names(t.able(t.state().At(t.view.place))), ", "))
	}
	return nil
}

// cutTo moves play to the first of these people, unless it's with one of them.
func (t *Table) cutTo(ids ...string) {
	if !slices.ContainsFunc(ids, t.inView) {
		t.turnTo(ids[0])
	}
}

// withinHearing is whether a shout carries between somebody and where play is, so
// that hearing from them isn't cutting away.
func (t *Table) withinHearing(id string) bool {
	return t.shoutCarries(t.view.place, t.whereabouts(id))
}

func (t *Table) shoutCarries(here, there string) bool {
	sights := t.state().Sights
	return slices.Contains(sights[here].Earshot, there) || slices.Contains(sights[there].Earshot, here)
}

// drawLots decides who goes first out of several, with a roll that nobody is
// told of. A person who has been listening for long enough goes before any of
// them. The caller holds mu.
func (t *Table) drawLots(ids []string) {
	if t.Lots == nil {
		return
	}
	rolled := map[string]int{}
	for _, id := range ids {
		rolled[id] = t.Lots(20)
		if t.played.seated[id] && t.silent[id] >= maxSilent {
			rolled[id] += 20
		}
	}
	slices.SortStableFunc(ids, func(a, b string) int { return rolled[b] - rolled[a] })
}
