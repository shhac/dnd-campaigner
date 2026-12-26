// Package fitting has a model say whether somebody has already been drawn in
// clothes like those they've just put on, so that they aren't drawn again.
package fitting

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

const patience = time.Minute

const task = `Somebody in a story has changed their clothes. You are given what they put on, in words, and a numbered list of the clothes that there are already pictures of them in. Say with the pick tool which picture would do.

One does if somebody who heard the words and saw the picture would think that it showed those clothes: the same kinds of garment, and the same colours if any were named. It can have small things that the words leave out. If they name a garment that would be plain to see and isn't in the picture, or the picture has one that they'd plainly have taken off, it won't do. If none does, which is usual, pick 0. Never pick the nearest instead.`

// Reader asks a model, afresh each time.
type Reader struct {
	Opener seat.Opener
	Model  seat.Model
}

type pickArgs struct {
	Number int `json:"number"`
}

// Pick says which of the clothes that somebody has been drawn in would pass for
// these, by its place in the list, or -1 if none would.
func (r Reader) Pick(ctx context.Context, clad string, drawn []string) (int, error) {
	picked := 0
	tool := seat.NewTool("pick", "Say which picture would do.",
		seat.Object(seat.Number("number", "Its number in the list, or 0 if none would do.")),
		func(_ context.Context, a pickArgs) (string, error) {
			if a.Number < 0 || a.Number > len(drawn) {
				return "", seat.Refuse("There's no number %d in the list.", a.Number)
			}
			picked = a.Number
			return "Thank you. That's all.", nil
		})
	var list strings.Builder
	for i, clothes := range drawn {
		fmt.Fprintf(&list, "%d. %s\n", i+1, clothes)
	}
	ctx, done := context.WithTimeout(ctx, patience)
	defer done()
	err := seat.Once(ctx, r.Opener, r.Model, task, "They've put on: "+clad+"\n\nThere are pictures of them in:\n"+list.String(), tool)
	return picked - 1, err
}
