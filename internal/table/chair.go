package table

import (
	"context"
	"strings"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// chair is a seat with somebody in it, and how much of the game its
// conversation has been told.
type chair struct {
	id    string
	table *Table
	mine  bool // a person's
	seat  seat.Seat
	told  int // the last event this conversation has had
}

// sit opens the first seats side by side, since each one takes a few seconds.
func (t *Table) sit() error {
	t.Status("Opening a sealed session for everyone")
	ids := withGM(t.state().Present())
	chairs, errs := make([]*chair, len(ids)), make([]error, len(ids))
	var wait sync.WaitGroup
	for i, id := range ids {
		wait.Go(func() { chairs[i], errs[i] = t.open(t.life, id) })
	}
	wait.Wait()
	var failed error
	for i, c := range chairs {
		if errs[i] != nil {
			failed = errs[i]
			continue
		}
		t.chairs[c.id] = c
	}
	return failed
}

func (t *Table) chair(id string) (*chair, error) {
	if c, ok := t.chairs[id]; ok && c.mine == t.seated(id) {
		return c, nil
	}
	t.stand(id)
	c, err := t.open(t.life, id)
	if err != nil {
		return nil, err
	}
	t.chairs[id] = c
	return c, nil
}

func (t *Table) open(ctx context.Context, id string) (*chair, error) {
	c := &chair{id: id, table: t, told: len(t.Log.Events())}
	if t.seated(id) {
		c.mine, c.seat = true, person{t, id}
		return c, nil
	}
	s, err := t.Opener.Open(ctx, t.spec(c))
	if err != nil {
		return nil, err
	}
	c.seat = s
	return c, nil
}

// spec is all that one seat is ever given, beyond the events it is told of.
func (t *Table) spec(c *chair) seat.Spec {
	data := promptData{Title: t.Campaign.Title, Name: t.fullName(c.id), FadeToBlack: t.Settings.FadeToBlack}
	if who, ok := t.Campaign.Character(c.id); ok {
		data.Uses, data.Heals = len(spendable(who)) > 0, len(who.Sheet.Cures) > 0
	}
	if c.id == game.GM {
		return seat.Spec{Model: t.GM, Instructions: prompt("gm.md", data), Tools: t.gmTools(),
			Context: func() (string, error) { return t.gmContext(c.told), nil }}
	}
	if game.Outside(c.id) {
		return seat.Spec{Model: t.model(c.id, t.NPC), Instructions: prompt("cast.md", data), Tools: t.inStep(t.castTools(c.id)),
			Context: func() (string, error) { return t.castContext(c.id, c.told) + t.asThingsStand(c.id), nil }}
	}
	return seat.Spec{Model: t.model(c.id, t.Player), Instructions: prompt("player.md", data), Tools: t.inStep(t.playerTools(c.id)),
		Context: func() (string, error) { return t.playerContext(c.id, c.told) + t.asThingsStand(c.id), nil }}
}

// model is who plays someone, unless the owner chose another for them alone.
func (t *Table) model(id string, usual seat.Model) seat.Model {
	if own, ok := t.Own[id]; ok {
		return own
	}
	return usual
}

// Specs is what each kind of seat would be opened with before anything
// has happened, for checking that the installed engines keep them sealed.
func (t *Table) Specs() map[string]seat.Spec {
	unplayed := t.Config
	unplayed.Log = &game.Log{}
	t = New(unplayed)
	empty := func() (string, error) { return "", nil }
	gm, player := t.spec(&chair{id: game.GM}), t.spec(&chair{id: t.Campaign.Starting[0]})
	other := t.spec(&chair{id: game.CastID("someone")})
	gm.Context, player.Context, other.Context = empty, empty, empty
	return map[string]seat.Spec{"the Game Master": gm, "a player": player, "someone outside the party": other}
}

// turn tells the seat what it has witnessed since it last heard, then asks.
// What it does in the turn is already in its conversation, so that counts as
// told too.
func (c *chair) turn(ctx context.Context, ask string) error {
	parts := []string{c.table.news(c.id, c.told), ask}
	message := strings.TrimSpace(strings.Join(parts, "\n\n"))
	_, err := c.seat.Turn(ctx, message) // at the table, words outside a tool go nowhere
	c.told = len(c.table.Log.Events())
	return err
}

// stand closes one seat. It opens again from the log when it is next needed.
func (t *Table) stand(id string) {
	c, ok := t.chairs[id]
	if !ok {
		return
	}
	delete(t.chairs, id)
	delete(t.heard, id)
	c.seat.Close()
}

// leave closes every seat at once, since one can take a while to settle.
func (t *Table) leave() {
	var closing sync.WaitGroup
	for _, c := range t.chairs {
		closing.Go(c.seat.Close)
	}
	closing.Wait()
	clear(t.heard)
	clear(t.chairs)
}
