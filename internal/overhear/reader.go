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
			slip, found = Slip{Who: a.Who, Words: a.Words}, !a.Fine && a.Words != "" && strings.Contains(plain(passage), plain(a.Words))
			return "Thank you. That's all.", nil
		})
	open, err := r.Opener.Open(ctx, seat.Spec{Model: r.Model, Instructions: task, Context: func() (string, error) { return "", nil }, Tools: []seat.Tool{tool}})
	if err != nil {
		return Slip{}, false
	}
	defer open.Close()
	if _, err := open.Turn(ctx, "<lately>\n"+strings.Join(lately, "\n")+"\n</lately>\n\nAbout to be told: "+to+"\n<passage>\n"+passage+"\n</passage>"); err != nil {
		return Slip{}, false
	}
	return slip, found
}

var curls = strings.NewReplacer("“", "", "”", "", "\"", "", "’", "'", "‘", "'", "…", "", "...", "")

func plain(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(curls.Replace(text)), " "))
}
