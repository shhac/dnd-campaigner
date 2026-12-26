package table

import (
	"context"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// maxDrawn is how many people one session may have drawn, since each takes eight
// pictures.
const maxDrawn = 6

// portraits are the pictures being drawn while play goes on without them.
type portraits struct {
	asked int
	looks map[string]art.Looks // how the GM first described each person
	sewn  map[string]bool      // the clothes that people have been drawn in, or are being
	tried map[string]bool      // and those that a picture has been looked for to pass for
}

// commission has someone drawn, if the owner wants that. Nothing waits for it,
// and if it fails they stay a plain shape.
func (t *Table) commission(id string) {
	if t.Draw == nil || t.portraits.asked == maxDrawn {
		return
	}
	t.portraits.asked++
	looks := t.portraits.looks[id]
	t.atADesk(func(ctx context.Context) func() error {
		extra, err := t.Draw(ctx, looks)
		return func() error {
			if err != nil {
				return t.undrawn(err)
			}
			if t.state().Faces[id] != "" {
				return nil // the GM has chosen another meanwhile
			}
			_, err := t.write(game.Event{Kind: game.Face, Actor: game.GM, Who: []string{id}, Look: extra, SeenBy: []string{game.GM}})
			return err
		}
	})
}
