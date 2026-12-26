// Package overhear has a second model read what the Game Master is about to tell
// somebody, and say if it gives away what only others know. A Game Master knows
// everything, and in the middle of a scene it forgets who was in the room.
package overhear

import (
	"context"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

// patience is how long play waits for an answer before going on without one.
const patience = 25 * time.Second

const task = `You check a story before it is told. Different people in it know different things, and the storyteller sometimes tells somebody what only another person knows. You are given what has happened lately, each marked with who knows of it, and then a passage and who is about to be told it.

Find out whether the passage tells one of its listeners a particular fact that, by the marks, only others know, and that the listener couldn't perceive for themselves at that moment. Most passages don't. These are fine:
- anything happening around the listener now, however surprising: how things look, sound and feel, who comes and goes, how somebody behaves
- anything they could see or hear for themselves, or plainly work out from what they know
- things about the listener's own body, past or plans
- news that nobody is marked as knowing, because the storyteller may tell something new

Use the answer tool once, and write nothing else.`

// Slip is something told to somebody who couldn't know it.
type Slip struct {
	Who   string // whoever would be told
	Words string // the words that tell them
}

// Reader asks a model, afresh each time.
type Reader struct {
	Opener seat.Opener
	Model  seat.Model
}

type answerArgs struct {
	Fine  bool   `json:"fine"`
	Who   string `json:"who"`
	Words string `json:"words"`
}

// Read says what a passage gives away, or nothing. If it can't tell, there's
// nothing: this only ever helps.
func (r Reader) Read(ctx context.Context, lately []string, to, passage string) (slip Slip, found bool) {
	ctx, done := context.WithTimeout(ctx, patience)
	defer done()
	tool := seat.NewTool("answer", "Say whether the passage is fine.",
		seat.Object(
			seat.Flag("fine", "true if it tells nobody what only others know."),
			seat.Maybe(seat.Text("who", "If it isn't fine, the listener who couldn't know.")),
			seat.Maybe(seat.Text("words", "The exact words that tell them, copied from the passage."))),
		func(_ context.Context, a answerArgs) (string, error) {
			// Words that aren't in the passage are a sign that it's making things up.
			slip, found = Slip{Who: a.Who, Words: a.Words}, !a.Fine && seat.Quotes(passage, a.Words)
			return "Thank you. That's all.", nil
		})
	about := "<lately>\n" + strings.Join(lately, "\n") + "\n</lately>\n\nAbout to be told: " + to + "\n<passage>\n" + passage + "\n</passage>"
	if err := seat.Once(ctx, r.Opener, r.Model, task, about, tool); err != nil {
		return Slip{}, false
	}
	return slip, found
}

const second = `You settle a doubt about a story before it is told. Somebody thinks that a passage tells one of its listeners what they couldn't know. You are given everything that listener has been given so far: who they are, what they've written down, what they've seen and heard. Then the passage, and the words in doubt.

Those words are fine if any of these is so:
- the listener has been told it, was there for it, or has it on their own pages, in any words
- they could see or hear it for themselves as it happens, or anybody in their place would work it out from what they have
- it's something new, that the passage has reach them now
- the passage only asks them something, or supposes it, without telling them that it's so

They aren't fine if they tell the listener something particular that has already happened or is already so, that nothing they've been given holds, and that they've no way of telling.

Use the answer tool once, and write nothing else.`

type settledArgs struct {
	Fine bool   `json:"fine"`
	Why  string `json:"why"`
}

// Had is whether somebody who seemed to be told what they couldn't know has it after
// all, by everything they've been given. If it can't tell, they don't.
func (r Reader) Had(ctx context.Context, given string, slip Slip, passage string) (had bool) {
	ctx, done := context.WithTimeout(ctx, patience)
	defer done()
	tool := seat.NewTool("answer", "Say whether the words are fine.",
		seat.Object(
			seat.Text("why", "In a few words: where the listener has it from, or that they don't."),
			seat.Flag("fine", "true if the words are fine.")),
		func(_ context.Context, a settledArgs) (string, error) {
			had = a.Fine
			return "Thank you. That's all.", nil
		})
	about := "The listener: " + slip.Who + "\n<given>\n" + given + "\n</given>\n\n<passage>\n" + passage + "\n</passage>\n\nIn doubt: “" + slip.Words + "”"
	if err := seat.Once(ctx, r.Opener, r.Model, second, about, tool); err != nil {
		return false
	}
	return had
}
