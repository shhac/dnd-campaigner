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
//   - a person tries anything, or there's an attempt to settle and everyone else
//     has gone, so that nobody is left hanging in mid-air;
//   - somebody wants to go far off or let time go by, and everyone else has gone,
//     or a person does and whoever they asked along has;
//   - someone goes where nobody has said what there is to find;
//   - someone who has had all their turns is spoken to again, so that a
//     conversation goes on only if the GM lets it;
//   - the rest are somewhere else, and it's too soon to cut away from here;
//   - whoever's watching has gone to people who have no turn coming.
//
// Whoever was ready for something that has just happened goes before any of that.
// Everyone in one place goes before anyone in another.
func (t *Table) round(ctx context.Context, queue []string) ([]string, error) {
	if err := t.ailing(); err != nil {
		return nil, err
	}
	o := lineup{queue: t.overlooked(queue), turns: map[string]int{}}
	t.goBack(o.queue)
	t.unanswered = nil
	for played := false; ; played = true {
		if err := t.springs(ctx); err != nil {
			return nil, err
		}
		sprung := t.sprung(o.turns)
		if o.hanging && len(sprung) == 0 {
			return o.queue, nil
		}
		eager := ahead(sprung, t.able(t.keen(o.turns)))
		o.queue = ahead(eager, t.gathered(t.able(o.queue)))
		if len(o.queue) == 0 {
			return nil, nil
		}
		if len(t.unanswered) > 0 && len(eager) == 0 && o.queue[0] != o.cutting {
			return o.queue, nil
		}
		if len(sprung) == 0 && (o.wished || len(t.state().Pending) > 0) && !o.anyoneNew(t.inView) {
			return o.queue, nil
		}
		if len(sprung) == 0 && o.setting != "" && !t.asking(o.setting, o) {
			return o.queue, nil
		}
		if len(sprung) == 0 && len(eager) == 0 && t.calledAway() {
			i := slices.IndexFunc(o.queue, func(id string) bool { return t.whereabouts(id) == t.stayingAt() })
			if i < 0 {
				return o.queue, nil
			}
			t.turnTo(o.queue[i])
			o.queue = t.gathered(o.queue)
		}
		if played && len(eager) == 0 && !t.inView(o.queue[0]) && t.lingers(t.seated) {
			return o.queue, nil
		}
		t.turnTo(o.queue[0])
		id, extra := o.next()
		did, err := t.goes(ctx, id, extra)
		if err != nil {
			return nil, err
		}
		addressed := t.addressed(did)
		answered := o.follow(addressed)
		if t.seated(id) && slices.ContainsFunc(did, func(e game.Event) bool { return e.Kind == game.Attempt }) {
			t.rounds = max(1, t.rounds-1) // a person who tries a lot doesn't use the scene up
			o.hanging = true
			continue
		}
		if slices.ContainsFunc(did, t.unnoticed) || t.astray(id, did) {
			o.hanging = true
			continue
		}
		if slices.ContainsFunc(did, wishing) {
			o.wished = true
			if t.seated(id) {
				o.setting = id
			}
		}
		if !answered {
			t.unanswered = ahead(slices.DeleteFunc(addressed, game.Outside), t.unanswered)
		}
		if len(addressed) > 0 && o.cuts < maxCuts {
			o.interrupt(t.leftOut(id, o), answered)
		}
	}
}

// lineup is who goes when in one round.
type lineup struct {
	queue     []string
	turns     map[string]int // how many each has had
	cuts      int
	cutting   string // who goes next because they'd been silent
	uninvited bool   // and wasn't going to have a turn otherwise
	patient   bool   // somebody has already waited for a reply before cutting in
	wished    bool   // somebody wants something that only the GM can give them
	hanging   bool   // the GM has something to see to before anybody else goes
	setting   string // a person who does, and has the GM's next turn once those they ask along have had theirs
}

// next takes whoever is at the front, with anything they should be told first.
func (o *lineup) next() (id, extra string) {
	id, o.queue = o.queue[0], o.queue[1:]
	o.turns[id]++
	if id != o.cutting {
		return id, ""
	}
	o.cutting = ""
	if !o.uninvited {
		return id, ""
	}
	return id, cutIn
}

// anyoneNew brings forward whoever is here and hasn't been yet, and says whether
// there is anybody.
func (o *lineup) anyoneNew(here func(id string) bool) bool {
	fresh := slices.DeleteFunc(slices.Clone(o.queue), func(id string) bool { return o.turns[id] > 0 || !here(id) })
	o.queue = ahead(fresh, o.queue)
	return len(fresh) > 0
}

// follow has whoever was spoken to go next, and says whether any of them can.
func (o *lineup) follow(addressed []string) bool {
	answering := slices.DeleteFunc(slices.Clone(addressed), func(id string) bool { return o.turns[id] >= turnsEach(id) })
	o.queue = ahead(answering, o.queue)
	return len(answering) > 0
}

// interrupt lets somebody who has been silent in, but not between a question and
// the reply to it. They wait for one reply and no more, or two people who never
// stop would keep them out for good.
func (o *lineup) interrupt(who string, answered bool) {
	if who != "" && answered && !o.patient {
		o.patient = true
		return
	}
	o.letIn(who)
}

// letIn has somebody who has been silent go next.
func (o *lineup) letIn(who string) {
	if who == "" {
		return
	}
	o.cuts++
	o.cutting, o.uninvited = who, !slices.Contains(o.queue, who)
	o.queue = ahead([]string{who}, o.queue)
}

// overlooked adds anyone who hasn't had a turn for too long.
func (t *Table) overlooked(queue []string) []string {
	for _, id := range t.able(t.state().Present()) {
		if t.quiet[id]++; t.quiet[id] > maxQuiet && !slices.Contains(queue, id) {
			queue = append(queue, id)
		}
	}
	return queue
}

// goes gives one person their turn in a round, and returns what came of it.
func (t *Table) goes(ctx context.Context, id, extra string) ([]game.Event, error) {
	t.served(id)
	t.view.turns++
	t.quiet[id] = 0
	delete(t.late, id)
	for _, other := range t.state().Present() {
		t.silent[other]++
	}
	t.silent[id] = 0
	plan := t.state().Ready[id]
	extra = t.readied(id) + extra + t.overtaken(id)
	if err := t.put(id); err != nil {
		return nil, err
	}
	if err := t.letGo(id); err != nil { // so that what they're reminded of goes by all of it
		return nil, err
	}
	before := len(t.Log.Events())
	asks, reminder := t.asks(id)
	if _, err := t.next(ctx, &turn{who: id}, extra+asks, reminder); err != nil {
		return nil, err
	}
	did := t.Log.Events()[before:]
	if err := t.sprang(plan); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(did, game.Event.Walked) {
		t.goWith(id)
	}
	return did, nil
}

// astray is whether somebody has walked into a place that isn't described yet.
func (t *Table) astray(id string, did []game.Event) bool {
	return slices.ContainsFunc(did, game.Event.Walked) && t.blank([]string{id}) != ""
}

// leftOut is who has been silent longest while somebody there talks to others,
// if anybody has been for long enough. A person isn't asked unless it was their
// turn anyway, because everyone would wait for them, and they can cut in as they
// like.
func (t *Table) leftOut(talking string, o lineup) string {
	longest := ""
	for _, id := range t.able(t.state().Beside(talking)) {
		if id == talking || game.Outside(id) || t.silent[id] < maxSilent || o.turns[id] >= maxTurnsEach || (t.seated(id) && !slices.Contains(o.queue, id)) {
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
	return append(slices.Clone(first), except(queue, first)...)
}

func except(ids, these []string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(these, id) })
}

// unnoticed is something tried that somebody who's there can't see.
func (t *Table) unnoticed(e game.Event) bool {
	return e.Kind == game.Attempt && len(e.SeenBy) < len(t.sees(e.Actor, false))
}

// turnsEach is how often someone can go in a round. The scene is the party's, so
// anyone else gets one answer unless the GM cues them.
func turnsEach(id string) int {
	if game.Outside(id) {
		return 1
	}
	return maxTurnsEach
}

// addressed is everyone who heard somebody speak to them, the last one spoken to
// first. The GM's own words come with a hand-over, so they don't count.
func (t *Table) addressed(events []game.Event) []string {
	var found []string
	for _, e := range slices.Backward(events) {
		if e.Kind == game.Wish {
			for _, id := range e.Who {
				if e.Witnessed(id) && !slices.Contains(found, id) {
					found = append(found, id)
				}
			}
			continue
		}
		if e.Kind != game.Speech || e.Actor == game.GM {
			continue
		}
		for _, id := range e.SeenBy {
			if id == game.GM || id == e.Actor || slices.Contains(found, id) {
				continue
			}
			if len(e.To) > 0 || t.mentioned(id, game.Said(e.Text, " ")) {
				found = append(found, id)
			}
		}
	}
	return found
}

// wishing is somebody wanting what only the GM can give them.
func wishing(e game.Event) bool {
	return e.Kind == game.Wish && e.Wants != game.OnTheWay && e.Wants != game.Company
}

func (t *Table) mentioned(id, text string) bool {
	if c, ok := t.Campaign.Character(id); ok {
		as := t.state().Guises[id].As
		return c.Mentioned(text) || (as != "" && campaign.Named(text, as))
	}
	role, ok := t.state().Cast[id]
	return ok && campaign.Named(text, role.Name, role.Called)
}
