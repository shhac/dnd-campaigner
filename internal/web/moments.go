package web

import (
	"slices"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// illustrate puts a picture with the line it's of, which this viewer may have read
// long ago.
func (v *view) illustrate(e game.Event) {
	n := v.lineOf(e.Settle)
	if n == 0 {
		return
	}
	id := v.look.handle(e.Look)
	v.plates[id] = e.Look
	v.lines = slices.Clone(v.lines) // whoever was given these is still reading them
	v.lines[n-1].Picture = &Plate{ID: id, Says: v.spans(e.Text)}
	v.remarked = append(v.remarked, n-1)
}
