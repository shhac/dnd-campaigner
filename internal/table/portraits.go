package table

import (
	"context"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
)

const (
	// maxDrawn is how many people one session may have drawn, since each takes
	// eight pictures.
	maxDrawn = 6
	// maxDrawing is how many people and places are drawn at a time.
	maxDrawing = 2
)

// portraits are the pictures being drawn while play goes on without them.
type portraits struct {
	asked int
	looks map[string]art.Looks // how the GM first described each person
	desks chan struct{}
	done  chan portrait
}

type portrait struct{ id, extra string }

func newPortraits() portraits {
	return portraits{looks: map[string]art.Looks{}, desks: make(chan struct{}, maxDrawing), done: make(chan portrait, maxDrawn)}
}

// commission has someone drawn, if the owner wants that. Nothing waits for it,
// and if it fails they stay a plain shape.
func (t *Table) commission(id string) {
	if t.Draw == nil || t.portraits.asked == maxDrawn {
		return
	}
	t.portraits.asked++
	looks := t.portraits.looks[id]
	t.atADesk(func(ctx context.Context) error {
		extra, err := t.Draw(ctx, looks)
		if err == nil {
			t.portraits.done <- portrait{id, extra}
		}
		return err
	})
}

// atADesk draws something while play goes on, once there's room to.
func (t *Table) atADesk(draw func(context.Context) error) {
	go func(ctx context.Context) {
		select {
		case t.portraits.desks <- struct{}{}:
		case <-ctx.Done():
			return
		}
		defer func() { <-t.portraits.desks }()
		if err := draw(ctx); err != nil && ctx.Err() == nil {
			t.Status("a picture couldn't be drawn: " + err.Error())
		}
	}(t.life)
}

// hang shows the pictures finished since the last turn. It happens between
// turns, so that nothing changes while somebody is speaking.
func (t *Table) hang() error {
	for {
		select {
		case p := <-t.plates.done:
			if err := t.bind(p); err != nil {
				return err
			}
		case b := <-t.backdrops.done:
			if err := t.unveil(b); err != nil {
				return err
			}
		case p := <-t.portraits.done:
			if t.state().Faces[p.id] != "" {
				continue // the GM has chosen another meanwhile
			}
			if _, err := t.write(game.Event{Kind: game.Face, Actor: game.GM, Who: []string{p.id}, Look: p.extra, SeenBy: []string{game.GM}}); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}
