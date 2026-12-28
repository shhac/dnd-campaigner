// Package continuity has a second model compare what has just happened in a story
// with what the table has on record about it. Everybody who plays goes by the
// record, and a Game Master who has a lamp put out, or somebody walk off, often
// forgets to change it.
package continuity

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

// patience is how long play waits for an answer before going on without one.
const patience = 20 * time.Second

// What a record can be wrong about.
const (
	Place  = "place"  // what somewhere is described as being like
	People = "people" // who is there
	Ways   = "ways"   // where people can walk to from there
	Time   = "time"
)

const task = `You keep the record straight for a story that is told aloud. The people in it act on the record: what a place is like, who is there, where they can walk to, and what time it is. You are given the record as it stands, and what has just happened, oldest first. Find where what has happened has plainly made the record untrue.

These are the only things to look for:
- place: the description says something is one way, and it's now another. It says the shutters are closed, and somebody has thrown them open.
- people: somebody has plainly gone and is still on record as there, or a particular person is plainly there and is nowhere on record. Somebody whom a place's description mentions is on record as being there. It's also wrong if people have plainly walked on: they're on record at one place, and the story has since brought them to another, such as from a street to the gates at the far end of it, so that what they were near is behind them. Say so once for all of them.
- ways: a way that people can now plainly walk through isn't listed, or one that is listed has been shut to them.
- time: the story gives an hour, as when a clock strikes, that is more than a few minutes from the one on record.

Most of the time nothing is wrong, and then you hand in an empty list. These are never wrong:
- anything the record simply doesn't mention, unless it's a person or a way as above
- where in the place somebody stands, or that they've crossed it, what they hold or wear, how things feel or sound
- small things that somebody has moved, taken or used, unless it changes what people there could do next
- what somebody only says, plans, tries, remembers or is about to do
- a crowd, or people seen or heard from somewhere else
- something that happened and was then undone

Go by how things are at the end. Use the found tool once, and write nothing else.`

// Lag is something on record that has stopped being true.
type Lag struct {
	About string `json:"about"`
	Where string `json:"where"` // which place, by its name on record
	Words string `json:"words"` // the words of the story that show it
	Still string `json:"still"` // and what's on record
}

// Reader asks a model, afresh each time.
type Reader struct {
	Opener seat.Opener
	Model  seat.Model
}

type foundArgs struct {
	Wrong []Lag `json:"wrong"`
}

// Read says where the record is behind. If it can't tell, there's nothing: this
// only ever helps.
func (r Reader) Read(ctx context.Context, record string, lately []string) []Lag {
	ctx, done := context.WithTimeout(ctx, patience)
	defer done()
	var found []Lag
	tool := seat.NewTool("found", "Hand in everything on record that's no longer true, or an empty list.",
		seat.Object(seat.Each("wrong", "One entry for each. Most of the time there are none.",
			seat.OneOf("about", "What it's about.", Place, People, Ways, Time),
			seat.Text("where", "The place, by its name on record."),
			seat.Text("words", "The exact words of the story that show it, copied from what has just happened: a few words, from one line."),
			seat.Text("still", "What the record still says, in a few words, such as: the shutters are closed; Vane is there; it's 7:15."))),
		func(_ context.Context, a foundArgs) (string, error) {
			found = a.Wrong
			return "Thank you. That's all.", nil
		})
	story := strings.Join(lately, "\n")
	if err := seat.Once(ctx, r.Opener, r.Model, task, "<record>\n"+record+"\n</record>\n\n<what-has-just-happened>\n"+story+"\n</what-has-just-happened>", tool); err != nil {
		return nil
	}
	// Words that aren't in the story are a sign that it's making things up.
	return slices.DeleteFunc(found, func(l Lag) bool { return !seat.Quotes(story, l.Words) })
}
