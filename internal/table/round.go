package table

import (
	"context"
	"slices"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

const (
	// maxTurnsEach is how often one character can go in a round, so two of them
	// can talk without shutting out the rest.
	maxTurnsEach = 2
	// maxSilent is how many turns others can have before somebody who's there is
	// asked whether they'd like to cut in. It is as many as two people talking to
	// each other get in a round.
	maxSilent = 2 * maxTurnsEach
	// maxCuts is how many can cut in during a round. Any more, and replies would
	// be kept waiting again.
	maxCuts = 1
)

// cutIn comes before the usual question. It doesn't say that anyone is talking,
// because they may be whispering.
const cutIn = "It's a while since you did anything. If there's something you'd say or do now, cut in. If not, pass.\n\n"

// round gives each named character a turn, and anyone who has been left out too
// long. Whoever is spoken to answers next, so that a reply follows what it's a
// reply to. It returns whoever was still to come when it stops early for the GM,
// which is when
//   - someone tries something the rest can't see, or they'd go on as if nothing
//     had changed;
//   - someone who has had all their turns is spoken to again, so that a
//     conversation goes on only if the GM lets it.
func (t *Table) round(ctx context.Context, queue []string) ([]string, error) {
	if err := t.ailing(); err != nil {
		return nil, err
	}
	for _, id := range t.able(t.state().Present()) {
		if t.quiet[id]++; t.quiet[id] > maxQuiet && !slices.Contains(queue, id) {
			queue = append(queue, id)
		}
	}
	t.unanswered = nil
	turns := map[string]int{}
	cutting, uninvited, cuts := "", false, 0
	for {
		eager := t.keen(turns)
		queue = t.able(ahead(eager, queue))
		if len(queue) == 0 {
			return nil, nil
		}
		id := queue[0]
		if len(t.unanswered) > 0 && len(eager) == 0 && id != cutting {
			return queue, nil
		}
		queue = queue[1:]
		extra := ""
		if id == cutting && uninvited {
			extra = cutIn
		}
		did, err := t.goes(ctx, id, extra)
		if err != nil {
			return nil, err
		}
		turns[id]++
		addressed := t.addressed(did)
		answering := slices.DeleteFunc(slices.Clone(addressed), func(id string) bool { return turns[id] >= t.turnsEach(id) })
		queue = ahead(answering, queue)
		if slices.ContainsFunc(did, t.unnoticed) {
			return queue, nil
		}
		if len(answering) == 0 {
			t.unanswered = ahead(slices.DeleteFunc(addressed, t.outside), t.unanswered)
		}
		if cutting == id {
			cutting = ""
		}
		if len(addressed) == 0 || cuts == maxCuts {
			continue
		}
		if who := t.leftOut(id, queue, turns); who != "" {
			cuts++
			cutting, uninvited = who, !slices.Contains(queue, who)
			queue = ahead([]string{who}, queue)
		}
	}
}

// goes gives one person their turn in a round, and returns what came of it.
func (t *Table) goes(ctx context.Context, id, extra string) ([]game.Event, error) {
	t.served(id)
	t.quiet[id] = 0
	for _, other := range t.state().Present() {
		t.silent[other]++
	}
	t.silent[id] = 0
	before := len(t.Log.Events())
	asks, reminder := t.asks(id)
	if _, err := t.next(ctx, &turn{who: id}, extra+asks, reminder); err != nil {
		return nil, err
	}
	return t.Log.Events()[before:], nil
}

// leftOut is who has been silent longest while somebody there talks to others,
// if anybody has been for long enough. A person isn't asked unless it was their
// turn anyway, because everyone would wait for them, and they can cut in as they
// like.
func (t *Table) leftOut(talking string, queue []string, turns map[string]int) string {
	longest := ""
	for _, id := range t.able(t.state().Beside(talking)) {
		if id == talking || t.outside(id) || t.silent[id] < maxSilent || turns[id] >= maxTurnsEach || (t.seated(id) && !slices.Contains(queue, id)) {
			continue
		}
		if longest == "" || t.silent[id] > t.silent[longest] {
			longest = id
		}
	}
	return longest
}

// ahead puts people at the front of a queue, wherever they were in it.
func ahead(first, queue []string) []string {
	return append(slices.Clone(first), slices.DeleteFunc(slices.Clone(queue), func(id string) bool { return slices.Contains(first, id) })...)
}

func (t *Table) outside(id string) bool {
	_, ok := game.InCast(id)
	return ok
}

// unnoticed is something tried that somebody who's there can't see.
func (t *Table) unnoticed(e game.Event) bool {
	return e.Kind == game.Attempt && len(e.SeenBy) < len(t.sees(e.Actor, false))
}

// turnsEach is how often someone can go in a round. The scene is the party's, so
// anyone else gets one answer unless the GM cues them.
func (t *Table) turnsEach(id string) int {
	if t.outside(id) {
		return 1
	}
	return maxTurnsEach
}

// addressed is everyone who heard somebody speak to them, the last one spoken to
// first. The GM's own words come with a hand-over, so they don't count.
func (t *Table) addressed(events []game.Event) []string {
	var found []string
	for _, e := range slices.Backward(events) {
		if e.Kind != game.Speech || e.Actor == game.GM {
			continue
		}
		for _, id := range e.SeenBy {
			if id == game.GM || id == e.Actor || slices.Contains(found, id) {
				continue
			}
			if len(e.To) > 0 || t.mentioned(id, e.Text) {
				found = append(found, id)
			}
		}
	}
	return found
}

func (t *Table) mentioned(id, text string) bool {
	if c, ok := t.Campaign.Character(id); ok {
		return c.Mentioned(text)
	}
	role, ok := t.state().Cast[id]
	return ok && campaign.Named(text, role.Name, role.Called)
}
