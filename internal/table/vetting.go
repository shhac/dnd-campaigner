package table

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/overhear"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has what the GM tells people read by somebody else first, for things
// that they couldn't know. It's advice: the GM is told once, and decides.

const (
	// maxLately is how much of what has happened the reader is given.
	maxLately = 90
	// maxVetted is how often one turn of the GM's can be stopped by it.
	maxVetted = 3
)

// passage is something the GM is about to tell some people.
type passage struct {
	text string
	to   []string
	// after is whether it's told once the session is over.
	after bool
}

// vetted is a tool whose words are read before anyone is told them.
func vetted[T any](t *Table, telling func(T) []passage, do func(context.Context, T) (string, error)) func(context.Context, T) (string, error) {
	return func(ctx context.Context, a T) (string, error) {
		if warning := t.vet(ctx, telling(a)); warning != nil {
			return "", warning
		}
		return do(ctx, a)
	}
}

// narrating notes whether the GM's words got through, for stillUnsaid.
func narrating(t *Table, do func(context.Context, narrateArgs) (string, error)) func(context.Context, narrateArgs) (string, error) {
	return func(ctx context.Context, a narrateArgs) (string, error) {
		t.mu.Lock()
		now := t.turn
		t.mu.Unlock()
		answer, err := do(ctx, a)
		if now != nil && now.who == game.GM {
			t.mu.Lock()
			now.unsaid = err != nil
			t.mu.Unlock()
		}
		return answer, err
	}
}

// stillUnsaid stops the GM once from going on when what it last narrated was refused. It
// often sends both together, and then goes on as if it had been heard. The caller
// holds mu.
func (now *turn) stillUnsaid() error {
	if !now.unsaid {
		return nil
	}
	now.unsaid = false
	return seat.Refuse("What you last narrated was refused, so nobody has heard it. Put it right and send it again first. If they can do without it, do this again just as you did.")
}

// vet warns the GM of what these passages would give away. It doesn't hold the
// table while it waits, so people can come and go.
func (t *Table) vet(ctx context.Context, all []passage) error {
	if t.Overhear == nil {
		return nil
	}
	t.mu.Lock()
	now := t.turn
	open := now != nil && now.who == game.GM && !now.over && now.closing() == slices.ContainsFunc(all, func(p passage) bool { return p.after }) && len(now.handed) == 0 && now.vetted < maxVetted
	t.mu.Unlock()
	if !open {
		return nil
	}
	slips := make([]string, len(all))
	var reading sync.WaitGroup
	for i, p := range all {
		if p.text = strings.TrimSpace(p.text); p.text == "" || slices.Contains(now.stopped, p.text) {
			continue
		}
		lately, news := t.whoKnows(p.to)
		if !news {
			continue
		}
		reading.Go(func() {
			to := strings.Join(t.fullest(p.to), ", ")
			if slip, found := t.Overhear(ctx, lately, to, p.text); found && !t.had(ctx, slip, p) {
				slips[i] = fmt.Sprintf("%s wouldn't know this, by what they've seen and heard: “%s”.", slip.Who, slip.Words)
			}
		})
	}
	reading.Wait()
	for i, slip := range slips {
		if slip != "" {
			now.stopped = append(now.stopped, strings.TrimSpace(all[i].text))
		}
	}
	slips = slices.DeleteFunc(slips, func(s string) bool { return s == "" })
	if len(slips) == 0 {
		return nil
	}
	now.vetted++
	return seat.Refuse("%s Nobody has been told anything yet. Leave it out, or tell it only to those who know. If they could tell for themselves, send it again just as it was.", strings.Join(slips, " "))
}

// had is whether everybody that a passage seemed to tell too much has it after all, on
// their own pages or from longer ago. Reading everything they've been given takes a
// while, so it's done only for them, and only once there's a doubt.
func (t *Table) had(ctx context.Context, slip overhear.Slip, p passage) bool {
	doubted := slices.DeleteFunc(slices.Clone(p.to), func(id string) bool { return id == game.GM || !campaign.Named(slip.Who, t.fullName(id)) })
	if t.Had == nil || len(doubted) == 0 {
		return false
	}
	had := make([]bool, len(doubted))
	var reading sync.WaitGroup
	for i, id := range doubted {
		reading.Go(func() { had[i] = t.Had(ctx, t.has(id), overhear.Slip{Who: t.fullName(id), Words: slip.Words}, p.text) })
	}
	reading.Wait()
	return !slices.Contains(had, false)
}

// has is everything somebody has been given, as they'd be given it afresh.
func (t *Table) has(id string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	given := t.playerContext
	if game.Outside(id) {
		given = t.castContext
	}
	return strings.Join([]string{given(id, len(t.Log.Events())), t.asThingsStand(id), t.time(id), t.owes(id)}, "\n\n")
}

// whoKnows is what has happened, with who knows of each thing, and whether these
// people missed any of it.
func (t *Table) whoKnows(to []string) (lines []string, missed bool) {
	for _, e := range slices.Backward(t.Log.Events()) {
		switch e.Kind {
		case game.Narration, game.Speech, game.Action, game.Attempt, game.Introduced:
		default:
			continue
		}
		knows := slices.DeleteFunc(slices.Clone(e.SeenBy), func(id string) bool { return id == game.GM })
		if len(knows) == 0 {
			continue
		}
		missed = missed || slices.ContainsFunc(to, func(id string) bool { return id != game.GM && !e.Witnessed(id) })
		text := e.Text
		if e.Kind == game.Introduced {
			text = t.fullName(e.Who[0]) + " is " + introduction(game.About{Known: e.Text, Here: e.Here, Seems: e.Seems})
		} else if e.Actor != game.GM {
			text = t.fullName(e.Actor) + ": " + text
		}
		lines = append(lines, "[known to "+strings.Join(t.fullest(knows), ", ")+"] "+text)
		if len(lines) == maxLately {
			break
		}
	}
	slices.Reverse(lines)
	return lines, missed
}

func (t *Table) fullest(ids []string) []string {
	var all []string
	for _, id := range ids {
		if id != game.GM {
			all = append(all, t.fullName(id))
		}
	}
	return all
}

// Those the GM names wrongly are left to the tool itself to refuse.

func (t *Table) narrated(a narrateArgs) []passage {
	to, _ := t.audience(a.To)
	return []passage{{text: a.Text, to: to}}
}

func (t *Table) moved(a moveArgs) []passage {
	ids, _ := t.people(a.Who)
	return []passage{{text: a.Why, to: ids}}
}

func (t *Table) presented(a introduceArgs) []passage {
	who, err := t.people([]string{a.Who})
	if err != nil {
		return nil
	}
	return []passage{{text: introduction(game.About{Known: a.Known, Here: a.Here, Seems: a.Seems}), to: t.introducedTo(who[0], a.To)}}
}

func (t *Table) aimed(a aimArgs) []passage {
	to := t.state().Present()
	if len(a.Who) > 0 {
		to, _ = t.party(a.Who)
	}
	return []passage{{text: a.What, to: to}}
}

func (t *Table) cued(a cueArgs) []passage {
	id, ok := t.inCast(a.Who)
	if !ok {
		return nil
	}
	return []passage{{text: a.Prompt, to: []string{id}}}
}
