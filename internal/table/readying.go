package table

import (
	"context"
	"fmt"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/remember"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file lets somebody say what they'll do if something happens, and has them go
// as soon as it does. A model reads whether it has, from only what they've seen.

const maxReady = 240

type readyArgs struct {
	If   string `json:"if"`
	Then string `json:"then"`
}

func (t *Table) readyTools(id string) []seat.Tool {
	if t.Search == nil {
		return nil
	}
	return []seat.Tool{seat.NewTool("ready", "Get ready to do something the moment something else happens. As soon as it does, in front of you, you go before anybody else. Only you and the Game Master know. It lasts until it happens or the scene ends, and there's only one at a time: another takes its place.",
		seat.Object(
			seat.Brief("if", maxReady, "What you're waiting for, that you'd see or hear, such as: anybody touches the door."),
			seat.Brief("then", maxReady, "What you mean to do. You can still change your mind when it comes to it.")),
		during(t, id, playing, func(now *turn, a readyArgs) (string, error) { return t.readies(now, id, a) }))}
}

func (t *Table) readies(now *turn, id string, a readyArgs) (string, error) {
	if err := now.allows(a.If); err != nil {
		return "", err
	}
	if err := needs(a.Then); err != nil {
		return "", err
	}
	if tooLong(a.If, maxReady) || tooLong(a.Then, maxReady) {
		return "", seat.Refuse("Keep each of them shorter: a sentence, of at most %d letters.", maxReady)
	}
	if t.state().Past == game.Telling {
		return "", seat.Refuse("There's no time for that in this part of the story. Do something else, or pass.")
	}
	if now.did == maxDid {
		return "", plenty
	}
	now.did++
	return t.record(game.Event{Kind: game.Ready, Actor: id, Text: condition(a.If), Wants: sentence(a.Then), SeenBy: []string{game.GM, id}},
		"You're ready. You'll go as soon as it happens.")
}

// condition is what somebody is waiting for, in words that go after an if.
func condition(text string) string {
	text = strings.TrimSuffix(strings.TrimSpace(text), ".")
	if first, rest, more := strings.Cut(text, " "); more && strings.EqualFold(first, "if") {
		return rest
	}
	return text
}

func sentence(text string) string { return strings.TrimSuffix(strings.TrimSpace(text), ".") }

// springs looks for whatever people were ready for, in what they've seen since they
// last looked. Not being able to tell is the same as its not having happened.
func (t *Table) springs(ctx context.Context) error {
	for _, plan := range t.state().Waiting() {
		id := plan.Actor
		if t.state().Helpless(id) {
			continue
		}
		lines := t.sinceReady(plan)
		if len(lines) == 0 {
			continue
		}
		found, err := t.Search(ctx, fmt.Sprintf("Has this happened: %s? Find only a line in which it plainly does, and not one where somebody only talks about it.", plan.Text), lines)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			continue
		}
		t.looked[id] = lines[len(lines)-1].N
		if len(found) == 0 {
			continue
		}
		plan.Of = found[0]
		if _, err := t.write(game.Event{Kind: game.Ready, Actor: id, Text: plan.Text, Wants: plan.Wants, Of: found[0], SeenBy: plan.SeenBy}); err != nil {
			return err
		}
	}
	return nil
}

// sinceReady is what somebody has seen others do since they last looked.
func (t *Table) sinceReady(plan game.Event) []remember.Line {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.lines(plan.Actor, max(plan.Seq, t.looked[plan.Actor]), func(e game.Event) bool { return e.Actor != plan.Actor })
}

// sprung is everybody for whom it has happened, and who hasn't gone since. It's a
// turn more than they'd otherwise have, but only one.
func (t *Table) sprung(turns map[string]int) []string {
	var ids []string
	for _, id := range t.able(t.state().Sprung()) {
		if turns[id] <= maxTurnsEach {
			ids = append(ids, id)
		}
	}
	return ids
}

// sprang is over once they've gone, unless they've got ready for something else.
func (t *Table) sprang(plan game.Event) error {
	if plan.Of == 0 || t.state().Ready[plan.Actor].Seq != plan.Seq {
		return nil
	}
	_, err := t.write(game.Event{Kind: game.Ready, Actor: plan.Actor, Closed: true, SeenBy: plan.SeenBy})
	return err
}

// readied is what somebody is told if this turn is the one they were ready for.
func (t *Table) readied(id string) string {
	plan := t.state().Ready[id]
	if plan.Of == 0 {
		return ""
	}
	return fmt.Sprintf("What you were ready for has just happened: %s. You meant to do this: %s. Do it now, before anybody else does anything, or something else if you've changed your mind.\n\n", plan.Text, plan.Wants)
}

// isReady reminds somebody of what they're waiting for.
func (t *Table) isReady(id string) string {
	plan, waiting := t.state().Ready[id]
	if !waiting || plan.Of > 0 {
		return ""
	}
	return fmt.Sprintf("You're ready, if this happens: %s. Then you'll do this: %s. Use ready again to change it.\n\n", plan.Text, plan.Wants)
}

// tellReady is only for whoever is ready, and the Game Master.
func tellReady(to, who string, e game.Event) string {
	switch {
	case e.Closed:
		return ""
	case e.Of > 0:
		if to == e.Actor {
			who = "you go"
		} else {
			who += " goes"
		}
		return "[It has happened, so " + who + " next: " + e.Text + "]"
	case to == game.GM:
		return fmt.Sprintf("[%s is ready, if this happens: %s. Then they mean to do this: %s. The table sees to it that they go as soon as it does, so narrate what sets it off and leave them room.]", who, e.Text, e.Wants)
	}
	return fmt.Sprintf("[%s is ready, if this happens: %s. Then: %s.]", who, e.Text, e.Wants)
}
