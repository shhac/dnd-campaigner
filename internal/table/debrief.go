package table

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
)

const debriefPrompt = `This is outside the game. The session is over and saved, so nothing you say now changes the story, and nobody who plays in it will see your answer. Speak as yourself and not as anybody in the story.

We want to know what it was like to do your part, so that we can improve the game: what you were told and when, the tools you had, and what you were refused. Answer in plain text, without using a tool. Go by what really happened in this session, and quote what you were told or refused wherever you can.

1. When didn't you know what was happening, where people were, who was there, or what you could do?
2. What did you want to do that you couldn't, or that was awkward? What did you do instead?
3. What were you told too late, more than once, or without needing it? What did you have to guess?
4. Which instructions pulled against each other, or against doing your part well?
5. What helped, and should stay as it is?
6. What one thing would you change first, and why?

Where there was nothing, say "nothing". Don't look for a problem to be polite, and say when you aren't sure.`

// debrief asks every model that had a part what it was like, while each still
// remembers its session. What they say has everybody's secrets in it, so it never
// goes in the log. The session is already saved, so nobody waits on an answer that
// doesn't come.
func (t *Table) debrief(ctx context.Context) error {
	if t.Debrief == nil {
		return nil
	}
	t.Status("Asking everyone what it was like to play")
	var asked []*chair
	for _, c := range t.chairs {
		if !c.mine {
			asked = append(asked, c)
		}
	}
	said := make([]string, len(asked))
	var wait sync.WaitGroup
	for i, c := range asked {
		wait.Go(func() { said[i] = c.debrief(ctx) })
	}
	wait.Wait()
	var failed error
	for i, c := range asked {
		failed = errors.Join(failed, t.Debrief(t.fullName(c.id), said[i]))
	}
	return failed
}

func (c *chair) debrief(ctx context.Context) string {
	limited, cancel := context.WithTimeout(ctx, c.table.TurnLimit)
	defer cancel()
	said, err := c.seat.Turn(limited, debriefPrompt)
	if err != nil {
		return fmt.Sprintf("(No answer: %v)", err)
	}
	return strings.TrimSpace(said)
}
