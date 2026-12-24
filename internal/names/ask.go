package names

import (
	"context"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	neither = "neither"
	task    = "You read passages from a story and say what some names in them are the names of. Use the sort tool once for each passage, with every name you were given, and write nothing else. A person is anybody, including an animal or a ghost with a name. A place is anywhere somebody could be: a town, a street, a building, a room, a river, a country. Anything else is neither: a group, an office, an event, a day, a ship, a title with no name, a word that only has a capital for emphasis. Go only by the passage. If it doesn't say, choose neither."
	// reads is how many passages one conversation has, so that it stays short.
	reads = 40
)

// Reader asks a model.
type Reader struct {
	Opener seat.Opener
	Model  seat.Model

	open   seat.Seat
	read   int
	asked  []string
	answer []game.Name
}

type sortArgs struct {
	Names []struct {
		Name string `json:"name"`
		Is   string `json:"is"`
	} `json:"names"`
}

// Ask is an Asks. One passage is read at a time.
func (r *Reader) Ask(ctx context.Context, passage string, names []string) ([]game.Name, error) {
	if r.read == reads {
		r.Close()
	}
	if r.open == nil {
		open, err := r.Opener.Open(ctx, seat.Spec{Model: r.Model, Instructions: task, Context: func() (string, error) { return "", nil }, Tools: []seat.Tool{r.tool()}})
		if err != nil {
			return nil, err
		}
		r.open, r.read = open, 0
	}
	r.read++
	r.asked, r.answer = names, nil
	if _, err := r.open.Turn(ctx, "<passage>\n"+passage+"\n</passage>\nThe names: "+strings.Join(names, "; ")); err != nil {
		r.Close()
		return nil, err
	}
	return r.answer, nil
}

func (r *Reader) tool() seat.Tool {
	return seat.NewTool("sort", "Say what each name is the name of.",
		seat.Object(seat.Each("names", "Every name you were given.",
			seat.Text("name", "As it was given to you."), seat.OneOf("is", "What it names.", game.Person, game.Place, neither))),
		func(_ context.Context, a sortArgs) (string, error) {
			for _, n := range a.Names {
				if !slices.Contains(r.asked, n.Name) {
					return "", seat.Refuse("You weren't given the name %s.", n.Name)
				}
			}
			r.answer = nil
			for _, n := range a.Names {
				is := n.Is
				if is == neither {
					is = ""
				}
				r.answer = append(r.answer, game.Name{Name: n.Name, Is: is})
			}
			return "Sorted.", nil
		})
}

// Close ends the conversation.
func (r *Reader) Close() {
	if r.open != nil {
		r.open.Close()
		r.open = nil
	}
}
