package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file keeps the few facts that a campaign can't be followed without, until
// somebody in the party has been told each of them. A GM who has read the whole
// campaign can't tell what it has left out.

type plainArgs struct {
	What string `json:"what"`
}

func (t *Table) plainTool() seat.Tool {
	return seat.NewTool("made_plain", "Tick off something that has to be made plain to whoever is watching, once somebody in the party has seen it or been told it in so many words.",
		seat.Object(seat.Text("what", "Which one, as you were given it, or its first few words.")),
		gmTool(t, t.madePlain))
}

func (t *Table) madePlain(_ *turn, a plainArgs) (string, error) {
	words := game.Words(a.What)
	for _, f := range t.unsaid(false) {
		if strings.EqualFold(f, strings.TrimSpace(a.What)) || (len(words) > 1 && game.Within(words, game.Words(f))) {
			return t.record(game.Event{Kind: game.Plain, Actor: game.GM, Text: f, SeenBy: []string{game.GM}}, "Good.")
		}
	}
	return "", seat.Refuse("That isn't one of them.")
}

// unsaid is what nobody has been told yet, or only as much of it as should have
// been by the end of this scene.
func (t *Table) unsaid(due bool) []string {
	scene, said := 1, []string{}
	for _, e := range t.Log.Events() {
		switch e.Kind {
		case game.Beat:
			scene++
		case game.Plain:
			said = append(said, e.Text)
		}
	}
	var all []string
	for _, f := range t.Campaign.Early {
		if !slices.Contains(said, f.What) && (!due || f.Scene <= scene) {
			all = append(all, f.What)
		}
	}
	return all
}

func (t *Table) unsaidLines() []string {
	due := t.unsaid(true)
	if len(due) == 0 || t.state().Past == game.Telling {
		return nil
	}
	when := "in this scene, where it comes up naturally"
	if t.nearlyOver() {
		when = "before you tell how this scene ends"
	}
	return []string{"Nobody can follow the story without these, and you haven't ticked them off. Show each or have it said, " + when + ". If it's been said already, tick it off with made_plain:\n- " + strings.Join(due, "\n- ")}
}

// leftUnsaid stops a scene ending, once, with something in it still unsaid.
func (t *Table) leftUnsaid(now *turn) error {
	due := t.unsaid(true)
	if len(due) == 0 || t.nearlyOver() || !now.once("something left unsaid") {
		return nil
	}
	return seat.Refuse("%s If you can, get it in before the scene closes. Otherwise close it again just as you did, and work it into the next one.", fmt.Sprintf("Whoever is watching still hasn't been told: %s.", strings.Join(due, "; ")))
}
