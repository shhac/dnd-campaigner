package table

import (
	"cmp"
	"slices"
)

const (
	// minStay is how many turns a place where people are together gets before the
	// game cuts away from it, so that a conversation there can be followed.
	minStay = 4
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
// go, and hardly anything has happened since play came to them.
func (t *Table) lingers() bool {
	s := t.state()
	if len(t.able(s.At(t.view.place))) == 0 {
		return false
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

// drawLots decides who goes first out of several, with a roll that nobody is
// told of.
func (t *Table) drawLots(ids []string) {
	if t.Lots == nil {
		return
	}
	rolled := map[string]int{}
	for _, id := range ids {
		rolled[id] = t.Lots(20)
	}
	slices.SortStableFunc(ids, func(a, b string) int { return rolled[b] - rolled[a] })
}
